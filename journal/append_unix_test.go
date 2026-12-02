//go:build unix

package journal

import (
	"bytes"
	"testing"
)

// On Windows a file's mode bits are not its access list: write makes the file there with its
// private list, which write's own tests read back.
//
// What it costs when this fails: a file Append makes for a change is left for others to read.
func TestAppendMakesAMissingFileOwnerOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, c.Append("log", []byte("one\n")))
	must(t, c.Done())
	st, err := f.root.Stat("log")
	must(t, err)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("Append made a file of mode %v, and want 0o600", st.Mode().Perm())
	}
	b, err := f.dir.ReadFile("journal")
	must(t, err)
	if !bytes.HasSuffix(b, []byte(line(t, record{Kind: kindEnd, Run: "r1", Outcome: outcomeDone}))) {
		t.Errorf("the journal does not end done: %q", b)
	}
}
