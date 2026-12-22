package imagetest

import (
	"context"
	"fmt"
	"os/exec" //nolint:depguard // cli.process.1: the tests make their disk images with hdiutil; the module has no runner
	"strings"
	"testing"
)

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
// mnt, as a cleanup takes it off, the next make waiting until hdiutil's listing names it no more,
// within Ejects' deadline (cleared), and its file is removed before the next. An image still
// listed at that deadline is the error it answers, and no make is tried over it, a hold the cleanup
// excused among them, whose error matches ErrHeld: there is no image to go on with. Otherwise it
// answers the last make's error, or the remove's. It calls no Fatal, so a test may make an image
// on a goroutine of its own; a detach that fails is t's Errorf. Its caller registers the image's
// detach first.
func MadeAgain(t testing.TB, makeImg func(ctx context.Context, kind, img string) error, kind, img, mnt string) error {
	t.Helper()
	return madeAgain(t, makeImg, kind, img, func() error { return off(t, img, mnt, Ejects()) })
}
