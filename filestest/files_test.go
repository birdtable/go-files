package filestest_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"
)

// plant writes each file at its slash path below dir, holding its text, with the folders above it.
func plant(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, path, []byte(text))
	}
}

// Files answers each file by its slash path from the folder, an empty one too, enters no folder
// skip names at any depth, and reads a file of such a name and a folder handed to it by that name.
//
// What it costs when this fails: a test that compares a folder before and after misses a file that
// changed, or reads git's own files as the program's.
func TestFilesIsEveryFileByItsSlashPathButInTheFoldersSkipped(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plant(t, dir, map[string]string{
		"top": "1", "a/b/deep": "2\r\n", "a/empty": "", "file/.git": "gitdir: elsewhere",
		".git/HEAD": "ref", ".git/refs/main": "0", "a/.git/HEAD": "nested", "a/out/x": "3",
	})
	for _, row := range []struct {
		dir  string
		skip []string
		want map[string]string
	}{
		{dir, []string{".git", "out"}, map[string]string{"top": "1", "a/b/deep": "2\r\n", "a/empty": "", "file/.git": "gitdir: elsewhere"}},
		{filepath.Join(dir, "a"), nil, map[string]string{"b/deep": "2\r\n", "empty": "", ".git/HEAD": "nested", "out/x": "3"}},
		{filepath.Join(dir, ".git"), []string{".git"}, map[string]string{"HEAD": "ref", "refs/main": "0"}},
	} {
		if got := filestest.Files(t, row.dir, row.skip...); !maps.Equal(got, row.want) {
			t.Errorf("Files(%s, %q) = %q, and want %q", row.dir, row.skip, got, row.want)
		}
	}
}

// notOpened is what Files says of a name it does not open.
const notOpened = "and is not opened"

// Files fails the test, saying the folder and the name, on a folder with no file, one whose files
// are all in skipped folders, a link to a file, to a folder and to nothing, a junction on Windows,
// a file and a folder this account cannot read, and a folder that is missing.
//
// What it costs when this fails: a compare of two empty maps passes on nothing, or a test reads a
// file outside its folder, or is told a file is unchanged that was never read.
func TestFilesFailsTheTestSayingWhatItCannotAnswer(t *testing.T) {
	t.Parallel()
	link := func(target string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			t.Helper()
			plant(t, dir, map[string]string{"sub/file": "x"})
			if err := os.Symlink(target, filepath.Join(dir, "sub", "planted")); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, row := range []struct {
		what  string
		plant func(t *testing.T, dir string)
		says  []string
	}{
		{"a folder with no file", func(t *testing.T, dir string) {
			t.Helper()
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
		}, []string{"no file below it"}},
		{"files in skipped folders alone", func(t *testing.T, dir string) {
			t.Helper()
			plant(t, dir, map[string]string{"skipped/file": "x", "sub/skipped/file": "x"})
		}, []string{"no file below it", `"skipped"`}},
		{"a link to a file", link("file"), []string{"sub/planted", notOpened}},
		{"a link to a folder", link(filepath.Join("..", "sub")), []string{"sub/planted", notOpened}},
		{"a link to nothing", link("missing"), []string{"sub/planted", notOpened}},
		{"a link to a folder as CopyTree makes it, a junction on Windows", func(t *testing.T, dir string) {
			t.Helper()
			src := t.TempDir()
			plant(t, src, map[string]string{"folder/file": "x"})
			if err := os.Symlink("folder", filepath.Join(src, "planted")); err != nil {
				t.Fatal(err)
			}
			filestest.CopyTree(t, dir, src)
		}, []string{"planted", notOpened}},
		{"a file that cannot be read", func(t *testing.T, dir string) {
			t.Helper()
			plant(t, dir, map[string]string{"sub/planted": "x", "a": "x"})
			trusttest.Deny(t, filepath.Join(dir, "sub", "planted"))
		}, []string{"sub/planted"}},
		{"a folder that cannot be read", func(t *testing.T, dir string) {
			t.Helper()
			plant(t, dir, map[string]string{"sub/planted/file": "x", "a": "x"})
			trusttest.Deny(t, filepath.Join(dir, "sub", "planted"))
		}, []string{"sub/planted"}},
		{"a folder that is missing", func(t *testing.T, dir string) {
			t.Helper()
			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
		}, nil},
	} {
		t.Run(row.what, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), "dir")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			row.plant(t, dir)
			r := (&recorder{TB: t}).run(func(r *recorder) { filestest.Files(r, dir, "skipped") })
			if !r.failed || !r.says(dir) {
				t.Errorf("Files: failed %v, said %q, and want a failure saying %s", r.failed, r.said, dir)
			}
			for _, s := range row.says {
				if !r.says(s) {
					t.Errorf("Files said %q, and want it to say %q", r.said, s)
				}
			}
		})
	}
}
