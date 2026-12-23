//go:build darwin || linux || windows

package trusttest_test

import (
	"os"
	"os/exec"
	"testing"

	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"
)

// What it costs when this fails: a folder let loose to its group or to every account is told as
// one no other can write, or the fix OthersWrite gives, once the caller sets its path, does not
// close it.
func TestOthersWriteAnswersNoneOnceTheFixOfALoosenedFolderIsRun(t *testing.T) {
	t.Parallel()
	for name, who := range map[string]trusttest.Who{"its group": trusttest.GroupWrites, "others": trusttest.OthersWrite} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := t.TempDir()
			if err := os.Chmod(d, 0o700); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(d)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if got, err := trust.OthersWrite(f); err != nil || len(got) != 0 {
				t.Fatalf("a folder of this account's alone: %v, %v, and want none", got, err)
			}
			trusttest.Loosen(t, d, who)
			got, err := trust.OthersWrite(f)
			if err != nil || len(got) != 1 {
				t.Fatalf("the folder loosened: %v, %v, and want one", got, err)
			}
			fix := got[0].Fix
			fix.Path = d
			steps, ok := fix.Commands()
			if !ok {
				t.Fatalf("%+v: no commands", fix)
			}
			for _, s := range steps {
				if out, err := exec.CommandContext(t.Context(), s.Argv[0], s.Argv[1:]...).CombinedOutput(); err != nil { //nolint:gosec // the argv is Commands' own, and running it is the test
					t.Fatalf("%q: %v: %s", s.Argv, err, out)
				}
			}
			if got, err := trust.OthersWrite(f); err != nil || len(got) != 0 {
				t.Errorf("the fix run: %v, %v, and want none", got, err)
			}
		})
	}
}
