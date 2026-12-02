package confine_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// TestResolveViaClosesEveryHandleItHeldOnceItReturns walks p/a/../b, where the walk lets go of a at
// the .., as far as it goes: to the answer, and to a folder the caller refuses. Each folder handed
// out keeps its handle open until the walk ends, and once ResolveVia returns none of its handles is
// open. On Windows the path is taken clean, p/b, and the walk ends the same way.
func TestResolveViaClosesEveryHandleItHeldOnceItReturns(t *testing.T) {
	t.Parallel()
	errRefused := errors.New("refused here")
	for name, c := range map[string]struct {
		refuse string // the folder, below base, the caller refuses
		want   error
	}{
		"to the answer":            {},
		"to a folder it refuses":   {refuse: "p", want: errRefused},
		"to the answer it refuses": {refuse: filepath.Join("p", "b"), want: errRefused},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := resolvedTemp(t)
			for _, d := range []string{at(base, "p", "a"), at(base, "p", "b")} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			sep := string(filepath.Separator)
			path := at(base, "p", "a") + sep + ".." + sep + "b"
			got, handed, open, err := confine.ResolveViaLeftOpen(path, func(name string, _ fs.FileInfo) error {
				if c.refuse != "" && name == at(base, c.refuse) {
					return errRefused
				}
				return nil
			})
			switch {
			case c.want == nil && (err != nil || got != at(base, "p", "b")):
				t.Errorf("ResolveVia of %s = %q, %v, want %s", path, got, err, at(base, "p", "b"))
			case c.want != nil && !errors.Is(err, c.want):
				t.Errorf("ResolveVia of %s = %q, %v, want the caller's refusal", path, got, err)
			}
			if handed < 3 || open != 0 {
				t.Errorf("ResolveVia of %s handed out %d folders and left %d handles open, want at least 3 (the top, base's folders, p) and none", path, handed, open)
			}
		})
	}
}
