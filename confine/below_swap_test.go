package confine_test

import (
	"errors"
	"os"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// Below's every-hop walk, CopyTree's, judges a link's folder by the handle it holds on it, never by
// its name: o/sub, outside src, holding h, a link back to src/real, swapped for a link to src once h
// is read and before h is judged, and put back as the walk goes on, is refused, matching ErrOutside.
//
// What it costs when this fails: an account that holds a folder on a link's way picks, by two
// renames, the name in src that CopyTree makes the link of the copy to.
func TestBelowEveryHopJudgesALinksFolderByItsHandleNotByItsName(t *testing.T) {
	t.Parallel()
	base := resolvedTemp(t)
	src, sub := at(base, "src"), at(base, "o", "sub")
	for _, d := range []string{at(src, "real"), sub} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plantLink(t, at(src, "real"), at(sub, "h"))
	plantLink(t, at(sub, "h"), at(src, "l"))
	s := &folderSwap{t: t, x: sub, held: at(base, "o", "sub.held"), decoy: src}
	got, err := confine.BelowEveryHopSwapped(src, at(src, "l"), func(step, name string) {
		switch {
		case step == "read" && name == at(sub, "h"):
			s.swap()
		case step == "look" && s.swapped:
			s.back()
		}
	})
	if !s.swapped {
		t.Fatalf("the walk of %s never read the link %s, so the swap never ran", at(src, "l"), at(sub, "h"))
	}
	if !errors.Is(err, confine.ErrOutside) {
		t.Errorf("Below's every-hop walk of %s, with o/sub swapped for a link to src once h in it was read, = %q, %v, and want ErrOutside", at(src, "l"), got, err)
	}
}
