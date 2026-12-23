package trust

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// What it costs when this fails: on Windows a folder of this account's alone is told as one another
// can write, by the mode Go makes up for it; or one account of a list is told and the other is not;
// or what is told does not go once its fix is run.
func TestOthersWriteOnWindowsReadsTheListOfTheFolderItHolds(t *testing.T) {
	t.Parallel()
	d := nativeDir(t)
	f, err := os.Open(d)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := OthersWrite(f)
	wantOthers(t, "a folder of this account's, SYSTEM's and Administrators'", d, got, err)

	const users = "S-1-5-32-545"
	mine := entry{mode: windows.GRANT_ACCESS, sid: me(t), mask: full, inherit: windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT}
	setList(t, d, mine, grant(everyone, windows.FILE_GENERIC_WRITE), grant(users, windows.FILE_GENERIC_WRITE))
	got, err = OthersWrite(f)
	if err != nil || len(got) != 2 {
		t.Fatalf("a list that lets two write: %v, %v, and want two", got, err)
	}
	for _, u := range got { // in the list's order, which the system chooses
		if who := u.Fix.Revoke; who != everyone && who != users || u.Fix != (Fix{Revoke: who}) {
			t.Errorf("a list that lets two write: the fix %+v, and want a Revoke of Everyone or of Users alone", u.Fix)
		}
		u.Fix.Path = d
		runFix(t, u.Fix)
	}
	got, err = OthersWrite(f)
	wantOthers(t, "the same, each fix run", d, got, err)
}

// What it costs when this fails: on Windows a fix is given for the top of the system drive, held
// open under a name that does not show it, and a person who runs it changes the whole drive; or a
// folder in the top is taken for the top and has no fix.
func TestOthersWriteOnWindowsTellsTheTopOfAVolumeByItsHandle(t *testing.T) {
	t.Parallel()
	d := nativeDir(t)
	root := filepath.VolumeName(d) + `\`
	for _, name := range []string{root, d + `\..`} {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if top, err := topOf(f); !top || err != nil {
			t.Errorf("%s: top %t, %v, and want the top of its volume", name, top, err)
		}
		got, err := OthersWrite(f)
		if err != nil || len(got) == 0 {
			t.Errorf("%s: %v, %v, and want the accounts that may add a folder there", name, got, err)
		}
		for _, u := range got {
			wantRefused(t, name, u, refusal{want: ErrOthersWrite, says: "it is the top of a volume, so no fix is given"})
		}
	}
	f, err := os.Open(d)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if top, err := topOf(f); top || err != nil {
		t.Errorf("%s: top %t, %v, and want a folder below the top", d, top, err)
	}
}
