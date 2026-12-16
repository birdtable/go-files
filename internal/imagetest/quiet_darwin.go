package imagetest

import (
	"os"
	"path/filepath"
	"testing"
)

// Quiet keeps Spotlight and fseventsd off the volume a test has just mounted on mnt, before the
// test's first write to it. At the volume's root it writes .metadata_never_index, which Spotlight's
// mds reads as never index this volume, and .fseventsd/no_log, which fseventsd reads as keep no log
// of it. Each that fails is logged, not failed: what they keep off is a daemon's, and the test's
// rule holds without them. A test attaches its image with -nobrowse and -noautoopen, and a volume
// attached -nobrowse is not indexed at all. Quiet asks no mdutil -i off: on every volume of
// go-files' daily run 49693680610, on macos-latest and macos-26-intel, it failed "(-400) unknown
// indexing state", as there is no indexing to turn off, and it was the only command a test ran as
// root that changed anything. What held those disks was storagekitd, which
// diskutil asks, and no cleanup asks diskutil now (Ejects).
func Quiet(t testing.TB, mnt string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(mnt, ".metadata_never_index"), nil, 0o600); err != nil {
		t.Logf("Spotlight is not kept off the volume on %s: %v", mnt, err)
	}
	if err := os.MkdirAll(filepath.Join(mnt, ".fseventsd"), 0o700); err != nil {
		t.Logf("fseventsd is not kept off the volume on %s: %v", mnt, err)
	} else if err := os.WriteFile(filepath.Join(mnt, ".fseventsd", "no_log"), nil, 0o600); err != nil {
		t.Logf("fseventsd is not kept off the volume on %s: %v", mnt, err)
	}
}
