package appdirs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test asks GetShortPathName for the 8.3 form
)

// shortPath is path with each name in its 8.3 form, as GetShortPathName gives it. It fails t where
// the volume made path's last name none.
func shortPath(t *testing.T, path string) string {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetShortPathName(p, &buf[0], uint32(len(buf)))
	if err != nil {
		t.Fatal(err)
	}
	short := windows.UTF16ToString(buf[:n])
	if strings.EqualFold(filepath.Base(short), filepath.Base(path)) {
		t.Fatalf("the volume of %s makes no 8.3 name, so no row here says anything of one", path)
	}
	return short
}

// On Windows a file below a folder is held in the folder's long and 8.3 forms, whichever Roots was
// given, through a junction by the junction's two forms and the target's two, in any case and with
// either slash.
//
// What it costs when this fails: TEMP is C:\Users\RUNNER~1\..., a program prints the same file as
// C:\Users\runneradmin\..., and the path is not known for the temp folder's.
func TestOnWindowsRootsHoldEachFormCaseAndSlash(t *testing.T) {
	t.Parallel()
	b := testDir(t)
	real := folder(t, filepath.Join(folder(t, filepath.Join(b, "a long folder name")), "another long name"))
	at := filepath.Join(b, "a long junction name")
	link(t, at, real)
	target := []string{real, shortPath(t, real)}
	through := []string{at, shortPath(t, at)}
	for _, given := range slices.Concat(through, target) {
		r := rootsOf(given)
		want := target
		if slices.Contains(through, given) {
			want = slices.Concat(through, target)
		}
		for _, dir := range want {
			heldBelow(t, r, dir)
			for _, p := range []string{strings.ToUpper(dir) + `\x`, strings.ToLower(dir) + `\x`, filepath.ToSlash(dir) + "/x"} {
				if !r.Holds(p) {
					t.Errorf("given %s: Holds(%s) = false, with %q", given, p, r.dirs)
				}
			}
		}
	}
}

// On Windows a temp folder that names a pipe is kept as written and nothing opens it.
//
// What it costs when this fails: a TMP that names a pipe makes the program a client of the pipe's
// server.
func TestOnWindowsRootsOpenNoPipe(t *testing.T) {
	t.Parallel()
	name, reached := listeningPipe(t)
	for _, p := range []string{`\\.\pipe\` + name, `\\?\pipe\` + name} {
		if got := rootsOf(p); len(got.dirs) != 1 || got.dirs[0] != p {
			t.Errorf("the spellings of %s = %q, and want it alone", p, got.dirs)
		}
	}
	if err := reached(); err != nil {
		t.Error(err)
	}
	other, seen := listeningPipe(t)
	openedByHand(t, other, seen)
}

// On Windows a volume's root, a bare share among them, is its own long and 8.3 form.
//
// What it costs when this fails: a TMP that is a bare share adds a folder of the share that nothing
// named to the temp folders.
func TestOnWindowsAVolumesRootIsItsOwnForms(t *testing.T) {
	t.Parallel()
	for _, root := range []string{`\\host\share`, `\\host\share\`, `C:\`} {
		if long, short := forms(root); long != root || short != root {
			t.Errorf("the forms of %s = %s and %s, and want it alone", root, long, short)
		}
	}
}

// On Windows a file below a bare share is held, and the share itself and one whose name only starts
// the same are not. The text alone is asked: rootsOf would look for the host on the network.
//
// What it costs when this fails: TMP is a bare share, and no file in it is known for the temp
// folder's.
func TestOnWindowsRootsHoldAFileBelowABareShare(t *testing.T) {
	t.Parallel()
	for _, given := range []string{`\\host\share`, `\\host\share\`} {
		r := Roots{dirs: []string{rooted(given)}}
		for p, want := range map[string]bool{
			`\\host\share\x`: true, `\\HOST\share\a\x`: true, `//host/share/x`: true,
			`\\host\share`: false, `\\host\share\`: false, `\\host\sharefoo\x`: false, `\\host\other\x`: false,
		} {
			if got := r.Holds(p); got != want {
				t.Errorf("given %s: Holds(%s) = %v, and want %v, with %q", given, p, got, want, r.dirs)
			}
		}
	}
	for _, dir := range []string{`C:\`, `C:\x`, `\\host\share\x`} {
		if got := rooted(dir); got != dir {
			t.Errorf("rooted(%s) = %s, and want it as it is", dir, got)
		}
	}
}
