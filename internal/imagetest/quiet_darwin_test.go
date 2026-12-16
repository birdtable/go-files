package imagetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Quiet given a bare folder, one no volume is mounted on, writes its two files there and asks no
// mdutil: mdutil would act on the volume that holds the folder, the boot volume, as root where
// sudo asks no password, as on a hosted runner. It says why it asked none. No image is attached.
//
// What it costs when this fails: a test whose attach went wrong, or a caller that passes the
// wrong folder, turns Spotlight off the runner's or a developer's boot volume, as root.
func TestQuietOnAFolderNoVolumeIsMountedOnAsksNoMdutil(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	got := &said{TB: t}
	Quiet(got, dir)
	for _, f := range []string{".metadata_never_index", filepath.Join(".fseventsd", "no_log")} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("Quiet left no %s in %s: %v", f, dir, err)
		}
	}
	if len(got.logs) != 1 || !strings.HasPrefix(got.logs[0], "mdutil -i off is not asked: the volume holding "+dir) {
		t.Errorf("Quiet on a bare folder logged %q, and want only that it asked no mdutil, and why", got.logs)
	}
	if len(got.errs) != 0 {
		t.Errorf("Quiet failed the test with %q, and want it to fail nothing", got.errs)
	}
}
