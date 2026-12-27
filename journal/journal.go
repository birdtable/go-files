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

// Forget removes a closed run's lines, by writing the journal again whole, and then its copies,
// with every other folder of copies no run in the journal names: what an earlier Forget that was
// stopped, or failed, left. So a run in the journal has all its copies, wherever a Forget stops. It
// refuses an open run with ErrOpen, touching nothing. A run the journal does not hold is refused
// matching fs.ErrNotExist, once the folders no run names are removed: Forget again finishes one
// that was stopped. An error after the lines are gone says the run is forgotten and copies are
// left, which the next Forget, of any run, removes.
func (j *Journal) Forget(id string) error {
	return j.locked(func(b *book) error {
		r := b.find(id)
		switch {
		case r == nil:
			return fmt.Errorf("journal: no run %q: %w", id, errors.Join(fs.ErrNotExist, j.sweep(b.unlisted)))
		case r.open():
			return ErrOpen
		}
		var rest []byte
		for n, line := range b.lines {
			if !slices.Contains(r.lines, n) {
				rest = append(rest, line...)
			}
		}
		j.at("before list")
		if err := write.FileIn(j.dir, "journal", rest); err != nil {
			return fmt.Errorf("journal: write the journal without run %q: %w", id, err)
		}
		j.at("after list")
		delete(b.byKey, runKey(id))
		if err := j.sweep(b.unlisted); err != nil {
			return fmt.Errorf("journal: run %q is forgotten, but its copies, or an earlier run's, are not all gone; the next Forget removes them: %w", id, err)
		}
		return nil
	})
}

// sweep removes each folder in copies whose name is of a run's form and whose key gone answers
// true for, and flushes copies where it removed one. Under the journal's lock a folder no run
// names is nobody's: Begin writes a run's line before it makes its folder, and a Change holds the
// lock until its end. Any other name stays. One folder's failure stops no other's removal.
func (j *Journal) sweep(gone func(key string) bool) error {
	entries, err := fs.ReadDir(j.dir.FS(), "copies")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list the folders of copies: %w", err)
	}
	removed := false
	for _, e := range entries {
		if !e.IsDir() || validRun(e.Name()) != nil || !gone(runKey(e.Name())) {
			continue
		}
		err = errors.Join(err, confine.RemoveAll(j.dir, filepath.Join("copies", e.Name())))
		removed = true
		j.at("after copies")
	}
	if removed {
		err = errors.Join(err, write.SyncFolder(j.dir, "copies"))
	}
	return err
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
