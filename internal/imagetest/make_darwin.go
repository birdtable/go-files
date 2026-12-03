package imagetest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests make their disk images with hdiutil; the module has no runner
	"strings"
	"testing"
)

// MakeTries is how many times MadeAgain makes an image whose make fails busy.
const MakeTries = 3

// ErrMakeBusy is a make that failed "Resource busy", as hdiutil create does now and then on a busy
// Mac, and not on the next try.
var ErrMakeBusy = errors.New("the make was busy")

// Make makes the disk image img of the file system kind, hdiutil's -fs, size big, with the volume
// name volname, by hdiutil create. A make that fails "Resource busy" matches ErrMakeBusy.
func Make(ctx context.Context, kind, size, volname, img string) error {
	if out, err := exec.CommandContext(ctx, "/usr/bin/hdiutil", "create", "-fs", kind, "-size", size, "-volname", volname, img).CombinedOutput(); err != nil { //nolint:gosec // G204: hdiutil by its full path, on the test's own folder
		if strings.Contains(string(out), "Resource busy") {
			return fmt.Errorf("hdiutil create -fs %s: %w: %s: %w", kind, err, strings.TrimSpace(string(out)), ErrMakeBusy)
		}
		return fmt.Errorf("hdiutil create -fs %s: %w: %s", kind, err, out)
	}
	return nil
}

// MadeAgain makes img by makeImg, and makes it again while the make fails busy, MakeTries times in
// all: each busy make is logged, the image it may have left attached is taken off by its path on
// mnt, as a cleanup takes it off, and its file is removed before the next. It answers the last
// make's error, or the remove's, and calls no Fatal, so a test may make an image on a goroutine of
// its own; a detach that fails is t's Errorf. Its caller registers the image's detach first.
func MadeAgain(t testing.TB, makeImg func(ctx context.Context, kind, img string) error, kind, img, mnt string) error {
	t.Helper()
	err := makeImg(t.Context(), kind, img)
	for try := 1; try < MakeTries && errors.Is(err, ErrMakeBusy); try++ {
		t.Logf("the image's make, not the rule: try %d of %d failed, and it is made again: %v", try, MakeTries, err)
		Detach(t, img, mnt, Ejects())
		if rerr := os.Remove(img); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			return rerr
		}
		err = makeImg(t.Context(), kind, img)
	}
	return err
}
