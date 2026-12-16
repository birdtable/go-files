package clone_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test reads a file's access time from its *syscall.Stat_t
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test names file systems by their statfs magic, and EXDEV

	"github.com/birdtable/go-files/clone"
)

// sharedExtents answers how many of the file p's extents filefrag maps, and how many of them it
// flags shared, after a sync. filefrag (e2fsprogs, on every Ubuntu runner) asks the kernel by the
// FIEMAP ioctl, which x/sys does not bind and which no file of the module may make by number.
func sharedExtents(t *testing.T, p string) (mapped, shared int) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "filefrag", "-s", "-v", p).CombinedOutput() //nolint:gosec // G204: filefrag, and a path the test made; no shell reads them
	if err != nil {
		t.Fatalf("filefrag -s -v %s: %v\n%s", p, err, out)
	}
	// An extent's line is "   0:        0..      31:      24..      55:     32:             last,shared,eof".
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasSuffix(fields[0], ":") || strings.Trim(fields[0], "0123456789:") != "" || fields[0] == ":" {
			continue
		}
		mapped++
		if strings.Contains(","+fields[len(fields)-1]+",", ",shared,") {
			shared++
		}
	}
	return mapped, shared
}

// reflinkMount answers GO_FILES_REFLINK, the folder of the reflink file system CI's Linux jobs
// mount (.github/ci/prepare.sh), with a folder of the test's own made in it. A run off CI with no
// mount named answers "" and logs that the row shows nothing; a CI run with none named fails, so
// the row cannot pass there by showing nothing.
func reflinkMount(t *testing.T) string {
	t.Helper()
	mount := os.Getenv("GO_FILES_REFLINK")
	if mount == "" {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			t.Fatal("GO_FILES_REFLINK is unset on CI: .github/ci/prepare.sh mounts the reflink file system and names it")
		}
		t.Log("GO_FILES_REFLINK is unset off CI, so the reflink row shows nothing here")
		return ""
	}
	var st unix.Statfs_t
	if err := unix.Statfs(mount, &st); err != nil || (magic(st) != unix.XFS_SUPER_MAGIC && magic(st) != unix.BTRFS_SUPER_MAGIC) {
		t.Fatalf("GO_FILES_REFLINK %s is a file system of magic %#x (%v), want XFS or btrfs", mount, magic(st), err)
	}
	dir, err := os.MkdirTemp(mount, "clone-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

// cloneable answers a folder of the test's own on a file system that can clone: on Linux, one in
// the reflink mount, or "" off CI with none named, where the row shows nothing.
func cloneable(t *testing.T) string {
	t.Helper()
	return reflinkMount(t)
}

// magic answers st's file system magic as the kernel's unsigned 32 bits. Statfs_t.Type holds it
// as an int64 on 64-bit systems and as an int32 on 32-bit ones, where btrfs's reads negative.
func magic(st unix.Statfs_t) uint32 {
	return uint32(st.Type)
}

// onKind fails t on CI unless the folder p is on a file system of the magic want, and off CI
// answers false where it is not, logging that the case shows nothing there.
func onKind(t *testing.T, p string, want uint32, name string) bool {
	t.Helper()
	var st unix.Statfs_t
	if err := unix.Statfs(p, &st); err != nil {
		t.Fatal(err)
	}
	if magic(st) == want {
		return true
	}
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		t.Fatalf("%s is a file system of magic %#x on CI, want %s", p, magic(st), name)
	}
	t.Logf("%s is not %s here, so its case shows nothing", p, name)
	return false
}

// What it costs when this fails: a tree on a file system that clones is not cloned, or is copied
// in full, or its clone differs from it in bytes, modes, times or links, or two names of one file
// come out as one.
func TestTreeClonesATreeOnAReflinkFileSystem(t *testing.T) {
	t.Parallel()
	dir := reflinkMount(t)
	if dir == "" {
		return
	}
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	makeTree(t, src)
	heldModes(t, src)
	if err := os.Link(filepath.Join(src, "big.bin"), filepath.Join(src, "big.link")); err != nil {
		t.Fatal(err)
	}
	if err := clone.Tree(t.Context(), src, dst); err != nil {
		t.Fatalf("Tree on %s: %v", dir, err)
	}
	// The access times first: sameTree reads each file, which sets its access time.
	for _, name := range []string{"big.bin", "setgid", "sub/inner.txt"} {
		fi, err := os.Lstat(filepath.Join(dst, name))
		if err != nil {
			t.Fatal(err)
		}
		if a := fi.Sys().(*syscall.Stat_t).Atim; a.Sec != at || a.Nsec != 0 {
			t.Errorf("%s was read at %d.%09d, want %d", name, a.Sec, a.Nsec, at)
		}
	}
	sameTree(t, src, dst)
	big, link := filepath.Join(dst, "big.bin"), filepath.Join(dst, "big.link")
	if a, b := mustStat(t, big), mustStat(t, link); os.SameFile(a, b) {
		t.Errorf("%s and %s are one file, want two clones", big, link)
	}
	if mapped, shared := sharedExtents(t, big); mapped == 0 || shared != mapped {
		t.Errorf("%s maps %d extents, %d of them shared, want every one shared: a clone", big, mapped, shared)
	}
}

