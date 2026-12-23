package trust

import (
	"os"
	"path/filepath"
	"testing"
)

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

// What it costs when this fails: on Windows a folder a group owns is told as one account's, or this
// account's own as a group's, or an owner no account has is taken for one the system knows. The
// system calls one service's own SID, as TrustedInstaller's, a group, which is why groupOwns never
// asks it of one.
func TestOthersWriteOnWindowsAsksTheSystemWhetherAnOwnerIsAGroup(t *testing.T) {
	t.Parallel()
	for sid, want := range map[string]bool{everyone: true, administrators: true, trustedInstaller: true, me(t): false} {
		if got, err := groupSID(sid); got != want || err != nil {
			t.Errorf("%s: a group %t, %v, and want %t", sid, got, err, want)
		}
	}
	if got, err := groupSID("S-1-5-21-1-2-3-4"); got || err == nil {
		t.Errorf("a SID no account has: a group %t, %v, and want an error", got, err)
	}
}
