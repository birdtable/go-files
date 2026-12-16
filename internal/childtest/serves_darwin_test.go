package childtest

import (
	"slices"
	"testing"
)

// serves reads hdiutil info -plist's text: each device node of each image whose hdid-pid is the
// pid asked, none for a pid that serves no image, and an hdid-pid that is no number is an error.
//
// What it costs when this fails: the spare reads the listing wrong, and spares a pid that serves
// another disk, or no excused helper at all, so the run is red on the hold the 14:10Z ruling excused.
func TestServesReadsTheDisksEachHelperServesFromTheListing(t *testing.T) {
	t.Parallel()
	image := func(pid, dev string) string {
		return `<dict><key>hdid-pid</key><integer>` + pid + `</integer><key>image-path</key><string>/tmp/x.dmg</string>` +
			`<key>system-entities</key><array><dict><key>dev-entry</key><string>` + dev + `</string></dict>` +
			`<dict><key>dev-entry</key><string>` + dev + `s1</string></dict></array></dict>`
	}
	doc := func(images ...string) []byte {
		out := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>framework</key><string>1</string><key>images</key><array>`
		for _, i := range images {
			out += i
		}
		return []byte(out + `</array></dict></plist>`)
	}
	listing := doc(image("4182", "/dev/disk9"), image("4999", "/dev/disk12"), image("4182", "/dev/disk14"))
	for _, c := range []struct {
		pid  int
		want []string
	}{
		{4182, []string{"/dev/disk9", "/dev/disk9s1", "/dev/disk14", "/dev/disk14s1"}},
		{4999, []string{"/dev/disk12", "/dev/disk12s1"}},
		{4183, nil},
	} {
		if got, err := servesIn(listing, c.pid); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("pid %d serves %q (%v); want %q", c.pid, got, err, c.want)
		}
	}
	if got, err := servesIn(doc(image("41x2", "/dev/disk9")), 4182); err == nil {
		t.Errorf("an hdid-pid that is no number: serves %q, and want an error", got)
	}
	if got, err := servesIn([]byte("hdiutil: info failed"), 4182); err == nil {
		t.Errorf("a listing that is no plist: serves %q, and want an error", got)
	}
}
