package fusetest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the package mounts and serves a FUSE file system by them
)

const (
	// mountLimit is how long one mount has: past it the mount is ended by force, each call that waits on
	// it answers an error, and the test fails.
	mountLimit = 20 * time.Second
	// serveGrace is how long the server has to see that its mount is gone.
	serveGrace = 5 * time.Second
)

// turn is held while a mount stands, so of two parallel subtests one waits, and no mount hides another.
var turn sync.Mutex //nolint:gochecknoglobals // the tests of one process share the folder mounted on, as they share the process

// mountFUSE mounts a file system this process serves on mountIn in the run's own tmpfs, with options and
// neither nosuid nor noexec, and answers that folder and what ends the mount. It fails t in a mount
// namespace that is also its parent process's, as where a person set the marker by hand, so the system's
// mounts never change.
func (h host) mountFUSE(t testing.TB, options []string) (dir string, end func()) {
	t.Helper()
	if err := ownMounts(os.Getppid()); err != nil {
		t.Fatalf("%s: %v", who, err)
	}
	if m, err := os.ReadFile("/proc/self/uid_map"); err != nil || !slices.Equal(strings.Fields(string(m)), []string{"0", "0", "4294967295"}) {
		h.unable(t, fmt.Sprintf("this is a user namespace, or can't be read as none (%v), and root there is not the system's", err))
	}
	turn.Lock()
	on := h.own + mountIn
	m, err := mountServed(on, options, h.stand)
	if err != nil {
		turn.Unlock()
		if cannot(err) {
			h.unable(t, err.Error())
		}
		t.Fatalf("%s: %v", who, err)
	}
	return on, func() {
		t.Helper()
		defer turn.Unlock()
		m.end(t)
	}
}

// ownMounts is an error unless this process's mount namespace is another than the process parent's.
func ownMounts(parent int) error {
	own, err := os.Readlink("/proc/self/ns/mnt")
	if err != nil {
		return fmt.Errorf("this process's mount namespace: %w", err)
	}
	other, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/mnt", parent))
	if err != nil {
		return fmt.Errorf("the mount namespace of the process that started this one: %w", err)
	}
	if own == other {
		return fmt.Errorf("this run has no mount namespace of its own (%s is its parent process's too), so it mounts nothing", own)
	}
	return nil
}

// served is a mount this process serves: the connection's file, the timer that ends it, and what the
// server answers once it is gone.
type served struct {
	on    string
	stand time.Duration
	fd    int
	late  *time.Timer
	cut   chan error // what the unmount past the limit answered
	done  chan error
}

// mountServed mounts the file system on the folder on, with options, and serves it, for stand at most.
func mountServed(on string, options []string, stand time.Duration) (*served, error) {
	fd, err := unix.Open("/dev/fuse", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/fuse: %w", err)
	}
	data := strings.Join(append([]string{fmt.Sprintf("fd=%d,rootmode=40000,user_id=0,group_id=0", fd)}, options...), ",")
	if err := unix.Mount("trust-test", on, "fuse.trust", 0, data); err != nil {
		return nil, errors.Join(fmt.Errorf("mount fuse on %s with %q: %w", on, options, err), unix.Close(fd))
	}
	m := &served{on: on, stand: stand, fd: fd, cut: make(chan error, 1), done: make(chan error, 1)}
	go func() { m.done <- serve(fd) }()
	m.late = time.AfterFunc(stand, func() { m.cut <- m.unmount() })
	return m, nil
}

// unmount ends the mount and, by force, its connection, so a call that waits on an answer returns.
func (m *served) unmount() error {
	if err := unix.Unmount(m.on, unix.MNT_FORCE|unix.MNT_DETACH); err != nil {
		return fmt.Errorf("unmount %s: %w", m.on, err)
	}
	return nil
}

