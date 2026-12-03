// Package journal changes several files beneath an os.Root as one: a run is begun, each file's
// old bytes are kept and each step is journalled before it is made, and the run is either done,
// or rolled back to every file's old bytes, by the caller or, after a crash, by Recover.
//
// A journal is one folder the caller names, which only its account may read or write: the
// journal file, its lock and the copies of the old bytes. The journal is JSON Lines, appended to
// and flushed before each effect it announces, and every roll back reads it, never memory. A run
// is all-new only once its end done is on disk: at any other point a crash leaves it open, and
// Recover brings each of its files back to what it held before. The README holds the format, the
// promises and what is not promised.
//
// Built on write's temp-and-rename write, confine's open, which follows no link, lock and trust.
// It adds the journal, the copies tied to each write by its digest, and the one roll back. The
// program configures the journal's folder, the root, the run's id and extra, and each Replace's
// options. It imports the standard library, write, confine, lock and trust.
package journal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/write"
)

var (
	// ErrOpen is Begin's refusal while a run is open in the journal, which Recover rolls back
	// first, and Forget's and Undo's of an open run. Nothing was changed.
	ErrOpen = errors.New("a run is open in the journal: Recover rolls it back first")
	// ErrChanged is the refusal of a file that holds what the journal does not say it held: by
	// another hand, mid-run or since. A roll back that finds one touches nothing; a write that
	// finds one writes nothing over it.
	ErrChanged = errors.New("a file does not hold what the journal says it held, so nothing was written over it")
	// ErrJournal is the refusal of a journal, or a copy in its folder, that is not as this package
	// writes it: a bad line, a record that does not follow from the lines before, or a copy whose
	// bytes differ from its record. Nothing was touched.
	ErrJournal = errors.New("the journal or a copy in its folder is not as this package writes it")
	// ErrVersion is the refusal of a journal that holds a record of a newer format than this
	// package reads. Nothing was read past it, and nothing was touched.
	ErrVersion = errors.New("the journal holds a record of a newer format than this package reads")
	// ErrDone is RollBack's word that the run stands done in the journal: its end done was
	// written though Done failed, and the roll back failed before it journalled a put-back. The
	// journal holds the run done, so Begin goes on and Recover leaves it; Undo takes it back.
	ErrDone = errors.New("the run stands done in the journal: Undo takes it back")
)

// A Journal is one journal folder, opened and judged. It holds no state of its own between calls:
// every call reads the journal again.
type Journal struct {
	dir *os.Root
	// boundary, which only this package's tests set, is called at each named point a crash is
	// tried at; it is heeded only in a test binary.
	boundary func(string)
	// walk, which only this package's tests set, stands in for the answer of the open of a step's
	// or a put-back's folder with no link followed; it is heeded only in a test binary.
	walk error
}

// Run is one run in the journal, as Runs answers it.
type Run struct {
	ID      string
	Outcome string    // "done", "rolled back", or "" while open
	Began   time.Time // begin's, in UTC
	Extra   []byte    // the caller's own JSON, compacted, or nil
	Kept    []Kept    // in the order the run first touched each file
}

// Kept is one file of a run: where its old bytes are kept, and the digests either side of it.
type Kept struct {
	Name    string // the file, beneath the root, slash-separated
	Copy    string // the copy, beneath the journal's folder, slash-separated
	Existed bool
	Before  [32]byte // of the file before the run; all zeros where it did not exist
	After   [32]byte // of the run's last operation on it, a roll back's aside; all zeros where that left none
}

// Open opens the journal in dir, the folder the caller names, which may be outside the root it
// serves or beneath it, where nothing guards it from a change's own operations. dir is judged
// with trust.Held as a trust.PrivateFolder for who before any record is read: whoever can write it
// decides what a roll back writes, and its copies hold old bytes, so a folder another account may
// read or write is refused with trust's error. Open reads no record; each call reads the journal.
func Open(dir *os.Root, who trust.Who) (*Journal, error) {
	f, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	if err := errors.Join(trust.Held(f, trust.PrivateFolder, who), f.Close()); err != nil {
		return nil, err
	}
	return &Journal{dir: dir}, nil
}

