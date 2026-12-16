package treesum

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
)

const mib = 1 << 20

// sized answers TreeSize of the folder dir, as a root, with the cap maxEntries.
func sized(t *testing.T, dir string, maxEntries int) (Usage, error) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	return TreeSize(root, ".", maxEntries)
}

// plantFiles makes each file of files, a slash path in dir, with its folders, holding body.
func plantFiles(t *testing.T, dir string, body []byte, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// What it costs when this fails: a tree of git clones, which share their objects by hard links, is
// measured at many times the space it holds, and a caller prunes what it need not.
func TestAFileWithTwoNamesIsCountedOnceInBytesAndApparent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plantFiles(t, dir, bytes.Repeat([]byte{1}, mib), "a")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(dir, "a"), filepath.Join(dir, "sub", "b")); err != nil {
		t.Fatal(err)
	}
	u, err := sized(t, dir, 10)
	if err != nil || u.Apparent != mib || u.Bytes < mib || u.Bytes >= mib+mib/10 || u.Entries != 3 {
		t.Fatalf("TreeSize of a 1 MiB file with a second name = %+v, %v, and want Apparent 1 MiB, Bytes from 1 to 1.1 MiB, and 3 entries", u, err)
	}
}

// What it costs when this fails: a sparse file, as a VM's disk or a database's, is measured at its
// length, and a tree that holds little on the disk reads as one that fills it.
func TestASparseFileIsCountedByTheSpaceItHolds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "sparse"))
	if err != nil {
		t.Fatal(err)
	}
	sparse(t, f)
	_, werr := f.Write(bytes.Repeat([]byte{1}, 4096))
	if err := errors.Join(werr, f.Truncate(1<<30), f.Close()); err != nil {
		t.Fatal(err)
	}
	u, err := sized(t, dir, 10)
	if err != nil || u.Apparent != 1<<30 || u.Bytes <= 0 || u.Bytes >= mib {
		t.Fatalf("TreeSize of a 1 GiB sparse file with 4 KiB written = %+v, %v, and want Apparent 1 GiB and Bytes above 0 and under 1 MiB", u, err)
	}
}

// What it costs when this fails: a link planted in an agent's tree makes the caller measure, and
// later prune, a folder outside it.
func TestALinkOutOfTheRootIsCountedAsItselfAndNeverFollowed(t *testing.T) {
	t.Parallel()
	dir, out := t.TempDir(), t.TempDir()
	plantFiles(t, out, bytes.Repeat([]byte{1}, mib), "big")
	link := filepath.Join(dir, "out")
	if err := os.Symlink(out, link); err != nil {
		t.Fatal(err)
	}
	look, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	u, err := sized(t, dir, 10)
	if err != nil || u.Entries != 1 || u.Apparent != look.Size() || u.Bytes >= mib {
		t.Fatalf("TreeSize of a link to a folder out of the root = %+v, %v, and want 1 entry, Apparent %d, the link's own, and Bytes under 1 MiB", u, err, look.Size())
	}
}

// What it costs when this fails: a folder swapped for a link mid-walk is walked where the link
// leads, and a tree outside is measured as the agent's.
func TestAFolderSwappedForALinkMidWalkIsRefused(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plantFiles(t, dir, []byte("x"), "d/f", "other/g")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	done := false
	_, _, err = treeSize(root, ".", 10, false, func(step, at string) {
		if step != stepFolder || at != "d" {
			return
		}
		done = true
		d := filepath.Join(dir, "d")
		if err := errors.Join(os.RemoveAll(d), os.Symlink("other", d)); err != nil {
			t.Fatal(err)
		}
	})
	if !done || !errors.Is(err, confine.ErrOutside) {
		t.Fatalf("TreeSize with d swapped for a link to other between its look and its open, reached %t, = %v, and want it refused matching confine.ErrOutside", done, err)
	}
}