// end ends the mount and its server, and fails t where the mount was past its limit, would not end, or
// was served wrongly.
func (m *served) end(t testing.TB) {
	t.Helper()
	if !m.late.Stop() {
		t.Errorf("%s: the body did not end within %v, and its mount was ended (%v)", who, m.stand, <-m.cut)
	} else if err := m.unmount(); err != nil {
		t.Errorf("%s: %v", who, err)
	}
	select {
	case err := <-m.done:
		if err != nil {
			t.Errorf("%s: the server: %v", who, err)
		}
	case <-time.After(serveGrace):
		t.Errorf("%s: the mount's server had not ended %v after it", who, serveGrace)
	}
	if err := unix.Close(m.fd); err != nil {
		t.Errorf("%s: close /dev/fuse: %v", who, err)
	}
}

// The requests of the FUSE protocol serve answers or lets go by, from linux/fuse.h.
const (
	fuseLookup      = 1
	fuseForget      = 2
	fuseGetattr     = 3
	fuseStatfs      = 17
	fuseInit        = 26
	fuseInterrupt   = 36
	fuseBatchForget = 42
)

// serve answers the kernel's requests on fd until the mount is gone, for a file system that holds
// one empty file, f, of mode 0644 in a folder of mode 0755, both root's.
func serve(fd int) error {
	const head = 40
	buf := make([]byte, 1<<17) // past the least the kernel takes, 8 KiB
	for {
		n, err := unix.Read(fd, buf)
		switch {
		case errors.Is(err, unix.ENODEV):
			return nil // unmounted
		case errors.Is(err, unix.EINTR), errors.Is(err, unix.ENOENT), errors.Is(err, unix.EAGAIN):
			continue // ENOENT is a request taken back before it was read
		case err != nil:
			return fmt.Errorf("read a request: %w", err)
		case n < head:
			return fmt.Errorf("a request of %d bytes, and want %d or more", n, head)
		}
		ne := binary.NativeEndian
		op := ne.Uint32(buf[4:])
		if op == fuseForget || op == fuseBatchForget || op == fuseInterrupt {
			continue // these take no answer
		}
		body, code := answer(op, ne.Uint64(buf[16:]), string(buf[head:n]))
		out := make([]byte, 16, 16+len(body))
		ne.PutUint32(out, uint32(16+len(body))) //nolint:gosec // G115: a body is the few dozen bytes answer makes
		ne.PutUint32(out[4:], uint32(code))     //nolint:gosec // G115: the protocol's error field is the errno negated, by its bits
		copy(out[8:], buf[8:16])                // the request's own number
		if _, err := unix.Write(fd, append(out, body...)); err != nil && !errors.Is(err, unix.ENOENT) && !errors.Is(err, unix.ENODEV) {
			return fmt.Errorf("answer request %d: %w", op, err)
		}
	}
}

// answer is the answer to the request op on node, whose argument is arg, and its error as the
// protocol has it, the errno negated. A request it does not know is ENOSYS, which the kernel takes as
// one the server has no need of.
func answer(op uint32, node uint64, arg string) (body []byte, code int32) {
	ne := binary.NativeEndian
	switch op {
	case fuseInit:
		body = make([]byte, 64)
		ne.PutUint32(body, 7)         // the protocol's major version
		ne.PutUint32(body[4:], 31)    // and minor
		ne.PutUint32(body[20:], 4096) // the most bytes of a write
		return body, 0
	case fuseLookup:
		if arg != "f\x00" {
			return nil, -int32(unix.ENOENT)
		}
		body = make([]byte, 40)
		ne.PutUint64(body, 2) // f's node
		return append(body, attr(2)...), 0
	case fuseGetattr:
		return append(make([]byte, 16), attr(node)...), 0
	case fuseStatfs:
		return make([]byte, 80), 0
	}
	return nil, -int32(unix.ENOSYS)
}

// attr is the attributes of node, as the kernel's struct fuse_attr: node 1 is the folder, any other
// the file.
func attr(node uint64) []byte {
	mode, links := uint32(unix.S_IFREG|0o644), uint32(1)
	if node == 1 {
		mode, links = unix.S_IFDIR|0o755, 2
	}
	b := make([]byte, 88)
	ne := binary.NativeEndian
	ne.PutUint64(b, node)
	ne.PutUint32(b[60:], mode)
	ne.PutUint32(b[64:], links)
	ne.PutUint32(b[80:], 4096) // the block size
	return b
}
