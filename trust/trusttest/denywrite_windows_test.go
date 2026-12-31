package trusttest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"
)

// state is p's owner, group and access list, with the list's control flags.
func state(t *testing.T, p string) string {
	t.Helper()
	return sddl(t, p)
}

// isRoot is false: no account of Windows gets past an access list by what it is.
func isRoot() bool { return false }

// What it costs when this fails: on Windows a folder shut to a test's program lets it remove or
// rename a name in it all the same, by an entry of the name's own list or of the folder's that lets
// in the account, a group of its or the owner; or a list with no entry for the account shuts it out
// of reading too.
func TestDenyWriteOnWindowsHoldsWhateverTheListsOfTheFolderAndTheNameLetIn(t *testing.T) {
	t.Parallel()
	for name, list := range map[string]string{
		"this account":              "D:P(A;;FA;;;" + me(t) + ")",
		"Everyone":                  "D:P(A;;FA;;;WD)",
		"Users and SYSTEM":          "D:P(A;;FA;;;BU)(A;;FA;;;SY)(A;;FA;;;" + me(t) + ")",
		"the owner":                 "D:P(A;;FA;;;OW)",
		"Everyone, passed on":       "D:P(A;OICI;FA;;;WD)",
		"everyone, by no list":      "D:NO_ACCESS_CONTROL",
		"Everyone, after a refusal": "D:P(D;;WP;;;BG)(A;;FA;;;WD)",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			folder, beside := shutTree(t)
			file, empty := filepath.Join(folder, "file"), filepath.Join(folder, "empty")
			full, inner := filepath.Join(folder, "full"), filepath.Join(folder, "full", "inner")
			// The folder last, so that nothing it passes on, or stops passing on, reaches a name in it.
			for _, p := range []string{inner, full, empty, file, folder} {
				setList(t, p, list)
			}
			before := states(t, folder, file, empty, full, inner)
			r, restore, _ := denyWrite(t, folder)
			wantRefused(t, "make a file", os.WriteFile(filepath.Join(folder, "made"), nil, 0o600))
			wantRefused(t, "make a folder", os.Mkdir(filepath.Join(folder, "made"), 0o700))
			wantRefused(t, "remove a file", os.Remove(file))
			wantRefused(t, "remove a file by RemoveAll", os.RemoveAll(file))
			wantRefused(t, "remove an empty folder", os.Remove(empty))
			wantRefused(t, "rename a file", os.Rename(file, filepath.Join(folder, "renamed")))
			wantRefused(t, "rename a file into it", os.Rename(beside, filepath.Join(folder, "beside")))
			if b, err := os.ReadFile(file); err != nil || string(b) != "data" {
				t.Errorf("read a file in it: %q, %v", b, err)
			}
			if err := os.WriteFile(file, []byte("data"), 0o600); err != nil {
				t.Errorf("write into a file in it: %v", err)
			}
			restore()
			wantStates(t, "after restore", before)
			r.end()
			if r.failed {
				t.Errorf("%q", r.said)
			}

			r, _, _ = denyWrite(t, file)
			f, err := os.OpenFile(file, os.O_WRONLY, 0)
			if err == nil {
				_ = f.Close() // only opened
			}
			wantRefused(t, "open the file, shut itself, to write", err)
			if b, err := os.ReadFile(file); err != nil || string(b) != "data" {
				t.Errorf("read the file, shut itself: %q, %v", b, err)
			}
			r.end()
			if r.failed {
				t.Errorf("the file: %q", r.said)
			}
			wantStates(t, "after the test's end", before)
		})
	}
}

// What it costs when this fails: on Windows a DenyWrite takes more from a name than the right to
// remove it, or reaches past the names directly in the folder, so a test sees refusals Unix does
// not give.
func TestDenyWriteOnWindowsDeniesEachNameInTheFolderDELETEAloneAndNothingBeneath(t *testing.T) {
	t.Parallel()
	folder, _ := shutTree(t)
	inner := states(t, filepath.Join(folder, "full", "inner"))
	r, _, _ := denyWrite(t, folder)
	for name, want := range map[string]string{".": "(D;;DCLCDT;;;", "file": "(D;;SD;;;", "empty": "(D;;SD;;;", "full": "(D;;SD;;;"} {
		s := state(t, filepath.Join(folder, name))
		if strings.Count(s, "(D;") != 1 || !strings.Contains(s, want) {
			t.Errorf("%s: the list is %s, and want one refusal in it, %s", name, s, want)
		}
	}
	wantStates(t, "beneath a folder in it", inner)
	r.end()
	if r.failed {
		t.Errorf("%q", r.said)
	}
}

// What it costs when this fails: on Windows a test that shuts a folder holding a link or a junction
// changes the list of what it names, outside, or lets the link itself be removed.
func TestDenyWriteOnWindowsShutsALinkInTheFolderAsItselfAndNotWhatItNames(t *testing.T) {
	t.Parallel()
	folder, beside := shutTree(t)
	outside := t.TempDir()
	kept := filepath.Join(outside, "kept")
	write(t, kept)
	link, at := filepath.Join(folder, "link"), filepath.Join(folder, "junction")
	if err := os.Symlink(beside, link); err != nil {
		t.Fatal(err)
	}
	junction(t, at, outside)
	before := states(t, beside, outside, kept)
	r, _, _ := denyWrite(t, folder)
	wantStates(t, "during", before)
	wantRefused(t, "remove the link", os.Remove(link))
	wantRefused(t, "remove the junction", os.Remove(at))
	r.end()
	if r.failed {
		t.Errorf("%q", r.said)
	}
	wantStates(t, "after the test's end", before)
	for _, p := range []string{link, at} {
		if err := os.Remove(p); err != nil {
			t.Errorf("remove %s after the test's end: %v", p, err)
		}
	}
}

