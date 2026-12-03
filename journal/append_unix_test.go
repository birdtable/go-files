//go:build unix

package journal

import (
	"bytes"
	"errors"
	"os/signal"
	"syscall"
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

// The child appends past its own file-size limit (appendPastLimit). Where the kernel writes up to
// the limit and then refuses the rest, as Linux does, the file holds its old bytes and part of
// the new when Append's write fails.
//
// What it costs when this fails: an Append whose write a full disk, a quota or a size limit cut
// short leaves the file holding bytes the run never wrote, so RollBack and every Recover after it
// refuse the run with ErrChanged, and Begin refuses until someone puts the copy back by hand.
func TestAnAppendWhoseWriteFailsRollsBackAllOld(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	old := bytes.Repeat([]byte("old\n"), 1024)
	must(t, f.root.WriteFile("big", old, 0o600))
	if out, err := childCmd(t, "fsize", f.dirPath, f.rootPath).CombinedOutput(); err != nil {
		t.Fatalf("the child: %v: %s", err, out)
	}
	got, err := f.root.ReadFile("big")
	must(t, err)
	if !bytes.Equal(got, old) {
		t.Errorf("rolled back, big holds %d bytes, and want its %d old ones", len(got), len(old))
	}
	runs, err := f.j.Runs()
	if err != nil || len(runs) != 1 || runs[0].Outcome != outcomeRolledBack {
		t.Errorf("Runs after the roll back answered %+v, %v", runs, err)
	}
}

// appendPastLimit is the child of TestAnAppendWhoseWriteFailsRollsBackAllOld: with its file-size
// limit 4 bytes past big's length and SIGXFSZ ignored, it begins run r1, appends past the limit,
// and wants Append refused and the RollBack after it to answer nil. The journal and the copy stay
// beneath the limit.
func appendPastLimit(dirPath, rootPath string) error {
	j, root, err := openBoth(dirPath, rootPath)
	if err != nil {
		return err
	}
	st, err := root.Stat("big")
	if err != nil {
		return err
	}
	signal.Ignore(syscall.SIGXFSZ)
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
		return err
	}
	setTo(&lim.Cur, st.Size()+4)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
		return err
	}
	c, err := j.Begin("r1", root, nil)
	if err != nil {
		return err
	}
	if err := c.Append("big", []byte("more than four bytes\n")); err == nil {
		return errors.New("an Append past the file-size limit answered nil")
	}
	return c.RollBack()
}

// setTo sets an rlimit field to n, whichever integer type the system's Rlimit holds.
func setTo[T int64 | uint64](p *T, n int64) { *p = T(n) }