func mustStat(t *testing.T, p string) fs.FileInfo {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}

// What it costs when this fails: Tree copies, answers some other error, or leaves a dst where the
// file system cannot clone (ext4, tmpfs) or the two ends are on two file systems, so a caller
// cannot tell "copy instead" from a failure.
func TestTreeRefusesWhereTheFileSystemCannotCloneWithErrNoClone(t *testing.T) {
	t.Parallel()
	type refusal struct {
		why      string
		src, dst string
		errno    error // nil: any of the three ErrNoClone wraps
	}
	var cases []refusal
	if dir := t.TempDir(); onKind(t, dir, unix.EXT4_SUPER_MAGIC, "ext4") {
		src := filepath.Join(dir, "src")
		cases = append(cases, refusal{"on ext4", src, filepath.Join(dir, "dst"), nil})
	}
	if onKind(t, "/dev/shm", unix.TMPFS_MAGIC, "tmpfs") {
		dir, err := os.MkdirTemp("/dev/shm", "clone-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(dir); err != nil {
				t.Error(err)
			}
		})
		cases = append(cases, refusal{"on tmpfs", filepath.Join(dir, "src"), filepath.Join(dir, "dst"), nil})
	}
	if dir := reflinkMount(t); dir != "" {
		cases = append(cases, refusal{"from the reflink mount to another", filepath.Join(dir, "src"), filepath.Join(t.TempDir(), "dst"), unix.EXDEV})
	}
	for _, c := range cases {
		if err := os.Mkdir(c.src, 0o755); err != nil {
			t.Fatal(err)
		}
		makeTree(t, c.src)
		err := clone.Tree(t.Context(), c.src, c.dst)
		if !errors.Is(err, clone.ErrNoClone) || (c.errno != nil && !errors.Is(err, c.errno)) {
			t.Errorf("Tree %s: %v, want ErrNoClone wrapping %v", c.why, err, c.errno)
		}
		if _, err := os.Lstat(c.dst); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Tree %s left dst %s (%v), want none", c.why, c.dst, err)
		}
	}
}

// What it costs when this fails: a tree that holds what has no clone, or what Tree may not read,
// leaves a half-made dst behind, or answers ErrNoClone, which tells the caller to copy what it
// could not read either.
func TestTreeRemovesWhatItMadeWhenAnEntryMidTreeFails(t *testing.T) {
	t.Parallel()
	type failing struct {
		why  string
		dir  string
		make func(src string) error // makes the failing entry, bad, after a, which Tree makes first
		want error                  // nil: a plain error, not ErrNoClone
	}
	cases := []failing{{"a FIFO", t.TempDir(), func(src string) error {
		return unix.Mkfifo(filepath.Join(src, "bad"), 0o600)
	}, nil}}
	if os.Geteuid() == 0 { //nolint:forbidigo // arch.ports.24: go-files is the platform library; root reads a folder or file whatever its mode, so the unreadable cases have nothing to show
		t.Log("root reads what it may not, so the unreadable cases show nothing here")
	} else {
		cases = append(cases, failing{"an unreadable folder", t.TempDir(), func(src string) error {
			return os.Mkdir(filepath.Join(src, "bad"), 0)
		}, fs.ErrPermission})
		if dir := reflinkMount(t); dir != "" {
			cases = append(cases, failing{"an unreadable file", dir, func(src string) error {
				return os.WriteFile(filepath.Join(src, "bad"), []byte("b"), 0)
			}, fs.ErrPermission})
		}
	}
	for _, c := range cases {
		src, dst := filepath.Join(c.dir, "src"), filepath.Join(c.dir, "dst")
		if err := os.MkdirAll(filepath.Join(src, "a"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := c.make(src); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(src, "bad"), 0o700) })
		err := clone.Tree(t.Context(), src, dst)
		switch {
		case err == nil:
			t.Errorf("Tree of a tree with %s: cloned, want refused", c.why)
		case errors.Is(err, clone.ErrNoClone):
			t.Errorf("Tree of a tree with %s: %v, want no ErrNoClone", c.why, err)
		case c.want != nil && !errors.Is(err, c.want):
			t.Errorf("Tree of a tree with %s: %v, want %v", c.why, err, c.want)
		case !strings.Contains(err.Error(), "bad"):
			t.Errorf("Tree of a tree with %s: %v, want the entry named", c.why, err)
		}
		if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Tree of a tree with %s left dst %s (%v), want none", c.why, dst, err)
		}
	}
}
