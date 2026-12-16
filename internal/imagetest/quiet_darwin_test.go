package imagetest

import (
	"os"
	"path/filepath"
	"testing"
)

// Quiet writes its two files at the root it is given, and logs and fails nothing where both are
// written. No image is attached: a bare folder takes the files as a volume's root does.
//
// What it costs when this fails: Spotlight indexes the test's volume, or fseventsd logs it, and
// either may hold the volume as the test's cleanup takes it off.
func TestQuietWritesItsTwoFilesAndSaysNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	got := &said{TB: t}
	Quiet(got, dir)
	for _, f := range []string{".metadata_never_index", filepath.Join(".fseventsd", "no_log")} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("Quiet left no %s in %s: %v", f, dir, err)
		}
	}
	if len(got.logs) != 0 || len(got.errs) != 0 {
		t.Errorf("Quiet logged %q and failed %q, and want neither", got.logs, got.errs)
	}
}
