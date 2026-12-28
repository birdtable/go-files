package trust

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/internal/fusetest"
)

// liveFUSERan is what the live test logs, in its run as root alone, once its rows have run.
const liveFUSERan = "the live FUSE rows ran"

// What it costs when this fails: the kernel writes allow_other and default_permissions elsewhere than
// where trust reads them, and a key, program or folder on a real FUSE mount open to every account
// passes on a mode the kernel never checks, or one whose modes it does check is refused; or a mount of
// root's that the caller names in Who.Mounts is refused all the same. Every other row of the rule rests
// on mountinfo lines the tests wrote.
//
// It wants root, which CI's Linux account has by sudo -n: fusetest.Run, which trusttest.FUSERun is too,
// runs this test again as root in a mount namespace of its own, which ends with it and its mounts.
func TestOnLinuxARealFUSEMountOpenToOthersIsRefusedUntilTheKernelChecksItsModes(t *testing.T) {
	t.Parallel()
	if !fusetest.Able() {
		// A skip fails the run (tests.admission.5), so the rows log and show nothing here.
		t.Log("a FUSE mount wants root, which CI's Linux account alone is sure to have by sudo -n, so the rows show nothing")
		return
	}
	fusetest.Run(t, "allow_other", func(dir string) {
		liveFUSE(t, "allow_other", dir, Who{}, refusal{want: ErrMount, says: openServer})
	})
	fusetest.Run(t, "allow_other", func(dir string) {
		liveFUSE(t, "allow_other, named in Who.Mounts", dir, Who{Mounts: []string{dir}}, refusal{})
	})
	fusetest.Run(t, "allow_other,default_permissions", func(dir string) {
		liveFUSE(t, "allow_other,default_permissions", dir, Who{}, refusal{})
		t.Log(liveFUSERan)
	})
}

// liveFUSE wants the mount on d to read as FUSE's, root's, with neither nosuid nor noexec, and each
// call, given who, to answer want for the file f there.
func liveFUSE(t *testing.T, row, d string, who Who, want refusal) {
	t.Helper()
	f := filepath.Join(d, "f")
	n, err := look(f)
	if err != nil || n.fsType != fuseMagic || n.kind != "fuse.trust" || n.mounter != "uid:0" || n.mountedOn != d || n.nosuid || n.noexec {
		t.Errorf("%s: %s read as of type %#x, %q, mounted by %q on %q, nosuid %v, noexec %v, %v; want FUSE's, mounted by uid:0 on %s with neither flag",
			row, f, n.fsType, n.kind, n.mounter, n.mountedOn, n.nosuid, n.noexec, err, d)
	}
	_, err = Path(f, File, who)
	wantRefused(t, row+": Path", err, want)
	file, err := os.Open(f)
	if err != nil {
		t.Errorf("%s: open: %v", row, err)
		return
	}
	defer file.Close()
	wantRefused(t, row+": Held", Held(file, File, who), want)
	_, err = ReadOwned(f, "uid:0", false, 10, who)
	wantRefused(t, row+": ReadOwned", err, want)
}
