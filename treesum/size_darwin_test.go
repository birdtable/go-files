package treesum

import (
	"bytes"
	"context"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test runs hdiutil to mount the volume it measures; the module has no runner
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
	make20m := func(ctx context.Context, kind, path string) error {
		return imagetest.Make(ctx, kind, "20m", "mounted", path)
	}
	if err := imagetest.MadeAgain(t, make20m, "APFS", img, mnt); err != nil {
		t.Fatal(err)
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
