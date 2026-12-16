// Package fileprint keeps a fact read from files with the stats of those files, and says it still
// stands only while none of them moves. It is a freshness check, not a trust check: on Windows a
// writer can keep a file's size and set its time back, and the print then reads as before. It holds the
// file's identity too, so a file renamed over the path moves it: on Unix its device and inode, and
// on Windows its volume serial and file index. On Unix it also holds the change time, which no
// program can set back, so a rewrite in place moves it there and not on Windows. On Windows each
// look opens and closes one handle on the path, asking that a named pipe's server reached on the
// way may not act as the caller, and reads no content.
//
// A print is each path's stat, taken just after the fact was read: there or not, and for what is
// there its size, modification time and mode. Asking whether it still stands is one stat a path:
// no process starts and no file's contents are read. A path that was not there is part of the print
// too, so a file made where the read looked for one moves it.
//
// A file's time may tick in whole seconds, or coarser, so a file changed just before or during the
// read may change again and keep its size and its time. A print of a file whose time is within
// [Settle] of the read's start is not settled, and [Kept] never keeps a fact read from one. On Unix
// that time is the later of the modification and change times, so a file written or put in place
// during the read with an old time set, as rsync -t, tar, cp -p and touch -r set it, is not settled
// either. On Windows, whose stat gives no change time, such a file may settle and its stale fact be
// kept until the file next changes. cmd/go keeps the same window for the same reason
// (modTimeCutoff, cmd/go/internal/modindex/read.go).
package fileprint

import (
	"errors"
	"io/fs"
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
}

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
	any   bool   // whether young is set; a path may be ""
}

// Take is the print of paths, for a fact whose read began at began. Take it after the read, so a
// file changed during the read is either seen changed or not settled.
func Take(began time.Time, paths ...string) Print {
	return take(system(), began, paths)
}

func take(by *looker, began time.Time, paths []string) Print {
	p := Print{by: by, seen: make([]seen, len(paths))}
	for i, path := range paths {
		s := by.look(path)
		p.seen[i] = s
		if !p.any && (s.failed || s.there && !s.latest().Before(began.Add(-Settle))) {
			p.young, p.any = path, true
		}
	}
	return p
}

// Settled is whether every path's time is older than Settle before the read's start and every
// path's stat answered: only a settled print says a fact still stands.
func (p Print) Settled() bool { return p.by != nil && !p.any }

// Moved is the first path that no longer reads as the print found it, and true, or "" and false
// where every path reads the same. A path whose stat now fails, for a reason other than its not
// being there, has moved. A print not settled has moved at its first unsettled path, and the zero
// Print has moved at "".
func (p Print) Moved() (string, bool) {
	if p.by == nil {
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

// Paths are the paths the print holds, in the order Take was given them.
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

// Get is the fact at key: the one kept, while its print has not moved, or else read's. read is
// handed the moment its read began, for its Take. A fact read with a print that is not settled is
// handed back and not kept, and a read that fails keeps nothing and drops what was kept at key.
func (k *Kept[K, V]) Get(key K, read func(began time.Time) (V, Print, error)) (V, error) {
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
	v, p, err := read(time.Now())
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
