package imagetest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"
)

// MakeTries is how many times MadeAgain makes an image whose make fails busy.
const MakeTries = 3

// ErrMakeBusy is a make that failed "Resource busy", as hdiutil create does now and then on a busy
// Mac, and not on the next try.
var ErrMakeBusy = errors.New("the make was busy")

// madeAgain is MadeAgain, its half-made image taken off by off: it makes img by makeImg, and makes
// it again while the make fails busy, MakeTries times in all. Each busy make is logged, off takes
// off the image it may have left attached and answers once it is off, and the image's file is
// removed before the next make. An image off cannot take off is the error it answers, and no make
// is tried over it; otherwise it answers the last make's error, or the remove's.
func madeAgain(t testing.TB, makeImg func(ctx context.Context, kind, img string) error, kind, img string, off func() error) error {
	t.Helper()
	err := makeImg(t.Context(), kind, img)
	for try := 1; try < MakeTries && errors.Is(err, ErrMakeBusy); try++ {
		t.Logf("the image's make, not the rule: try %d of %d failed, and it is made again: %v", try, MakeTries, err)
		if oerr := off(); oerr != nil {
			return fmt.Errorf("the image's make, not the rule: try %d of %d failed busy, and its half-made image is not off, so it is not made again over it: %w", try, MakeTries, oerr)
		}
		if rerr := os.Remove(img); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			return rerr
		}
		err = makeImg(t.Context(), kind, img)
	}
	return err
}
