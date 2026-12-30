// Package fileprint keeps a fact read from files with the stats of those files, and says it still
// stands only while none of them moves. It is a freshness check, not a trust check: on Windows a
// writer can keep a file's size and set its time back, and the print then reads as before. It holds the
// file's identity too, so a file renamed over the path moves it: on Unix its device and inode, and
// on Windows its volume serial and file index. On Unix it also holds the change time, which no
// program can set back, so a rewrite in place moves it there and not on Windows. On Windows each
// look opens and closes one handle on the path, asking that a named pipe's server reached on the
// way may not act as the caller, and reads no content. The handle asks for the file's attributes
// alone, which holds no other opener off, and another program's rename over the path with POSIX
// semantics goes over it; a rename over the path by MoveFileEx, as Go's os.Rename does, is refused
// with "Access is denied" for that moment, as NTFS refuses it over any open file.
//
// A print is each path's stat: there or not, and for what is there its size, modification time,
// mode and identity. Asking whether it still stands is one stat a path: no process starts and no
// file's contents are read. A path that was not there is part of the print too, so a file made
// where the read looked for one moves it.
//
// Each path is looked at twice: first by [Begin], just before the fact is read, or by [Look.Add],
// as the read finds the path and before it opens it; and again by [Look.Take], just after the read.
// A print is settled only where it holds a path and every path read the same at both looks, and
// [Kept] never keeps a fact read with a print that is not settled. So a file removed, made, renamed
// over the path or written with its size or time changed during the read is not settled, and on
// Unix neither is one whose folder, or a link on the way to it, was turned to another during the
// read, nor one written in place with its size and time kept, by its change time. Each look sees
// the path as it is then, not between: a path changed during the read and put back before the
// second look, with its size, times and identity, reads the same at both. On Windows, whose stat
// gives no change time, a file written in place during the read with its size kept and its time set
// back reads the same at both too, and its stale fact may be kept until the file next changes.
//
// A file's time may tick in whole seconds, or coarser, so a file changed just before the read may
// change again after it and keep its size and its time. A print of a file whose time is within
// [Settle] of the read's start is not settled either. On Unix that time is the later of the
// modification and change times, so a file put in place just before the read with an old time set,
// as rsync -t, tar, cp -p and touch -r set it, is not settled. The time is the file system's clock
// and the read's start is this host's: on a mount whose server's clock runs behind this host's by
// more than Settle, as an NFS or SMB server's may, a file changed just before Begin may settle, and
// a second change inside its clock's tick, with its size kept, is not seen until the file next
// changes. cmd/go keeps the same window for the same reason (modTimeCutoff,
// cmd/go/internal/modindex/read.go).
//
// A cache asks [Print.Moved], which says that a file changed just before the read has moved, so the
// fact is read again. A watch asks [Print.Changed], which waits until a path reads otherwise.
package fileprint

import (
	"errors"
	"io/fs"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Settle is how near a file's time may be to the moment its read began, before or after it, and a
// fact read from it still be kept: a file changed within it may change again inside one tick of its
// file system's clock and read as unchanged. The time is the modification time, or on Unix the
// change time where that is later.
const Settle = 2 * time.Second

// seen is one path as a stat found it: there or not, failed or not, and for what is there its size,
// time, mode and identity (sysID).
type seen struct {
	path   string
	there  bool
	failed bool // a stat that failed for a reason other than the path not being there
	size   int64
	mod    time.Time
	mode   fs.FileMode
	id     sysID
	turned bool // set by Take alone: the path read otherwise at Take than at its first look
}

// same is whether two looks at a path read the same, whatever turned says.
func (s seen) same(o seen) bool {
	return s.there == o.there && s.failed == o.failed && s.size == o.size && s.mod.Equal(o.mod) &&
		s.mode == o.mode && s.id.same(o.id)
}

// latest is the later of the path's modification time and the change time its identity holds,
// which is the zero time on Windows.
func (s seen) latest() time.Time {
	if c := s.id.changed(); c.After(s.mod) {
		return c
	}
	return s.mod
}

// looker is how a print looks at a path: the system's stat and identity, or a test's own.
type looker struct {
	stat func(path string) (fs.FileInfo, error)
	id   func(fs.FileInfo) sysID
}

func (l looker) look(path string) seen {
	fi, err := l.stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return seen{path: path}
	}
	if err != nil {
		return seen{path: path, failed: true}
	}
	return seen{path: path, there: true, size: fi.Size(), mod: fi.ModTime(), mode: fi.Mode(), id: l.id(fi)}
}

