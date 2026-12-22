package imagetest

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// A make that fails busy is made again only once the listing names its half-made image no more,
// waited for within Ejects' deadline. A first listing that misses the image, attached with nothing
// mounted as hdiutil create's own attach leaves it, or a look after a way that answers it off while
// the disk is still named, does not let the next make run over it: the image is taken off before
// that make, or, still named at the deadline, is the error, and no make is tried over it. So is one
// the listing never names while its volume is mounted.
//
// What it costs when this fails: the next make runs while the half-made image is still attached,
// and a confine test fails for its image's make, not for the rule (go-files run 47579315121,
// macos-latest: "make 2: the half-made image is still attached as \"/dev/disk7\"").
func TestTheNextMakeWaitsUntilTheListingNamesTheHalfMadeImageNoMore(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		blind   []int
		mounted bool // its volume is, and no look names it
		freeAt  time.Duration
		tries   []time.Duration
		makes   int
		red     []string
	}{
		{"listed, it comes off", nil, false, 0, seconds(0), 2, nil},
		{"the first listing misses it", []int{1}, false, 0, seconds(3), 2, nil},
		{"answered off after a busy try, still named", []int{2}, false, 5 * time.Second, seconds(0, 3, 6), 2, nil},
		{"the first listing misses it, and it never comes off", []int{1}, false, time.Hour, nil, 1, []string{
			"try 1 of 3 failed busy, and its half-made image is not off, so it is not made again over it",
			img + " is still attached as " + disk,
		}},
		{"no listing names it, its volume mounted", nil, true, time.Hour, nil, 1, []string{
			"try 1 of 3 failed busy, and its half-made image is not off, so it is not made again over it",
			"the listing names no image from it, and ",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := newBusy(t, c.freeAt)
			b.gone, b.blind = !c.mounted, c.blind
			if c.mounted {
				b.blindFrom = 1
			}
			got := &said{TB: t}
			makes := 0
			var stillOn []bool
			makeImg := func(_ context.Context, kind, _ string) error {
				if makes++; makes == 1 {
					return fmt.Errorf("hdiutil create -fs %s: exit status 1: hdiutil: create failed - Resource busy: %w", kind, ErrMakeBusy)
				}
				stillOn = append(stillOn, !b.off)
				return nil
			}
			// The file madeAgain removes between two makes is the test's own; the fake lists img.
			err := madeAgain(got, makeImg, "APFS", filepath.Join(t.TempDir(), "again.dmg"), func() error { return cleared(got, b.host(), img, mnt, Ejects()) })
			if makes != c.makes || slices.Contains(stillOn, true) {
				t.Errorf("%d makes, the image attached at each after the first: %v; and want %d makes, the image off at each after the first", makes, stillOn, c.makes)
			}
			if c.tries != nil && !slices.Equal(b.tries, c.tries) {
				t.Errorf("tried at %v, and want %v", b.tries, c.tries)
			}
			if c.red == nil {
				if err != nil || len(got.errs) != 0 {
					t.Errorf("madeAgain answered %v, and the test failed with %q, and want no error", err, got.errs)
				}
				return
			}
			if err == nil || errors.Is(err, ErrHeld) || len(got.errs) != 1 {
				t.Fatalf("madeAgain answered %v, and the test failed with %q, and want an error, not ErrHeld, and the detach's one failure", err, got.errs)
			}
			for _, part := range c.red {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("madeAgain answered %q, and want it to say %q", err, part)
				}
			}
		})
	}
}

// A half-made image storagekitd alone holds past the deadline, on a hosted runner, is an error that
// matches ErrHeld and no failure of its cleanup's, and no make is tried over it; one held so on a
// developer's Mac, or by another process, is an error that does not match, and the cleanup's red.
//
// What it costs when this fails: confine's test of a make that fails busy cannot tell the hold its
// cleanup excused from an image any other process keeps attached, so it is red on the one, or passes
// on the other; or the next make runs over the held image.
func TestAHalfMadeImageStorageKitdAloneHoldsIsErrHeldAndIsNotMadeOver(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		hosted  bool
		holding []Holder
		held    bool
	}{
		{"storagekitd alone, hosted", true, []Holder{storagekitd()}, true},
		{"storagekitd alone, a developer's Mac", false, []Holder{storagekitd()}, false},
		{"another process, hosted", true, []Holder{{Command: "mds", PID: 99}}, false},
		{"no process seen, hosted", true, nil, false},
	} {
		b := newBusy(t, time.Hour)
		b.gone, b.hosted, b.holding = true, c.hosted, c.holding
		image, got, makes := ownImage(t), &said{TB: t}, 0
		err := madeAgain(got, func(context.Context, string, string) error { makes++; return ErrMakeBusy }, "APFS", image,
			func() error { return cleared(got, b.host(), image, mnt, Ejects()) })
		if err == nil || errors.Is(err, ErrHeld) != c.held || (len(got.errs) == 0) != c.held || makes != 1 {
			t.Errorf("%s: madeAgain answered %v after %d makes, and the test failed with %q; and want one make, and ErrHeld with no failure: %t", c.name, err, makes, got.errs, c.held)
		}
	}
}