// Runs answers every run in the journal, newest first, open or closed, with no lock taken: a run
// another process is writing shows as open, and a line it has not finished is not read.
func (j *Journal) Runs() ([]Run, error) {
	b, err := read(j.dir)
	if err != nil {
		return nil, err
	}
	out := make([]Run, 0, len(b.runs))
	for _, r := range slices.Backward(b.runs) {
		run := Run{ID: r.id, Outcome: r.outcome, Began: r.began, Extra: slices.Clone([]byte(r.extra))}
		for _, f := range r.files {
			run.Kept = append(run.Kept, f.Kept)
		}
		out = append(out, run)
	}
	return out, nil
}

// Forget removes a closed run's copies and then its lines, by writing the journal again whole. It
// refuses an open run with ErrOpen, and a run the journal does not hold matching fs.ErrNotExist.
// A crash between the two leaves a closed run with no copies, which Undo refuses as ErrJournal and
// Forget again finishes.
func (j *Journal) Forget(id string) error {
	return j.locked(func(b *book) error {
		r := b.find(id)
		switch {
		case r == nil:
			return fmt.Errorf("journal: no run %q: %w", id, fs.ErrNotExist)
		case r.open():
			return ErrOpen
		}
		if err := confine.RemoveAll(j.dir, filepath.Join("copies", id)); err != nil {
			return err
		}
		if err := write.SyncFolder(j.dir, "copies"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		var rest []byte
		for n, line := range b.lines {
			if !slices.Contains(r.lines, n) {
				rest = append(rest, line...)
			}
		}
		return write.FileIn(j.dir, "journal", rest)
	})
}

// locked takes the journal's lock, not waiting, reads the journal, cuts off a line a crash left
// short, and runs fn; the lock is let go after.
func (j *Journal) locked(fn func(*book) error) (err error) {
	l, b, err := j.take("")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, l.Release()) }()
	return fn(b)
}

// take takes the journal's lock, not waiting, for run (named in its note), and reads the journal.
// A holder's refusal is lock's, which names the holder by its note.
func (j *Journal) take(run string) (*lock.Lock, *book, error) {
	l, err := lock.TakeIn(j.dir, "lock", "holder")
	if err != nil {
		return nil, nil, err
	}
	b, err := j.readCut()
	if err == nil {
		err = l.Note(struct {
			PID int    `json:"pid"`
			Run string `json:"run,omitempty"`
		}{os.Getpid(), run})
	}
	if err != nil {
		return nil, nil, errors.Join(err, l.Release())
	}
	return l, b, nil
}

// readCut reads the journal under the lock and cuts off the bytes after its last newline, which a
// crash in a write left short, flushed before anything is appended.
func (j *Journal) readCut() (*book, error) {
	b, err := read(j.dir)
	if err != nil {
		return nil, err
	}
	f, err := confine.Open(j.dir, "journal", os.O_WRONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	if err := errors.Join(j.cut(f, b.whole), f.Close()); err != nil {
		return nil, err
	}
	return b, nil
}

// cut cuts f to whole bytes, where it holds more, and flushes it.
func (j *Journal) cut(f *os.File, whole int) error {
	st, err := f.Stat()
	if err != nil || st.Size() == int64(whole) {
		return err
	}
	j.at("cut")
	if err := f.Truncate(int64(whole)); err != nil {
		return err
	}
	return f.Sync()
}

// add appends r to the journal and flushes it, making the journal, and flushing its folder,
// where there is none.
func (j *Journal) add(r record) error {
	r.V = version
	line, err := encode(r)
	if err != nil {
		return err
	}
	made := false
	f, err := confine.Open(j.dir, "journal", os.O_WRONLY|os.O_APPEND, 0)
	if errors.Is(err, fs.ErrNotExist) {
		f, err = confine.Open(j.dir, "journal", os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, 0o600)
		made = true
	}
	if err != nil {
		return err
	}
	j.at("before " + r.Kind)
	_, err = f.Write(line)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil && made {
		err = write.SyncFolder(j.dir, ".")
	}
	j.at("after " + r.Kind)
	return err
}

func (j *Journal) at(name string) {
	if j.boundary != nil && testing.Testing() {
		j.boundary(name)
	}
}