// A Print is what each of a set of paths read as just after a fact was read from them. The zero
// Print holds no path and has moved.
type Print struct {
	by    *looker // nil in the zero Print
	seen  []seen
	young string // the first path not settled, "" for none
	any   bool   // whether young is set
}

// A Look is what each of a set of paths read as just before a fact was read from them, and the
// moment that read began. The zero Look holds no path, and its Take is the zero Print.
type Look struct {
	by    *looker // nil in the zero Look
	began time.Time
	seen  []seen
	added *added // the last Add's looks, nil for none
}

// added is one Add's looks and the Add before it. None is changed once made, so a copy of a Look
// shares those made before the copy and holds none the other makes after.
type added struct {
	seen   []seen
	before *added
}

// Begin notes the moment a read of a fact from paths begins and looks at each path. Call it just
// before the read, and the answer's Take just after. A relative path is held joined to the working
// folder as Begin found it, so a print says the same of it after a change of working folder, and in
// another process: on Unix joined as text to the working folder's path with its links followed, and
// cleaned of nothing, so a link before a .. is followed first, as the kernel reads it; on Windows by
// filepath.Abs. Paths and Moved answer the joined path. The path "" is left out: it names no file on
// any system, so nothing held for it could say that a fact is stale, and a print of "" alone is a
// print of no path.
func Begin(paths ...string) Look {
	abs := joined(paths)
	return begin(system(), time.Now(), abs)
}

// joined is each of paths but "", made absolute.
func joined(paths []string) []string {
	abs := make([]string, 0, len(paths))
	for _, p := range paths {
		if p != "" {
			abs = append(abs, absolute(p))
		}
	}
	return abs
}

func begin(by *looker, began time.Time, paths []string) Look {
	l := Look{by: by, began: began, seen: make([]seen, len(paths))}
	for i, path := range paths {
		l.seen[i] = by.look(path)
	}
	return l
}

// Add looks at each path now, for a read that finds its paths as it goes. Call it as the read finds
// a path and before it opens it: a file swapped, removed or made from then until Take is then not
// settled, as with a path given to Begin. Add a path the read looks for and does not find too. The
// read's start stays Begin's, which may be given no path, and Settle counts from it. A relative path
// is joined as Begin joins one, to the working folder at the moment of Add, and "" is left out as
// Begin leaves it out. A path added again is held again and its first look still counts, so a change
// between the two is not settled. Add on the zero Look leaves it the zero Look.
//
// A read that lists a folder adds the folder itself before it lists it, and a walk each folder it
// lists. The prints of the files it found say nothing of one made there later: only the folder's own
// print moves then, as its time does when an entry in it is made, removed or renamed. A FAT volume on
// Windows keeps a folder's time as it was when its entries change, so there no print sees a file made
// in a folder that was listed.
//
// Add cannot see what happened before it was called. A path added only after it was read has both
// its looks after the read, and reads the same at both where, during the read, its file was removed;
// or a folder above it, or a link on the way to it, was turned to another that holds an old file; or
// on Windows a file with an old time was made there or put in its place. The print is then settled
// and the stale fact is kept. Where a read can name its paths only once it is over, as another
// program's read does, call Begin with the paths it found, read again, and keep the second fact only
// if that read found the same paths.
//
// A copy of a Look is a Look of its own: what is added to one is not in the other. Add is not safe
// for use by several goroutines at once.
func (l *Look) Add(paths ...string) {
	if l.by == nil {
		return
	}
	abs := joined(paths)
	a := &added{seen: make([]seen, len(abs)), before: l.added}
	for i, path := range abs {
		a.seen[i] = l.by.look(path)
	}
	l.added = a
}

// first is the first look at each path: Begin's, then each Add's in turn.
func (l Look) first() []seen {
	var looks [][]seen
	for a := l.added; a != nil; a = a.before {
		looks = append(looks, a.seen)
	}
	looks = append(looks, l.seen)
	slices.Reverse(looks)
	return slices.Concat(looks...)
}

