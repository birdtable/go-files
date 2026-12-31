package imagetest

import (
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestHuntControl is the hunt's control, run last, as it runs diskutil: on an image nothing fails to
// take off, does hdiutil info name every disk of the image, and does storagekitd open the disk once
// diskutil list has run, and not before?
func TestHuntControl(t *testing.T) {
	if huntPath() == "" {
		t.Skip("the hunt's own, on its runner alone")
	}
	Turn(t)
	for _, kind := range []string{"JHFS+", "APFS"} {
		d := t.TempDir()
		img, mnt := filepath.Join(d, "control.dmg"), filepath.Join(d, "control")
		what := "CONTROL " + kind
		func() {
			defer Detach(t, img, mnt, Ejects())
			if err := Make(t.Context(), kind, "20m", "control", img); err != nil {
				t.Errorf("%s: %v", what, err)
				return
			}
			from := time.Now()
			if out, err := exec.Command("/usr/bin/hdiutil", "attach", "-nobrowse", "-noautoopen", "-mountpoint", mnt, img).CombinedOutput(); err != nil {
				t.Errorf("%s: hdiutil attach: %v: %s", what, err, out)
				return
			}
			if _, err := Disk(img); err != nil {
				t.Errorf("%s: %v", what, err)
				return
			}
			disks, entries := listedDisks(img)
			huntf("%s: hdiutil info names the whole disks %q, of %q", what, disks, entries)
			if len(disks) == 0 {
				t.Errorf("%s: hdiutil info names no disk of the image, attached", what)
				return
			}
			whole := huntRegistry(what, disks)
			for _, w := range whole {
				if !slices.Contains(disks, w) {
					huntf("%s: hdiutil info DOES NOT NAME %s, which the registry has", what, w)
				}
			}
			for _, d := range disks {
				if !slices.Contains(whole, d) {
					whole = append(whole, d)
				}
			}
			huntDaemons(what + " before diskutil")
			for range 3 {
				huntLsof(what+" before diskutil", whole)
			}
			ended := make(chan time.Time, 1)
			go func() {
				named, _, err := disksOf(disks[0])
				huntf("%s: diskutil list names %q, %v", what, named, err)
				ended <- time.Now()
			}()
			var until time.Time
			for until.IsZero() || time.Now().Before(until) {
				select {
				case at := <-ended:
					until = at.Add(3 * time.Second)
				default:
				}
				huntLsof(what+" during and after diskutil", whole)
			}
			huntDaemons(what + " after diskutil")
			huntf("WINDOW %s %s", from.UTC().Format(huntStamp), time.Now().UTC().Format(huntStamp))
		}()
	}
}
