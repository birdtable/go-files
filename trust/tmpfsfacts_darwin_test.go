package trust

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: the test reads the mount it made by statfs; go-files is the platform library that holds the system calls
)

// tmpfsOn is the folder the tmpfs is mounted on, made for it and removed with it.
const tmpfsOn = "/Volumes/go-files-tmpfs"

// What it costs when this fails: macOS reports another type, folder, owner or flag of a tmpfs volume
// than the ones written here, and nothing else says so.
//
// It wants root, and runs on CI's macOS alone, whose account has it by sudo -n, which never asks for a
// password: it mounts one tmpfs of at most 1 MB on a folder of its own in /Volumes, puts one empty
// file on it, and takes both off however the test ends. There a mount that cannot be made, or taken
// off, is red.
func TestWhatMacOSReportsOfATmpfsVolume(t *testing.T) {
	t.Parallel()
	if os.Getenv("CI") == "" || os.Getenv("GITHUB_ACTIONS") != "true" { // CI, both kept by TestMain as the test binary started with them; a person's shell may set the first
		// A skip fails the run (tests.admission.5), so the test logs and reads nothing here.
		t.Log("a tmpfs mount wants root, which CI's macOS account alone is sure to have by sudo -n, so nothing is read")
		return
	}
	const d = tmpfsOn
	f := filepath.Join(d, "f")
	asRoot(t, "/bin/mkdir", "-m", "0755", d) // which fails where the folder is there already
	t.Cleanup(func() { asRoot(t, "/bin/rmdir", d) })
	t.Cleanup(func() { // runs first
		if mounted(t, d) {
			asRoot(t, "/sbin/umount", "-f", d)
		}
		if mounted(t, d) {
			t.Errorf("the tmpfs on %s is still mounted after its cleanup", d)
		}
	})
	asRoot(t, "/sbin/mount_tmpfs", "-s", "1m", d)
	asRoot(t, "/usr/bin/touch", f)
	file, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	var byName, byFile, byNumber unix.Statfs_t
	if err := unix.Statfs(f, &byName); err != nil {
		t.Errorf("statfs of the file's name: %v", err)
	}
	if err := unix.Fstatfs(int(file.Fd()), &byFile); err != nil {
		t.Errorf("fstatfs of the open file: %v", err)
	}
	if err := unix.Statfs(fmt.Sprintf("/dev/fd/%d", file.Fd()), &byNumber); err != nil {
		t.Errorf("statfs of the open file's name in /dev/fd: %v", err)
	}
	for _, c := range []struct {
		of       string
		st       *unix.Statfs_t
		kind, on string
	}{
		{"the file's name", &byName, "tmpfs", d},
		{"the open file", &byFile, "tmpfs", d},
		{"the open file's name in /dev/fd", &byNumber, "devfs", "/dev"},
	} {
		kind, on := unix.ByteSliceToString(c.st.Fstypename[:]), unix.ByteSliceToString(c.st.Mntonname[:])
		t.Logf("%s: type %q, mounted on %q, owner %d, flags %#x", c.of, kind, on, c.st.Owner, c.st.Flags)
		if kind != c.kind || on != c.on || c.st.Owner != 0 || c.st.Flags&unix.MNT_IGNORE_OWNERSHIP != 0 {
			t.Errorf("%s: want type %q, mounted on %q, owner 0, and no MNT_IGNORE_OWNERSHIP, %#x, in the flags", c.of, c.kind, c.on, unix.MNT_IGNORE_OWNERSHIP)
		}
	}
}

// asRoot runs the program at the full path args[0], with literal arguments, as root by sudo -n, and
// fails the test with what it said where it fails. A cleanup calls it too, after t's context ends.
func asRoot(t *testing.T, args ...string) {
	t.Helper()
	ctx, stop := context.WithTimeout(context.WithoutCancel(t.Context()), 30*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, "/usr/bin/sudo", append([]string{"-n"}, args...)...) //nolint:gosec // G204: sudo and one of five programs, by full path with literal arguments
	cmd.WaitDelay = 5 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sudo -n %q: %v: %s", args, err, out)
	}
}
