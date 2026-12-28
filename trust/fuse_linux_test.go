package trust

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: the test mounts and serves a FUSE file system by them; go-files is the platform library that holds the system calls
)

const (
	liveFUSETest = "TestOnLinuxARealFUSEMountOpenToOthersIsRefusedUntilTheKernelChecksItsModes"
	liveFUSEArg  = "trust-live-fuse"
	liveFUSERan  = "the live FUSE rows ran"
	// liveFUSEOn is the folder each row's mount is made on, and the one a row names in Who.Mounts.
	liveFUSEOn = "/mnt"
	// liveFUSELimit is how long one mount has for its rows: past it the mount is aborted, each call that
	// waits on it answers an error, and the row fails.
	liveFUSELimit = 20 * time.Second
)

// What it costs when this fails: the kernel writes allow_other and default_permissions elsewhere than
// where trust reads them, and a key, program or folder on a real FUSE mount open to every account
// passes on a mode the kernel never checks, or one whose modes it does check is refused; or a mount of
// root's that the caller names in Who.Mounts is refused all the same. Every other row of the rule rests
// on mountinfo lines the tests wrote.
//
// It wants root, and runs on CI's Linux alone, whose account has it by sudo -n: this test runs again
// as root in a mount namespace of its own, which ends with it and its mounts.
func TestOnLinuxARealFUSEMountOpenToOthersIsRefusedUntilTheKernelChecksItsModes(t *testing.T) {
	if slices.Contains(os.Args, liveFUSEArg) {
		liveFUSE(t, "allow_other", Who{}, refusal{want: ErrMount, says: openServer})
		liveFUSE(t, "allow_other", Who{Mounts: []string{liveFUSEOn}}, refusal{})
		liveFUSE(t, "allow_other,default_permissions", Who{}, refusal{})
		t.Log(liveFUSERan)
		return
	}
	t.Parallel()
	if os.Getenv("GITHUB_ACTIONS") != "true" { // CI, which TestMain keeps
		// A skip fails the run (tests.admission.5), so the row logs and shows nothing here.
		t.Log("a FUSE mount wants root, which CI's Linux account alone is sure to have by sudo -n, so the row shows nothing")
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-n", "unshare", "--mount", exe, "-test.run=^" + liveFUSETest + "$", "-test.count=1", "-test.timeout=90s", "-test.v", liveFUSEArg}
	cmd := exec.CommandContext(t.Context(), "sudo", args...) //nolint:gosec // G204: sudo, unshare and this test binary, with literal flags
	cmd.WaitDelay = 5 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), liveFUSERan) {
		t.Errorf("this test in sudo -n unshare --mount: %v:\n%s", err, out)
	}
}

// liveFUSE mounts a file system this process serves on liveFUSEOn, as root, with the options opts and
// neither nosuid nor noexec, and wants each call, given who, to answer want for the file f there.
func liveFUSE(t *testing.T, opts string, who Who, want refusal) {
	t.Helper()
	const d = liveFUSEOn
	row := opts
	if len(who.Mounts) > 0 {
		row += ", named in Who.Mounts"
	}
	fd, err := unix.Open("/dev/fuse", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open /dev/fuse: %v", err)
	}
	defer unix.Close(fd)
	if err := unix.Mount("trust-test", d, "fuse.trust", 0, fmt.Sprintf("fd=%d,rootmode=40000,user_id=0,group_id=0,%s", fd, opts)); err != nil {
		t.Fatalf("mount fuse on %s with %s: %v", d, row, err)
	}
	served := make(chan error, 1)
	go func() { served <- serveFUSE(fd) }()
	// An unmount by force ends the connection, so a call that waits on an answer returns.
	end := func() error { return unix.Unmount(d, unix.MNT_FORCE|unix.MNT_DETACH) }
	late := time.AfterFunc(liveFUSELimit, func() { _ = end() })
	defer func() {
		if !late.Stop() {
			t.Errorf("%s: the mount did not answer within %v", row, liveFUSELimit)
		} else if err := end(); err != nil {
			t.Fatalf("unmount %s: %v", d, err)
		}
		if err := <-served; err != nil {
			t.Errorf("%s: the server: %v", row, err)
		}
	}()

	f := filepath.Join(d, "f")
	n, err := look(f)
	if err != nil || n.fsType != fuseMagic || n.kind != "fuse.trust" || n.mounter != "uid:0" || n.mountedOn != d || n.nosuid || n.noexec {
		t.Errorf("%s: %s read as of type %#x, %q, mounted by %q on %q, nosuid %v, noexec %v, %v; want FUSE's, mounted by uid:0 on %s with neither flag",
			row, f, n.fsType, n.kind, n.mounter, n.mountedOn, n.nosuid, n.noexec, err, d)
	}
	_, err = Path(f, File, who)
	wantRefused(t, row+": Path", err, want)
	file, err := os.Open(f)
	if err != nil {
		t.Errorf("%s: open: %v", row, err)
		return
	}
	defer file.Close()
	wantRefused(t, row+": Held", Held(file, File, who), want)
	_, err = ReadOwned(f, "uid:0", false, 10, who)
	wantRefused(t, row+": ReadOwned", err, want)
}

// The requests of the FUSE protocol serveFUSE answers or lets go by, from linux/fuse.h.
const (
	fuseLookup      = 1
	fuseForget      = 2
	fuseGetattr     = 3
	fuseStatfs      = 17
	fuseInit        = 26
	fuseInterrupt   = 36
	fuseBatchForget = 42
)

// serveFUSE answers the kernel's requests on fd until the mount is gone, for a file system that holds
// one empty file, f, of mode 0644 in a folder of mode 0755, both root's.
func serveFUSE(fd int) error {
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
		body, code := fuseAnswer(op, ne.Uint64(buf[16:]), string(buf[head:n]))
		out := make([]byte, 16, 16+len(body))
		ne.PutUint32(out, uint32(16+len(body)))
		ne.PutUint32(out[4:], uint32(code))
		copy(out[8:], buf[8:16]) // the request's own number
		if _, err := unix.Write(fd, append(out, body...)); err != nil && !errors.Is(err, unix.ENOENT) && !errors.Is(err, unix.ENODEV) {
			return fmt.Errorf("answer request %d: %w", op, err)
		}
	}
}

// fuseAnswer is the answer to the request op on node, whose argument is arg, and its error as the
// protocol has it, the errno negated. A request it does not know is ENOSYS, which the kernel takes as
// one the server has no need of.
func fuseAnswer(op uint32, node uint64, arg string) (body []byte, code int32) {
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
		return append(body, fuseAttr(2)...), 0
	case fuseGetattr:
		return append(make([]byte, 16), fuseAttr(node)...), 0
	case fuseStatfs:
		return make([]byte, 80), 0
	}
	return nil, -int32(unix.ENOSYS)
}

// fuseAttr is the attributes of node, as the kernel's struct fuse_attr: node 1 is the folder, any other
// the file.
func fuseAttr(node uint64) []byte {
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