// What it costs when this fails: a tree of hundreds of thousands of entries is walked for minutes,
// or its refusal says nothing of what was counted, so a caller cannot say "at least".
func TestATreeOverItsCapIsRefusedWithTheUsageOfTheCap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plantFiles(t, dir, []byte("x"), "a/b/c/1", "a/b/2", "a/3", "4", "5", "6", "7", "8") // 3 folders and 8 files
	u, err := sized(t, dir, 10)
	if !errors.Is(err, ErrTooMany) || u.Entries != 10 {
		t.Errorf("TreeSize of 11 entries with a cap of 10 = %+v, %v, and want 10 entries and an error matching ErrTooMany", u, err)
	}
	if u, err := sized(t, dir, 11); err != nil || u.Entries != 11 || u.Apparent != 8 {
		t.Errorf("TreeSize of 11 entries with a cap of 11 = %+v, %v, and want 11 entries, Apparent 8 and no error", u, err)
	}
	if u, err := sized(t, dir, -1); !errors.Is(err, ErrTooMany) || u != (Usage{}) {
		t.Errorf("TreeSize with a cap of -1 = %+v, %v, and want nothing counted and an error matching ErrTooMany", u, err)
	}
}

// What it costs when this fails: a tree an agent wrote to today reads as untouched, and is pruned.
func TestNewestIsTheLatestModificationTimeDeepInTheTree(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plantFiles(t, dir, []byte("x"), "a/b/c/f", "g")
	later := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(dir, "a", "b", "c", "f"), later, later); err != nil {
		t.Fatal(err)
	}
	if u, err := sized(t, dir, 10); err != nil || !u.Newest.Equal(later) {
		t.Fatalf("TreeSize with a/b/c/f set to %v = %+v, %v, and want Newest %v", later, u, err, later)
	}
}

// What it costs when this fails: a caller that prunes a tree's .git folders walks it twice to find
// them, or is told a .git folder holds what it does not, a nested one counted twice or a shared
// object left out, and prunes by a wrong figure.
func TestTreeSizeGitAnswersEachGitFolderAsTreeSizeOfItInOneWalk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plantFiles(t, dir, bytes.Repeat([]byte{1}, 64<<10), "a/.git/objects/o1")
	plantFiles(t, dir, []byte("ref: refs/heads/main\n"), "f", "a/.git/HEAD", "a/.git/modules/m/.git/HEAD", "a/sub/b/.git/HEAD", "a/sub/b/work")
	plantFiles(t, dir, []byte("gitdir: ../a/.git\n"), "c/.git")
	o1 := filepath.Join(dir, "a", ".git", "objects", "o1")
	for _, p := range []string{"a/sub/b/.git/objects/o1", "c/linked"} {
		p = filepath.Join(dir, filepath.FromSlash(p))
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.Link(o1, p)); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"d", filepath.Join("e", ".git")} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join("..", "a", ".git"), filepath.Join(dir, "d", ".git")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	u, gits, err := TreeSizeGit(root, ".", 100)
	if err != nil {
		t.Fatalf("TreeSizeGit = %v", err)
	}
	// The two walks it stands for: TreeSize of the tree, and of each .git folder a walk that does not
	// look below one finds.
	want, err := TreeSize(root, ".", 100)
	if err != nil || !sameUsage(u, want) {
		t.Fatalf("TreeSizeGit's Usage = %+v, and TreeSize's %+v, %v", u, want, err)
	}
	var paths []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || d.Name() != ".git" {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, filepath.ToSlash(rel))
		return filepath.SkipDir
	})
	if err != nil || !slices.Equal(paths, []string{"a/.git", "a/sub/b/.git", "e/.git"}) {
		t.Fatalf("the second walk found %q, %v, and the tree holds a/.git, a/sub/b/.git and e/.git", paths, err)
	}
	if len(gits) != len(paths) {
		t.Fatalf("TreeSizeGit answered %+v, and want %q", gits, paths)
	}
	for i, p := range paths {
		p = filepath.FromSlash(p) // the system's form, which TreeSize takes and GitFolder gives
		want, err := TreeSize(root, p, 100)
		if err != nil || gits[i].Path != p || !sameUsage(gits[i].Usage, want) {
			t.Errorf("TreeSizeGit's .git folder %d = %+v, and want %s with TreeSize's %+v, %v", i, gits[i], p, want, err)
		}
	}
}

// sameUsage answers whether a and b count the same, their times compared as instants.
func sameUsage(a, b Usage) bool {
	return a.Bytes == b.Bytes && a.Apparent == b.Apparent && a.Entries == b.Entries && a.Newest.Equal(b.Newest)
}
