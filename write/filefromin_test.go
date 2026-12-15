package write

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

// chunked gives n bytes of a fixed pattern, at most size at a time, and counts its reads. It has
// no WriteTo, so io.Copy reads it through its buffer, and the test sees each read.
type chunked struct {
	n, size, at int
	reads       int
	fail        error // answered once n bytes are given, in place of io.EOF
}

func (c *chunked) Read(p []byte) (int, error) {
	if c.at >= c.n {
		if c.fail != nil {
			return 0, c.fail
		}
		return 0, io.EOF
	}
	c.reads++
	k := min(len(p), c.size, c.n-c.at)
	for i := range k {
		p[i] = byte((c.at + i) % 251)
	}
	c.at += k
	return k, nil
}

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i % 251)
	}
	return b
}

// FileFromIn writes every byte of a stream many times longer than io.Copy's 32 KiB buffer, given in
// reads of an odd size, over an old file, with nothing left beside it.
//
// What it costs when this fails: a database file put in a cache from a reader is cut at the first
// buffer, and its reader opens a file whose pages past it are gone.
func TestFileFromInWritesAStreamLongerThanABuffer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put0(t, filepath.Join(dir, "cache.db"), "old")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const n = 1<<20 + 7
	src := &chunked{n: n, size: 4093}
	if err := FileFromIn(root, "cache.db", src); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "cache.db"))
	if err != nil || !bytes.Equal(b, pattern(n)) {
		t.Errorf("cache.db holds %d bytes (%v), and want the %d bytes of the stream", len(b), err, n)
	}
	if src.reads < n/(32<<10) {
		t.Errorf("the stream was read %d times, and want at least one read for each 32 KiB", src.reads)
	}
	alone(t, dir, "cache.db")
}

// FileFromIn refuses a name that leads out of its root and a folder link inside it that leads
// out, with nothing written outside and the reader never read, as FileIn refuses them.
//
// What it costs when this fails: a name from a request ("../../etc/x"), or a link a less-trusted
// account planted in the cache folder, carries a streamed write out of the folder the program gave.
func TestFileFromInRefusesANameOrALinkOutOfItsRoot(t *testing.T) {
	t.Parallel()
	for row, name := range map[string]string{
		"a name out of the root":        filepath.Join("..", "out"),
		"a folder link out of the root": filepath.Join("up", "out"),
	} {
		t.Run(row, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			inner := filepath.Join(dir, "in")
			if err := os.Mkdir(inner, 0o700); err != nil {
				t.Fatal(err)
			}
			plantLink(t, dir, filepath.Join(inner, "up"))
			root, err := os.OpenRoot(inner)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			src := &chunked{n: 64 << 10, size: 4093}
			if err := FileFromIn(root, name, src); err == nil {
				t.Errorf("%s: FileFromIn wrote %s, and want it refused", row, name)
			}
			if src.reads != 0 {
				t.Errorf("%s: the reader was read %d times, and want none before the refusal", row, src.reads)
			}
			alone(t, dir, "in")
			alone(t, inner, "up")
		})
	}
}

// An error from the reader comes back wrapped, matching it by errors.Is, after more than one
// buffer of the stream is written to the temp file: the old file keeps its bytes exactly, and no
// temp file is left beside it.
//
// What it costs when this fails: a build that fails halfway leaves a half database at the name, or
// a temp file of its size in the cache on every failure, or an error the caller cannot tell apart.
func TestFileFromInLeavesTheOldFileAndNoTempOnAReaderError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	old := string(pattern(5000))
	put0(t, filepath.Join(dir, "cache.db"), old)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	boom := errors.New("the build failed")
	src := &chunked{n: 40 << 10, size: 4093, fail: boom}
	err = FileFromIn(root, "cache.db", src)
	if !errors.Is(err, boom) {
		t.Errorf("a reader that fails: %v, and want its error, matched by errors.Is", err)
	}
	if src.at != src.n {
		t.Errorf("the reader gave %d bytes before its error, and want all %d of them read", src.at, src.n)
	}
	holds(t, filepath.Join(dir, "cache.db"), old)
	alone(t, dir, "cache.db")
}

// unread fails the test it is given if it is read at all.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Errorf("the reader was read, and want it unread before the refusal")
	return 0, io.EOF
}

// Under Runnable, which reads a reader whole before the temp file is made, FileFromIn still
// refuses a name that leads out of its root, and a folder link inside it that leads out, before the
// reader is read, with nothing written outside.
//
// What it costs when this fails: a caller that streams a download into a root under Runnable loses
// the stream, which it cannot read again, and holds all of it in memory, for a name that was never
// going to be written.
func TestFileFromInRefusesANameOrALinkOutOfItsRootUnderRunnableWithTheReaderUnread(t *testing.T) {
	t.Parallel()
	for row, name := range map[string]string{
		"a name out of the root":        filepath.Join("..", "out"),
		"a folder link out of the root": filepath.Join("up", "out"),
	} {
		t.Run(row, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			inner := filepath.Join(dir, "in")
			if err := os.Mkdir(inner, 0o700); err != nil {
				t.Fatal(err)
			}
			plantLink(t, dir, filepath.Join(inner, "up"))
			root, err := os.OpenRoot(inner)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if err := FileFromIn(root, name, unread{t}, Runnable()); err == nil {
				t.Errorf("%s: FileFromIn under Runnable wrote %s, and want it refused", row, name)
			}
			alone(t, dir, "in")
			alone(t, inner, "up")
		})
	}
}

