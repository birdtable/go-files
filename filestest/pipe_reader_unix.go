//go:build unix

package filestest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: filestest waits on the pipe so a caller names no system call; go-files is the platform library that holds them
)

// pipeTick is how long one look at the pipe waits before the read looks at its bound and at the
// test's end again.
const pipeTick = 20 * time.Millisecond

// pipeEnd is the read end PipeReader answers.
//
// It asks select(2), and not poll(2) or Go's poller: macOS tells neither of those that the last
// writer has closed a pipe, which is why os.File has no deadline on one there (golang/go#24164).
// select calls the pipe ready on Linux and macOS alike when it holds bytes, and when a writer has
// come and every writer has gone, and not before the first writer.
type pipeEnd struct {
	t    testing.TB
	path string
	own  time.Duration

	mu   sync.Mutex // held for each look, so the descriptor is not closed under one
	fd   int
	done error // what every Read answers from now on
}

// pipeReader opens the read end of the pipe at path, which waits for no writer.
func pipeReader(t testing.TB, path string, own time.Duration) io.Reader {
	t.Helper()
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("filestest.PipeReader %s: open it to read: %v", path, err)
	}
	p := &pipeEnd{t: t, path: path, own: own, fd: fd}
	t.Cleanup(p.close)
	if fd >= unix.FD_SETSIZE {
		t.Fatalf("filestest.PipeReader %s: this process holds too many files: select takes no descriptor past %d, and the pipe's is %d", path, unix.FD_SETSIZE-1, fd)
	}
	return p
}

func (p *pipeEnd) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done = os.ErrClosed
	if err := unix.Close(p.fd); err != nil {
		p.t.Errorf("filestest.PipeReader %s: close it: %v", p.path, err)
	}
}

// Read is as PipeReader says.
func (p *pipeEnd) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	by := waitsUntil(p.t, p.own)
	for {
		if n, err := p.look(b, by); n > 0 || err != nil {
			return n, err
		}
	}
}

// look waits one tick for the pipe and reads it where it is ready, or where by has passed, as only
// the read then tells a writer that holds the pipe (EAGAIN) from none (0). 0 and no error is: not yet.
func (p *pipeEnd) look(b []byte, by time.Time) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.done != nil {
		return 0, p.done
	}
	late := !time.Now().Before(by)
	ready, err := readable(p.fd)
	if err != nil {
		return 0, p.fail(fmt.Errorf("wait for it: %w", err))
	}
	if !ready && !late {
		return 0, nil
	}
	n, err := unix.Read(p.fd, b)
	switch {
	case n > 0:
		return n, nil
	case err == nil && ready:
		p.done = io.EOF
		return 0, p.done
	case err == nil:
		return 0, p.fail(fmt.Errorf("no writer came: %w", os.ErrDeadlineExceeded))
	case !errors.Is(err, unix.EAGAIN) && !errors.Is(err, unix.EINTR):
		return 0, p.fail(fmt.Errorf("read it: %w", err))
	case late:
		return 0, p.fail(fmt.Errorf("a writer still holds the pipe, and wrote nothing more: %w", os.ErrDeadlineExceeded))
	}
	return 0, nil
}

// fail fails the test with err, which every Read then answers. It ends no goroutine, as a Read may
// be on one that is not the test's.
func (p *pipeEnd) fail(err error) error {
	p.done = fmt.Errorf("filestest.PipeReader %s: %w", p.path, err)
	p.t.Errorf("%v", p.done)
	return p.done
}

// readable is whether select calls fd ready to be read within one tick.
func readable(fd int) (bool, error) {
	var set unix.FdSet
	set.Set(fd)
	tick := unix.NsecToTimeval(pipeTick.Nanoseconds())
	n, err := unix.Select(fd+1, &set, nil, nil, &tick)
	if errors.Is(err, unix.EINTR) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("select: %w", err)
	}
	return n > 0, nil
}
