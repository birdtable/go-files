package clone_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test reads a volume's file system type by statfs, and names EXDEV

	"github.com/birdtable/go-files/clone"
	"github.com/birdtable/go-files/internal/imagetest"
)

// fsType fails t unless the folder p is on a volume of the kind want, as fstatfs names it.
func fsType(t *testing.T, p, want string) {
	t.Helper()
	var st unix.Statfs_t
	if err := unix.Statfs(p, &st); err != nil || unix.ByteSliceToString(st.Fstypename[:]) != want {
		t.Fatalf("%s is on %q (%v), want %s", p, unix.ByteSliceToString(st.Fstypename[:]), err, want)
	}
}

// cloneable answers a folder of the test's own on a file system that can clone: on macOS, the
// test's temporary folder, on the APFS volume the system is on.
func cloneable(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	fsType(t, dir, "apfs")
	return dir
}

// acl answers ls -le's lines for the entry p: its ACL, one entry a line, beneath its own line.
func acl(t *testing.T, p string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "/bin/ls", "-led", p).CombinedOutput() //nolint:gosec // G204: ls by its full path, on the test's own entry
	if err != nil {
		t.Fatalf("ls -led %s: %v: %s", p, err, out)
	}
	return string(out)
}

// chmodACL gives the entry p the ACL entry rule by chmod +a.
func chmodACL(t *testing.T, rule, p string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "/bin/chmod", "+a", rule, p).CombinedOutput(); err != nil { //nolint:gosec // G204: chmod by its full path, on the test's own entry
		t.Fatalf("chmod +a %q %s: %v: %s", rule, p, err, out)
	}
}

// What it costs when this fails: a tree on APFS, the Mac's own file system, is not cloned, or its
// clone differs from it in bytes, permissions, a file's times, links or extended attributes, or is
// not what clone's doc says darwin makes: a file's setuid and setgid bits off, a folder's times the
// clone's own, the ACL dst's parent passes down on dst alone, and no ACL of src's.
func TestTreeClonesATreeOnAPFS(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fsType(t, dir, "apfs")
	src, parent := filepath.Join(dir, "src"), filepath.Join(dir, "parent")
	dst := filepath.Join(parent, "dst")
	for _, d := range []string{src, parent} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	makeTree(t, src)
	heldModes(t, src)
	const attr, val = "com.birdtable.clone", "kept"
	big := filepath.Join(src, "big.bin")
	if err := unix.Lsetxattr(big, attr, []byte(val), 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(parent, -1, os.Getgid()); err != nil { //nolint:forbidigo // arch.ports.24: go-files is the platform library; the test puts dst's parent in the account's own group, so the clone's group is the account's
		t.Fatal(err)
	}
	const own, passed = "everyone deny chown", "everyone inherited allow readattr"
	chmodACL(t, own, big)
	if got := acl(t, big); !strings.Contains(got, own) {
		t.Fatalf("src's big.bin has the ACL %q after chmod +a, want %q", got, own)
	}
	chmodACL(t, "everyone allow readattr,file_inherit,directory_inherit", parent)
	if err := clone.Tree(t.Context(), src, dst); err != nil {
		t.Fatalf("Tree on APFS: %v", err)
	}
	sameTree(t, src, dst)
	buf := make([]byte, 64)
	if n, err := unix.Lgetxattr(filepath.Join(dst, "big.bin"), attr, buf); err != nil || string(buf[:n]) != val {
		t.Errorf("big.bin's %s is %q (%v), want %q: darwin keeps extended attributes", attr, buf[:max(n, 0)], err, val)
	}
	if got := acl(t, dst); !strings.Contains(got, passed) {
		t.Errorf("dst has the ACL %q, want %q, passed down from its parent", got, passed)
	}
	if got := acl(t, filepath.Join(dst, "big.bin")); strings.Contains(got, "\n 0: ") {
		t.Errorf("the clone's big.bin has the ACL %q, want none: neither src's %q nor one passed down", got, own)
	}
}

// What it costs when this fails: Tree answers some other error, or leaves a dst, where the file
// system cannot clone (HFS+) or the two ends are on two volumes, so a caller cannot tell "copy
// instead" from a failure.
func TestTreeRefusesOnHFSAndAcrossVolumesWithErrNoClone(t *testing.T) {
	t.Parallel()
	imagetest.Turn(t)
	dir := t.TempDir()
	img, mnt := filepath.Join(dir, "hfs.dmg"), filepath.Join(dir, "hfs")
	t.Cleanup(func() { imagetest.Detach(t, img, mnt, imagetest.Ejects()) })
	makeHFS := func(ctx context.Context, kind, img string) error {
		return imagetest.Make(ctx, kind, "20m", "clone", img)
	}
	if err := imagetest.MadeAgain(t, makeHFS, "JHFS+", img, mnt); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(mnt, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/hdiutil", "attach", "-nobrowse", "-mountpoint", mnt, img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		t.Fatalf("hdiutil attach: %v: %s", err, out)
	}
	fsType(t, mnt, "hfs")

	onHFS := filepath.Join(mnt, "src")
	if err := os.Mkdir(onHFS, 0o755); err != nil {
		t.Fatal(err)
	}
	makeTree(t, onHFS)
	onAPFS := filepath.Join(dir, "src")
	if err := os.Mkdir(onAPFS, 0o755); err != nil {
		t.Fatal(err)
	}
	makeTree(t, onAPFS)

	for _, c := range []struct {
		why      string
		src, dst string
		errno    error // nil: any of the three ErrNoClone wraps
	}{
		{"within HFS+", onHFS, filepath.Join(mnt, "dst"), nil},
		{"from APFS to HFS+", onAPFS, filepath.Join(mnt, "across"), unix.EXDEV},
	} {
		err := clone.Tree(t.Context(), c.src, c.dst)
		if !errors.Is(err, clone.ErrNoClone) || (c.errno != nil && !errors.Is(err, c.errno)) {
			t.Errorf("Tree %s: %v, want ErrNoClone wrapping %v", c.why, err, c.errno)
		}
		if _, err := os.Lstat(c.dst); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Tree %s left dst %s (%v), want none", c.why, c.dst, err)
		}
	}
}

// What it costs when this fails: clone's doc says darwin clones a FIFO or a socket in src, which
// Linux's walk refuses, and a caller on darwin is handed something else: a refusal, or a clone
// without them.
func TestTreeClonesAFIFOAndASocketOnAPFS(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fsType(t, dir, "apfs")
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(src, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	// sun_path holds 104 bytes on darwin, and src's path may be longer (CI's TMPDIR is long on
	// purpose), so the socket is bound through a symbolic link to src at a short path in /tmp: bind
	// follows the link and makes the socket in src itself, on src's volume, with no rename.
	short, err := os.MkdirTemp("/tmp", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	link := filepath.Join(short, "l")
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	bound := filepath.Join(link, "sock")
	if err := unix.Bind(fd, &unix.SockaddrUnix{Name: bound}); err != nil {
		t.Fatalf("bind %s (%d bytes, of sun_path's 104): %v", bound, len(bound), err)
	}
	if err := clone.Tree(t.Context(), src, dst); err != nil {
		t.Fatalf("Tree of a src with a FIFO and a socket on APFS: %v, want them cloned", err)
	}
	for name, want := range map[string]fs.FileMode{"fifo": fs.ModeNamedPipe, "sock": fs.ModeSocket} {
		if info, err := os.Lstat(filepath.Join(dst, name)); err != nil || info.Mode().Type() != want {
			t.Errorf("the clone's %s is %v (%v), want a %v", name, info, err, want)
		}
	}
}