// panicking gives n bytes of chunked's pattern, then panics with p.
type panicking struct {
	chunked
	p any
}

func (s *panicking) Read(b []byte) (int, error) {
	if s.at >= s.n {
		panic(s.p)
	}
	return s.chunked.Read(b)
}

// recovered is f's error, and what it panicked with, recovered as a server recovers a handler's.
func recovered(f func() error) (p any, err error) {
	defer func() { p = recover() }()
	return nil, f()
}

// A reader that panics, after more than one buffer of the stream is written to the temp file,
// panics through FileFromIn and FileFrom with what it panicked with, and the old file keeps its
// bytes, with no temp file left beside it.
//
// What it costs when this fails: a server that streams a decoder's output into a cache, and
// recovers each request's panic, gains a temp file of up to the stream's size, and two open
// descriptors, for each stream that panics.
func TestAReaderThatPanicsLeavesTheOldFileAndNoTempFile(t *testing.T) {
	t.Parallel()
	for row, write := range cacheWriters() {
		t.Run(row, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			old := string(pattern(5000))
			put0(t, filepath.Join(dir, "cache.db"), old)
			boom := errors.New("the decoder panicked")
			src := &panicking{chunked{n: 96 << 10, size: 4093}, boom}
			p, err := recovered(func() error { return write(t, dir, src) })
			if pe, _ := p.(error); !errors.Is(pe, boom) {
				t.Errorf("%s: a reader that panics: panicked with %v (%v), and want its panic to go on", row, p, err)
			}
			holds(t, filepath.Join(dir, "cache.db"), old)
			alone(t, dir, "cache.db")
		})
	}
}

// A reader that panics through FileFromIn or FileFrom leaves no handle open as the panic goes on:
// not the temp file's two, and not the one FileFrom opens on the folder. The collector is off while
// it runs, so a handle left for a finalizer to close counts as left.
//
// What it costs when this fails: a server that recovers each request's panic keeps a handle on the
// cache folder for each stream that panics, till a collection; on Windows nothing can remove that
// folder meanwhile, as t.TempDir's cleanup found on windows-latest and windows-11-arm.
func TestAReaderThatPanicsLeavesNoHandleOpen(t *testing.T) { //nolint:paralleltest // serial: counts the process's open descriptors, and turns the garbage collector off
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	for row, write := range cacheWriters() {
		dir := t.TempDir()
		// One write first, so what a process opens once and keeps (the poller) is open before the count.
		if err := write(t, dir, bytes.NewReader([]byte("old"))); err != nil {
			t.Fatal(err)
		}
		src := &panicking{chunked{n: 96 << 10, size: 4093}, errors.New("the decoder panicked")}
		if n := leftOpen(t, dir, func() { _, _ = recovered(func() error { return write(t, dir, src) }) }); n != 0 {
			t.Errorf("%s: a reader that panics left %d handles open, and want none", row, n)
		}
	}
}

// cacheWriters write cache.db in dir from src: FileFromIn through a root opened on dir, and
// FileFrom by its path.
func cacheWriters() map[string]func(t *testing.T, dir string, src io.Reader) error {
	return map[string]func(t *testing.T, dir string, src io.Reader) error{
		"FileFromIn": func(t *testing.T, dir string, src io.Reader) error {
			t.Helper()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			return FileFromIn(root, "cache.db", src)
		},
		"FileFrom": func(t *testing.T, dir string, src io.Reader) error {
			t.Helper()
			return FileFrom(filepath.Join(dir, "cache.db"), src)
		},
	}
}

// A nil reader is refused by FileFromIn and FileFrom before a temp file is made, with an error
// matching fs.ErrInvalid and no panic, and the old file keeps its bytes.
//
// What it costs when this fails: a caller whose reader is nil on one path panics after a temp file
// is made, and leaves it in the folder.
func TestANilReaderIsRefusedBeforeATempFileIsMade(t *testing.T) {
	t.Parallel()
	for row, write := range cacheWriters() {
		t.Run(row, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			put0(t, filepath.Join(dir, "cache.db"), "old")
			p, err := recovered(func() error { return write(t, dir, nil) })
			if p != nil || !errors.Is(err, fs.ErrInvalid) {
				t.Errorf("%s: a nil reader: panicked with %v, answered %v, and want an error matching fs.ErrInvalid and no panic", row, p, err)
			}
			holds(t, filepath.Join(dir, "cache.db"), "old")
			alone(t, dir, "cache.db")
		})
	}
}
