package imagetest

import (
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests turn Spotlight off their volumes with mdutil; the module has no runner
	"path/filepath"
	"testing"
)

// Quiet keeps Spotlight and fseventsd off the volume a test has just mounted on mnt, before the
// test's first write to it. A disk the system holds with nothing mounted from it, and no file this
// account has open, is most often held by one of them (go-files daily runs 49181867581 and
// 49419263104, where every way to take an image off failed busy for minutes). At the volume's root
// it writes .metadata_never_index, which Spotlight's mds reads as never index this volume, and
// .fseventsd/no_log, which fseventsd reads as keep no log of it; then it asks mdutil -i off as root
// by sudo -n, which asks for no password: a hosted runner's needs none, and elsewhere it fails and
// changes nothing. Each that fails is logged, not failed: what they keep off is a daemon's, and the
// test's rule holds without them. A test attaches its image with -nobrowse and -noautoopen.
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
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/sudo", "-n", "/usr/bin/mdutil", "-i", "off", mnt).CombinedOutput(); err != nil { //nolint:gosec // G204: sudo and mdutil by their full paths, on the test's own volume
		t.Logf("mdutil -i off %s, as root by sudo -n: %v: %s", mnt, err, out)
	}
}