// Take is the print of the paths Begin and Add looked at, each looked at again. Take it just after
// the read: a path that reads otherwise than at its first look is not settled, nor one whose time is
// within Settle of the read's start, nor a print of no path.
func (l Look) Take() Print {
	if l.by == nil {
		return Print{}
	}
	first := l.first()
	p := Print{by: l.by, seen: make([]seen, len(first))}
	for i, before := range first {
		s := l.by.look(before.path)
		s.turned = !s.same(before)
		p.seen[i] = s
		if !p.any && (s.failed || s.turned || s.there && !s.latest().Before(l.began.Add(-Settle))) {
			p.young, p.any = before.path, true
		}
	}
	return p
}

// Settled is whether the print holds a path, every path read the same at its first look and at Take,
// every path's time is older than Settle before the read's start, and every path's stat answered:
// only a settled print says a fact still stands. A print of no path is not settled, as nothing it
// holds could ever say that its fact is stale.
func (p Print) Settled() bool { return len(p.seen) > 0 && !p.any }

// Moved is the first path that no longer reads as the print found it, and true, or "" and false
// where every path reads the same. A path whose stat now fails, for a reason other than its not
// being there, has moved. A print not settled has moved at its first unsettled path, and a print of
// no path, the zero Print among them, has moved at "".
func (p Print) Moved() (string, bool) {
	if len(p.seen) == 0 {
		return "", true
	}
	if p.any {
		return p.young, true
	}
	for _, s := range p.seen {
		if now := p.by.look(s.path); now.failed || !now.same(s) {
			return s.path, true
		}
	}
	return "", false
}

// Changed is for a watch: the first path that reads otherwise now than at Take, or that read
// otherwise at Take than at its first look, and true; or "" and false. Unlike Moved it does not
// count a file as changed for a time within Settle of the read's start, so a watch begun on a file
// just written does not fire until the file is written again. It counts a file swapped during the
// read, since the fact may be the old file's.
//
// A path whose stat failed at both looks and still fails has not changed; one whose stat begins or
// stops failing has. The zero Print has changed at "", and so has a print DecodePrint read back as
// one that has moved. A print Take gave of no path never changes.
//
// It gives up what Settle is for: a file written again inside one tick of its file system's clock,
// with its size kept, is not seen until it next changes. So no fact may be kept on its answer: only
// Settled and Moved say that a fact still stands. It sees each path as it is at the call, so one
// changed and put back between two calls, with its size, times and identity, has not changed.
func (p Print) Changed() (string, bool) {
	if p.by == nil {
		return "", true
	}
	for _, s := range p.seen {
		if s.turned || !p.by.look(s.path).same(s) {
			return s.path, true
		}
	}
	return "", false
}

// Paths are the paths the print holds, in the order Begin and then Add were given them, each
// relative one joined to the working folder as that call found it. "" is never among them.
func (p Print) Paths() []string {
	out := make([]string, len(p.seen))
	for i, s := range p.seen {
		out[i] = s.path
	}
	return out
}

// Kept holds one kind of fact by key, each with the print it rests on. Its zero value is ready to
// use, and it is safe for use by several goroutines. The facts it hands back are shared by every
// caller, so none may change one.
type Kept[K comparable, V any] struct {
	mu     sync.Mutex
	by     map[K]kept[V]
	hits   atomic.Int64
	misses atomic.Int64
}

type kept[V any] struct {
	v     V
	print Print
}

// Get is the fact at key: the one kept, while its print has not moved, or else read's. read calls
// Begin before it reads the fact and hands back the answer's Take. A fact read with a print that is
// not settled is handed back and not kept, and a read that fails keeps nothing and drops what was
// kept at key.
func (k *Kept[K, V]) Get(key K, read func() (V, Print, error)) (V, error) {
	k.mu.Lock()
	was, ok := k.by[key]
	k.mu.Unlock()
	if ok {
		if _, moved := was.print.Moved(); !moved {
			k.hits.Add(1)
			return was.v, nil
		}
	}
	k.misses.Add(1)
	v, p, err := read()
	k.mu.Lock()
	defer k.mu.Unlock()
	if err != nil || !p.Settled() {
		delete(k.by, key)
		return v, err
	}
	if k.by == nil {
		k.by = map[K]kept[V]{}
	}
	k.by[key] = kept[V]{v: v, print: p}
	return v, nil
}

// Counts is how many Gets found their fact kept (hits) and how many read it (misses), since k was
// made.
func (k *Kept[K, V]) Counts() (hits, misses int64) { return k.hits.Load(), k.misses.Load() }
