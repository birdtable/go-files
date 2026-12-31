package trusttest_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"
)

// shutTree is a folder of the test's own that holds file, a file, and empty and full, folders, full
// holding a file inner; and beside is a file in another folder of the test's.
func shutTree(t *testing.T) (folder, beside string) {
	t.Helper()
	folder, beside = filepath.Join(t.TempDir(), "folder"), filepath.Join(t.TempDir(), "beside")
	for _, d := range []string{folder, filepath.Join(folder, "empty"), filepath.Join(folder, "full")} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{filepath.Join(folder, "file"), filepath.Join(folder, "full", "inner"), beside} {
		if err := os.WriteFile(p, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder, beside
}

// states is the mode of each of ps on Unix, the bits beside the nine among it, and on Windows its
// owner, group and access list with its control flags.
func states(t *testing.T, ps ...string) map[string]string {
	t.Helper()
	all := map[string]string{}
	for _, p := range ps {
		all[p] = state(t, p)
	}
	return all
}

// wantStates fails t for each name of before whose state is another now.
func wantStates(t *testing.T, when string, before map[string]string) {
	t.Helper()
	for p, b := range before {
		if now := state(t, p); now != b {
			t.Errorf("%s: %s is %s, and was %s", when, p, now, b)
		}
	}
}

// denyWrite is DenyWrite of path by a recorder, which the caller ends, and its restore. As root on
// Unix it checks the skip, that nothing stayed changed, and answers false.
func denyWrite(t *testing.T, path string) (r *recorder, restore func(), ok bool) {
	t.Helper()
	before := states(t, path)
	r = call(t, func(r *recorder) { restore = trusttest.DenyWrite(r, path) })
	if isRoot() {
		if !r.skipped || r.failed || len(r.cleanups) != 0 {
			t.Errorf("as root: skipped %v, failed %v, %d cleanups, %q, and want a skip with nothing left to put back", r.skipped, r.failed, len(r.cleanups), r.said)
		}
		wantStates(t, "as root, skipped", before)
		return r, nil, false
	}
	if r.failed || r.skipped {
		t.Fatalf("DenyWrite %s: %q", path, r.said)
	}
	return r, restore, true
}

// wantRefused fails t unless err is a refusal of this account.
func wantRefused(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("%s: %v, and want fs.ErrPermission", what, err)
	}
}

// change is one change of a name in a folder.
type change struct {
	name string
	do   func() error
}

// changes are the changes of a name in folder that a shut folder refuses, each of which this
// account can make in a folder of its own, in this order.
func changes(folder, beside string) []change {
	in := func(name string) string { return filepath.Join(folder, name) }
	return []change{
		{"make a file", func() error { return os.WriteFile(in("made"), nil, 0o600) }},
		{"make a folder", func() error { return os.Mkdir(in("madefolder"), 0o700) }},
		{"rename a file", func() error { return os.Rename(in("file"), in("renamed")) }},
		{"rename a folder", func() error { return os.Rename(in("full"), in("renamedfolder")) }},
		{"rename a file into it", func() error { return os.Rename(beside, in("beside")) }},
		{"remove a file", func() error { return os.Remove(in("renamed")) }},
		{"remove an empty folder", func() error { return os.Remove(in("empty")) }},
	}
}

// What it costs when this fails: a test of a program that may not write a folder lets it write the
// folder after all on one system, so the failure it checks is never made there; or the folder stays
// shut after the test, and cannot be removed.
func TestDenyWriteOfAFolderRefusesEachChangeOfANameInItUntilRestoredOrTheTestEnds(t *testing.T) {
	t.Parallel()
	for _, by := range []string{"restore", "the test's end"} {
		folder, beside := shutTree(t)
		file, empty, full := filepath.Join(folder, "file"), filepath.Join(folder, "empty"), filepath.Join(folder, "full")
		inner := filepath.Join(full, "inner")
		before := states(t, folder, file, empty, full, inner)
		r, restore, ok := denyWrite(t, folder)
		if !ok {
			return
		}

		for _, c := range changes(folder, beside) {
			if c.name == "remove a file" { // by the name it has still, as its rename was refused
				c.do = func() error { return os.Remove(file) }
			}
			wantRefused(t, c.name, c.do())
		}
		wantRefused(t, "remove a file by RemoveAll", os.RemoveAll(file))
		wantRefused(t, "remove an empty folder by RemoveAll", os.RemoveAll(empty))
		wantRefused(t, "rename a file over one in it", os.Rename(beside, file))

		if es, err := os.ReadDir(folder); err != nil || len(es) != 3 {
			t.Errorf("list the folder shut: %d names, %v, and want the 3 it holds", len(es), err)
		}
		if b, err := os.ReadFile(file); err != nil || string(b) != "data" {
			t.Errorf("read a file in the folder shut: %q, %v", b, err)
		}
		if err := os.WriteFile(file, []byte("more"), 0o600); err != nil {
			t.Errorf("write into a file in the folder shut: %v", err)
		}
		made := filepath.Join(full, "made")
		if err := os.WriteFile(made, nil, 0o600); err != nil {
			t.Errorf("make a file in a folder of the folder shut: %v", err)
		}
		if err := os.Remove(made); err != nil {
			t.Errorf("remove a file in a folder of the folder shut: %v", err)
		}

		if by == "restore" {
			restore()
			wantStates(t, "after restore", before)
			for _, c := range changes(folder, beside) {
				if err := c.do(); err != nil {
					t.Errorf("%s, after restore: %v", c.name, err)
				}
			}
			r.end()
		} else {
			r.end()
			wantStates(t, "after the test's end", before)
		}
		if r.failed {
			t.Errorf("by %s: %q", by, r.said)
		}
		if err := os.RemoveAll(folder); err != nil {
			t.Errorf("remove the folder after %s: %v", by, err)
		}
	}
}

// What it costs when this fails: a test of a program that may not write a file lets it write the
// file, or keeps it from reading it or removing it, on one system and not on another; or the file
// stays shut after the test.
func TestDenyWriteOfAFileRefusesEachWriteOfItAndNothingElse(t *testing.T) {
	t.Parallel()
	p, _ := private(t, false)
	before := states(t, p)
	r, restore, ok := denyWrite(t, p)
	if !ok {
		return
	}
	for name, flag := range map[string]int{"to write": os.O_WRONLY, "to read and write": os.O_RDWR, "to append": os.O_WRONLY | os.O_APPEND} {
		f, err := os.OpenFile(p, flag, 0)
		if err == nil {
			_ = f.Close() // only opened
		}
		wantRefused(t, "open the file "+name, err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "data" {
		t.Errorf("read the file shut: %q, %v", b, err)
	}
	restore()
	wantStates(t, "after restore", before)
	r.end()
	wantStates(t, "after the test's end", before)
	if r.failed {
		t.Fatalf("%q", r.said)
	}

	r, restore, _ = denyWrite(t, p)
	if err := os.Remove(p); err != nil {
		t.Errorf("remove the file shut, from a folder that is not: %v", err)
	}
	restore()
	r.end()
	if r.failed {
		t.Errorf("a file the test removed: %q", r.said)
	}
}

// What it costs when this fails: a test that calls restore halfway, and then changes what the folder
// holds, is failed at its end, or has the name it made given the list or mode of another.
func TestDenyWriteOnceRestoredLeavesWhatTheTestChangesAfter(t *testing.T) {
	t.Parallel()
	folder, beside := shutTree(t)
	file := filepath.Join(folder, "file")
	r, restore, ok := denyWrite(t, folder)
	if !ok {
		return
	}
	restore()
	restore()
	if err := os.Rename(beside, file); err != nil {
		t.Fatal(err)
	}
	trusttest.Loosen(t, folder, trusttest.OthersRead)
	trusttest.Loosen(t, file, trusttest.OthersRead)
	after := states(t, folder, file)
	restore()
	r.end()
	if r.failed {
		t.Errorf("restore called three times, and the test's end: %q", r.said)
	}
	wantStates(t, "after the test's end", after)
}

// What it costs when this fails: a second DenyWrite of one path takes the shut list or mode for the
// one to put back, so an early restore of the first leaves the path shut for good.
func TestDenyWriteOfAPathThisAccountMayNotWriteFailsTheTestAndChangesNothing(t *testing.T) {
	t.Parallel()
	for _, folder := range []bool{false, true} {
		for name, first := range map[string]func(*recorder, string){
			"a DenyWrite": func(r *recorder, p string) { trusttest.DenyWrite(r, p) },
			"a Deny":      func(r *recorder, p string) { trusttest.Deny(r, p) },
		} {
			p, _ := private(t, folder)
			before := states(t, p)
			r := call(t, func(r *recorder) { first(r, p) })
			if isRoot() {
				if !r.skipped {
					t.Errorf("%s as root: %q, and want a skip", name, r.said)
				}
				continue
			}
			if r.failed || r.skipped {
				t.Fatalf("%s, a folder %v: %q", name, folder, r.said)
			}
			during := states(t, p)
			second := call(t, func(r *recorder) { trusttest.DenyWrite(r, p) })
			if !second.failed || second.skipped || !second.says("may not write it already") || len(second.cleanups) != 0 {
				t.Errorf("DenyWrite of what %s holds, a folder %v: failed %v, skipped %v, %d cleanups, %q", name, folder, second.failed, second.skipped, len(second.cleanups), second.said)
			}
			wantStates(t, "after the DenyWrite that failed", during)
			r.end()
			wantStates(t, "after the test's end", before)
			if r.failed {
				t.Errorf("%s, a folder %v: %q", name, folder, r.said)
			}
		}
	}
}

// unread fails t unless this account cannot open p to read.
func unread(t *testing.T, when, p string) {
	t.Helper()
	f, err := os.Open(p)
	if err == nil {
		_ = f.Close() // only opened
	}
	wantRefused(t, when+": open "+p+" to read", err)
}

// What it costs when this fails: a test that shuts a folder, and denies a name in it or the folder
// itself, finds one of the two undone by the other, or is left with a name shut for good.
func TestDenyWriteAndADenyOfItOrOfANameInItHoldTogetherAndAllIsPutBack(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, denied string
		first        bool // the Deny before the DenyWrite
	}{
		{"a file in it, denied first", "file", true},
		{"a file in it, denied after", "file", false},
		{"a folder in it, denied first", "full", true},
		{"a folder in it, denied after", "full", false},
		{"the folder itself, denied after", ".", false},
	} {
		for _, early := range []bool{false, true} {
			folder, _ := shutTree(t)
			denied := filepath.Join(folder, c.denied)
			before := states(t, folder, filepath.Join(folder, "file"), filepath.Join(folder, "empty"), filepath.Join(folder, "full"), filepath.Join(folder, "full", "inner"))
			var restore func()
			r := call(t, func(r *recorder) {
				if c.first {
					trusttest.Deny(r, denied)
				}
				restore = trusttest.DenyWrite(r, folder)
				if !c.first {
					trusttest.Deny(r, denied)
				}
			})
			if isRoot() {
				if !r.skipped {
					t.Errorf("%s, as root: %q, and want a skip", c.name, r.said)
				}
				return
			}
			if r.failed || r.skipped {
				t.Fatalf("%s: %q", c.name, r.said)
			}
			made := filepath.Join(folder, "made")
			wantRefused(t, c.name+": make a file", os.WriteFile(made, nil, 0o600))
			wantRefused(t, c.name+": remove the empty folder", os.Remove(filepath.Join(folder, "empty")))
			unread(t, c.name, denied)
			if early {
				restore()
				unread(t, c.name+", after restore", denied)
				err := os.WriteFile(made, nil, 0o600)
				if c.denied == "." {
					wantRefused(t, c.name+", after restore: make a file", err)
				} else if err != nil {
					t.Errorf("%s, after restore: make a file: %v", c.name, err)
				}
			}
			r.end()
			if r.failed {
				t.Errorf("%s, restored early %v: %q", c.name, early, r.said)
			}
			wantStates(t, c.name+", after the test's end", before)
		}
	}
}

// What it costs when this fails: a test that shuts a folder and a folder in it, and restores the
// outer one first, is failed on one system and not on another, or opens the inner one too.
func TestDenyWriteOfAFolderAndOfOneInItAreRestoredInEitherOrder(t *testing.T) {
	t.Parallel()
	for _, outerFirst := range []bool{false, true} {
		folder, _ := shutTree(t)
		full, inner := filepath.Join(folder, "full"), filepath.Join(folder, "full", "inner")
		before := states(t, folder, filepath.Join(folder, "file"), full, inner)
		outer, restoreOuter, ok := denyWrite(t, folder)
		if !ok {
			return
		}
		in, restoreInner, _ := denyWrite(t, full)
		wantRefused(t, "both shut: remove a file of the inner", os.Remove(inner))
		wantRefused(t, "both shut: remove a file of the outer", os.Remove(filepath.Join(folder, "file")))
		if outerFirst {
			restoreOuter()
			if err := os.WriteFile(filepath.Join(folder, "made"), nil, 0o600); err != nil {
				t.Errorf("the outer restored: make a file in it: %v", err)
			}
			wantRefused(t, "the outer restored: remove a file of the inner", os.Remove(inner))
			restoreInner()
		} else {
			restoreInner()
			wantRefused(t, "the inner restored: remove a file of the outer", os.Remove(filepath.Join(folder, "file")))
			restoreOuter()
		}
		in.end()
		outer.end()
		if in.failed || outer.failed {
			t.Errorf("the outer first %v: %q, %q", outerFirst, in.said, outer.said)
		}
		wantStates(t, "after the test's end", before)
	}
}

// What it costs when this fails: a restore undoes a Loosen the test still counts on, or leaves the
// path shut and says nothing; or the Loosen's own put back leaves the path shut after the test.
func TestDenyWriteRestoredWhileALoosenHoldsFailsTheTestWhoseEndPutsItBack(t *testing.T) {
	t.Parallel()
	for _, folder := range []bool{false, true} {
		p, _ := private(t, folder)
		before := states(t, p)
		var restore func()
		r := call(t, func(r *recorder) {
			restore = trusttest.DenyWrite(r, p)
			trusttest.Loosen(r, p, trusttest.OthersRead)
		})
		if isRoot() {
			if !r.skipped {
				t.Errorf("as root: %q, and want a skip", r.said)
			}
			return
		}
		if r.failed || r.skipped {
			t.Fatalf("a folder %v: %q", folder, r.said)
		}
		during := states(t, p)
		restore()
		if !r.failed || !r.says("changed since") {
			t.Errorf("a folder %v: restore under a Loosen: failed %v, %q, and want a failure saying it was changed since", folder, r.failed, r.said)
		}
		wantStates(t, "after the restore that failed", during)
		r.end()
		wantStates(t, "after the test's end", before)
	}
}

// What it costs when this fails: where this account may write the path still, a test goes on as
// though it may not, or the name made to learn it stays; or a try that fails for a reason of its own
// skips a test that should fail.
func TestDenyWriteThatDidNotHoldIsPutBackAndLeavesNoName(t *testing.T) {
	t.Parallel()
	for _, folder := range []bool{false, true} {
		p, _ := private(t, folder)
		before := states(t, p)
		made := filepath.Join(t.TempDir(), "made")
		r := call(t, func(r *recorder) {
			trusttest.DenyWriteBy(r, p, func(string) (string, error) { return made, os.WriteFile(made, nil, 0o600) })
		})
		if !r.skipped || r.failed || !r.says("may write it still") || len(r.cleanups) != 0 {
			t.Errorf("a folder %v, written still: skipped %v, failed %v, %d cleanups, %q", folder, r.skipped, r.failed, len(r.cleanups), r.said)
		}
		if _, err := os.Lstat(made); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a folder %v: the name made to learn it: %v, and want it gone", folder, err)
		}
		wantStates(t, "after the skip", before)

		r = call(t, func(r *recorder) {
			trusttest.DenyWriteBy(r, p, func(string) (string, error) { return "", fs.ErrNotExist })
		})
		if !r.failed || r.skipped || !r.says("not a refusal of this account") || len(r.cleanups) != 0 {
			t.Errorf("a folder %v, a try that fails otherwise: skipped %v, failed %v, %d cleanups, %q", folder, r.skipped, r.failed, len(r.cleanups), r.said)
		}
		wantStates(t, "after the failure", before)
	}
}

// What it costs when this fails: a misspelt path passes as shut, and the test checks nothing.
func TestDenyWriteOfANameNotThereFailsTheTest(t *testing.T) {
	t.Parallel()
	r := call(t, func(r *recorder) { trusttest.DenyWrite(r, filepath.Join(t.TempDir(), "none")) })
	if !r.failed || r.skipped {
		t.Errorf("failed %v, skipped %v, %q, and want a failure", r.failed, r.skipped, r.said)
	}
}
