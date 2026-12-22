package confine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/internal/imagetest"
)

// CopyTree from the temp folder's APFS, which ignores case, onto a case-sensitive APFS volume
// makes a link spelt SUB/f.txt to sub/f.txt, and one spelt SUB to sub, again by the names on disk,
// so the copy reads its own file through each.
//
// What it costs when this fails: a copy of a valid tree onto a case-sensitive volume holds links
// that lead to nothing, so a build or a checkout made from the copy fails where the source did not.
func TestOnMacOSCopyTreeOntoACaseSensitiveVolumeMakesALinkByTheNameOnDisk(t *testing.T) {
	t.Parallel()
	imagetest.Turn(t)
	dir := t.TempDir()
	mnt := filepath.Join(dir, "cs")
	volume(t, "Case-sensitive APFS", "apfs", filepath.Join(dir, "cs.dmg"), mnt)
	from := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(from, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, "sub", "f.txt"), []byte("f"), 0o600); err != nil {
		t.Fatal(err)
	}
	plantLink(t, filepath.Join("SUB", "f.txt"), filepath.Join(from, "file"))
	plantLink(t, "SUB", filepath.Join(from, "folder"))
	if _, err := os.Lstat(filepath.Join(from, "SUB")); err != nil {
		t.Fatalf("the temp folder's volume does not find sub as SUB, and the test wants one that ignores case: %v", err)
	}
	to := filepath.Join(mnt, "copy")
	if err := os.Mkdir(to, 0o700); err != nil {
		t.Fatal(err)
	}
	src, err := os.OpenRoot(from)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	dst, err := os.OpenRoot(to)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dst.Close() })
	if err := CopyTree(dst, src); err != nil {
		t.Fatalf("CopyTree onto the case-sensitive volume: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(to, "SUB")); err == nil {
		t.Fatal("the image's volume finds sub as SUB, and the test wants one that does not ignore case")
	}
	for _, through := range []string{"file", filepath.Join("folder", "f.txt")} {
		if got, err := os.ReadFile(filepath.Join(to, through)); err != nil || string(got) != "f" {
			t.Errorf("%s in the copy reads %q, %v, and want the copy's file", through, got, err)
		}
	}
}
