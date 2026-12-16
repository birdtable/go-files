package treesum

import (
	"bytes"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test runs hdiutil to make and mount the volume it measures; the module has no runner
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/internal/imagetest"
)

// What it costs when this fails: a volume mounted in an agent's tree, a disk image or a share, is
// measured as the agent's, and its folders are pruned with the tree.
func TestOnMacOSAVolumeMountedInTheTreeIsCountedByItsNameAlone(t *testing.T) {
	t.Parallel()
	dir, tree := t.TempDir(), t.TempDir()
	img, mnt := filepath.Join(dir, "mounted.dmg"), filepath.Join(tree, "mnt")
	t.Cleanup(func() { imagetest.Detach(t, img, mnt, imagetest.Ejects()) })
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/hdiutil", "create", "-fs", "APFS", "-size", "20m", "-volname", "mounted", img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		t.Fatalf("hdiutil create: %v: %s", err, out)
	}
	if err := os.Mkdir(mnt, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "/usr/bin/hdiutil", "attach", "-nobrowse", "-noautoopen", "-mountpoint", mnt, img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		t.Fatalf("hdiutil attach: %v: %s", err, out)
	}
	imagetest.Quiet(t, mnt)
	plantFiles(t, mnt, bytes.Repeat([]byte{1}, mib), "big")
	if u, err := sized(t, tree, 100); err != nil || u.Entries != 1 || u.Apparent >= mib {
		t.Fatalf("TreeSize of a tree holding a volume mounted on mnt, with 1 MiB in it, = %+v, %v, and want the one entry mnt and nothing below it", u, err)
	}
}
