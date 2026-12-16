package clone

import (
	"os"
	"path/filepath"
	"testing"
)

// What it costs when this fails: after a clonefile that failed, Tree removes by name whatever is at
// dst, and an account that may write dst's parent renames a folder of the caller's there for Tree to
// delete as the caller.
func TestTreeLeavesAFolderPutAtDstAfterAFailedClonefile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src, parent := filepath.Join(dir, "src"), filepath.Join(dir, "parent")
	dst := filepath.Join(parent, "dst")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A parent this account may not write makes clonefile fail with EACCES.
	if err := os.Mkdir(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })
	keep := filepath.Join(dst, "keep")
	put := func() {
		if err := os.Chmod(parent, 0o700); err != nil {
			t.Error(err)
		}
		if err := os.Mkdir(dst, 0o700); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(keep, []byte("keep"), 0o600); err != nil {
			t.Error(err)
		}
	}
	if err := treeReached(t.Context(), src, dst, put); err == nil {
		t.Fatal("Tree into a parent it may not write cloned, want clonefile refused")
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "keep" {
		t.Errorf("the folder put at dst holds %q (%v), want keep left as it was", b, err)
	}
}