// What it costs when this fails: on Windows a DenyWrite of a folder holding a name whose list this
// account may not change passes, that name still removable, or fails and leaves the folder shut.
func TestDenyWriteOnWindowsFailsANameWhoseListItCannotChangeAndPutsBackTheRest(t *testing.T) {
	t.Parallel()
	folder, _ := shutTree(t)
	held := filepath.Join(folder, "held")
	write(t, held)
	// An OWNER RIGHTS entry stands in for the rights the owner keeps under any list: all but WRITE_DAC.
	setList(t, held, "D:P(A;;FA;;;SY)(A;;0x1b01ff;;;OW)")
	before := states(t, folder, filepath.Join(folder, "file"), filepath.Join(folder, "empty"), filepath.Join(folder, "full"), held)
	r := call(t, func(r *recorder) { trusttest.DenyWrite(r, folder) })
	r.end()
	if !r.failed || !r.says(filepath.Join("folder", "held")) || !r.says("the lists it read are put back") {
		t.Errorf("DenyWrite of a folder holding %s, whose list it cannot change: failed %v, %q, and want a failure naming it", held, r.failed, r.said)
	}
	wantStates(t, "after the DenyWrite that failed", before)
}

// What it costs when this fails: on Windows a file put at the path meanwhile is given the list of
// the file DenyWrite shut, by restore or at the test's end.
func TestDenyWriteOnWindowsGivesNoListToAFileSwappedInAtThePath(t *testing.T) {
	t.Parallel()
	p, there := filepath.Join(t.TempDir(), "shut"), filepath.Join(t.TempDir(), "there")
	write(t, p, there)
	setList(t, there, ownList(t))
	before := states(t, there)
	r, restore, _ := denyWrite(t, p)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(there, p); err != nil {
		t.Fatal(err)
	}
	restore()
	wantStates(t, "after restore", before)
	r.end()
	wantStates(t, "after the test's end", before)
	if r.failed {
		t.Errorf("a file another was put in place of: %q", r.said)
	}
}

// What it costs when this fails: on Windows a name in the folder this account may remove still
// passes for shut, as DenyWrite asked for the folder's own rights alone.
func TestDenyWriteOnWindowsSkipsWhereANameInTheFolderCanStillBeRemoved(t *testing.T) {
	t.Parallel()
	folder, _ := shutTree(t)
	file := filepath.Join(folder, "file")
	before := states(t, folder, file)
	r := call(t, func(r *recorder) {
		trusttest.DenyWriteBy(r, folder, func(path string) (string, error) {
			setList(t, file, ownList(t)) // the denied DELETE taken off the name again
			return trusttest.TryWrite(path)
		})
	})
	if !r.skipped || r.failed || !r.says("may write it still") {
		t.Errorf("skipped %v, failed %v, %q, and want a skip", r.skipped, r.failed, r.said)
	}
	wantStates(t, "after the skip", before)
}

// What it costs when this fails: on Windows a folder that holds two names of one file, or a name with
// a dot at its end, which only a path of the long form opens, fails its test, keeps a denied DELETE, or
// loses a list the test gave it after restore.
func TestDenyWriteOnWindowsShutsTwoNamesOfOneFileAndANameWithADotAtItsEnd(t *testing.T) {
	t.Parallel()
	folder, _ := shutTree(t)
	file, twin, dot := filepath.Join(folder, "file"), filepath.Join(folder, "twin"), `\\?\`+filepath.Join(folder, "dot.")
	if err := os.Link(file, twin); err != nil {
		t.Fatal(err)
	}
	write(t, dot)
	before := states(t, folder, file, twin, dot)
	r, restore, _ := denyWrite(t, folder)
	for _, p := range []string{file, twin, dot} {
		wantRefused(t, "remove "+p, os.Remove(p))
	}
	restore()
	wantStates(t, "after restore", before)
	setList(t, file, ownList(t)) // which the end must leave: a name shut twice would be put back again
	after := states(t, file, twin)
	r.end()
	wantStates(t, "after the test's end", after)
	for _, p := range []string{file, twin, dot} {
		if err := os.Remove(p); err != nil {
			t.Errorf("remove %s after the test's end: %v", p, err)
		}
	}
	if r.failed {
		t.Errorf("%q", r.said)
	}
}

// What it costs when this fails: a program whose TestMain leaves First out has every DenyWrite test
// skip on a hosted runner, and the skip does not say what to do.
func TestDenyWritesSkipOnWindowsNamesFirst(t *testing.T) {
	t.Parallel()
	p, _ := private(t, false)
	r := call(t, func(r *recorder) {
		trusttest.DenyWriteBy(r, p, func(string) (string, error) { return "", nil })
	})
	if !r.skipped || !r.says("SeRestorePrivilege") || !r.says("testkit.Before(trusttest.First)") {
		t.Errorf("skipped %v, %q, and want a skip naming SeRestorePrivilege and testkit.Before(trusttest.First)", r.skipped, r.said)
	}
}
