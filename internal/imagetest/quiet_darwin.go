package imagetest

import (
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests turn Spotlight off their volumes with mdutil; the module has no runner
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: Quiet reads by statfs that a volume is mounted on the folder itself before mdutil runs as root; go-files is the platform library that holds the system calls
)

// Quiet keeps Spotlight and fseventsd off the volume a test has just mounted on mnt, before the
// test's first write to it. A disk the system holds with nothing mounted from it, and no file this
// account has open, is most often held by one of them (go-files daily runs 49181867581 and
// 49419263104, where every way to take an image off failed busy for minutes). At the volume's root
// it writes .metadata_never_index, which Spotlight's mds reads as never index this volume, and
// .fseventsd/no_log, which fseventsd reads as keep no log of it; then it asks mdutil -i off as root
// by sudo -n, which asks for no password: a hosted runner's needs none, and elsewhere it fails and
// changes nothing. mdutil acts on the volume that holds the folder it is given, so it is asked
// only where statfs says a volume is mounted on mnt itself: given a bare folder it would turn
// Spotlight off the boot volume, and where a sudo ticket is still cached it would do so as root
// without asking. Each that fails is logged, not failed: what they keep off is a daemon's, and the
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
	on, err := filepath.EvalSymlinks(mnt)
	var st unix.Statfs_t
	if err == nil {
		err = unix.Statfs(mnt, &st)
	}
	if at := unix.ByteSliceToString(st.Mntonname[:]); err != nil || at != on {
		t.Logf("mdutil -i off is not asked: the volume holding %s is mounted on %q (%v), not on %s itself", mnt, at, err, on)
		return
	}
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/sudo", "-n", "/usr/bin/mdutil", "-i", "off", on).CombinedOutput(); err != nil { //nolint:gosec,forbidigo // cli.process.1: the module has no runner; G204: sudo and mdutil by their full paths, on the test's own volume, which statfs says is mounted there
		t.Logf("mdutil -i off %s, as root by sudo -n: %v: %s", on, err, out)
	}
}
