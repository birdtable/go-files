package fileprint

import (
	"io/fs"
	"sync"
	"time"
)

// files is a made-up file system's stats by path, which a test changes. A path in fail answers
// its error.
type files struct {
	mu   sync.Mutex
	by   map[string]info
	fail map[string]error
}

type info struct {
	size int64
	mod  time.Time
	mode fs.FileMode
	id   sysID
}

func (i info) Name() string       { return "" }
func (i info) Size() int64        { return i.size }
func (i info) Mode() fs.FileMode  { return i.mode }
func (i info) ModTime() time.Time { return i.mod }
func (i info) IsDir() bool        { return i.mode.IsDir() }
func (i info) Sys() any           { return i.id }

func (f *files) stat(p string) (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail[p]; err != nil {
		return nil, err
	}
	i, ok := f.by[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return i, nil
}

func (f *files) set(p string, i info) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.by[p] = i
}

func (f *files) drop(p string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.by, p)
}

func (f *files) failWith(p string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == nil {
		f.fail = map[string]error{}
	}
	f.fail[p] = err
}

// begin is Begin on f, for a read that began at began: each path's identity is the one f holds for
// it.
func (f *files) begin(began time.Time, paths ...string) Look {
	return begin(&looker{stat: f.stat, id: func(fi fs.FileInfo) sysID {
		id, _ := fi.Sys().(sysID)
		return id
	}}, began, paths)
}

// take is a print of paths on f whose Begin and Take both look before anything changes.
func (f *files) take(began time.Time, paths ...string) Print { return f.begin(began, paths...).Take() }
