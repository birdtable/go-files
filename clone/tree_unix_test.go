//go:build darwin || linux

package clone_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// keptMode is the part of a mode a clone may keep: permission bits, setuid, setgid and sticky.
const keptMode = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// at is the modification and access time every entry of a made tree is given, in Unix seconds:
// 2021-03-04 05:06:07 UTC.
const at = 1614834367

// made answers the mode makeTree gives each of its entries that has one of its own.
func made() map[string]fs.FileMode {
	return map[string]fs.FileMode{
		"big.bin":       0o644,
		"setuid":        0o750 | fs.ModeSetuid,
		"setgid":        0o750 | fs.ModeSetgid,
		"sub":           fs.ModeDir | 0o750 | fs.ModeSetgid | fs.ModeSticky,
		"sub/inner.txt": 0o600,
	}
}

// makeTree makes, in the folder root, a tree of each kind of entry Tree clones: a file of 64 KiB
// and more, a setuid file, a setgid file, a setgid and sticky folder with a file in it, a symlink
// into the tree and one out of it. Each entry is in the account's own group, so the system keeps a
// setgid bit on it, and its times are at, a symlink's aside.
func makeTree(t *testing.T, root string) {
	t.Helper()
	big := bytes.Repeat([]byte("0123456789abcdef"), 8192) // 128 KiB
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"big.bin": big, "setuid": []byte("u"), "setgid": []byte("g"), "sub/inner.txt": []byte("inner")} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("big.bin", filepath.Join(root, "in")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(root, "out")); err != nil {
		t.Fatal(err)
	}
	for name, mode := range made() {
		p := filepath.Join(root, name)
		if err := os.Chown(p, -1, os.Getgid()); err != nil { //nolint:forbidigo // arch.ports.24: go-files is the platform library; the test puts each entry in the account's own group, so the system keeps a setgid bit set on it
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"big.bin", "setuid", "setgid", "sub/inner.txt", "sub", "."} {
		if err := os.Chtimes(filepath.Join(root, name), time.Unix(at, 0), time.Unix(at, 0)); err != nil {
			t.Fatal(err)
		}
	}
}

// heldModes fails t unless each entry of the tree makeTree made in root has the mode made gives
// it, so a clone test that reads a setuid, setgid or sticky bit off the clone reads one src had.
func heldModes(t *testing.T, root string) {
	t.Helper()
	for name, mode := range made() {
		fi, err := os.Lstat(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode() & (keptMode | fs.ModeDir); got != mode {
			t.Fatalf("src's %s has the mode %v, want %v: the system did not keep what makeTree set", name, got, mode)
		}
	}
}

// sameTree fails t where dst is not src's clone as both systems make one: each entry's kind, its
// permission and sticky bits, its setuid and setgid bits off, a file's bytes and times, a
// folder's times the clone's own, and a symlink's target.
func sameTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		want, err := os.Lstat(p)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		got, err := os.Lstat(filepath.Join(dst, rel))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		if got.Mode().Type() != want.Mode().Type() {
			t.Errorf("%s is a %v, want a %v", rel, got.Mode().Type(), want.Mode().Type())
			return nil
		}
		switch {
		case want.Mode()&fs.ModeSymlink != 0:
			wt, _ := os.Readlink(p)
			gt, err := os.Readlink(filepath.Join(dst, rel))
			if err != nil || gt != wt {
				t.Errorf("%s points at %q (%v), want %q", rel, gt, err, wt)
			}
			return nil
		case want.Mode().IsRegular():
			wb, _ := os.ReadFile(p)
			gb, err := os.ReadFile(filepath.Join(dst, rel))
			if err != nil || !bytes.Equal(gb, wb) {
				t.Errorf("%s holds %d bytes not src's %d (%v)", rel, len(gb), len(wb), err)
			}
		}
		wantMode := want.Mode() & keptMode
		wantMode &^= fs.ModeSetuid | fs.ModeSetgid
		if got.Mode()&keptMode != wantMode {
			t.Errorf("%s's mode is %v, want %v", rel, got.Mode()&keptMode, wantMode)
		}
		switch {
		case want.IsDir() && got.ModTime().Equal(want.ModTime()):
			t.Errorf("folder %s was modified at %v, src's time, want the clone's own", rel, got.ModTime())
		case !want.IsDir() && !got.ModTime().Equal(want.ModTime()):
			t.Errorf("%s was modified at %v, want %v", rel, got.ModTime(), want.ModTime())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
