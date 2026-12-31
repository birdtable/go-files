package trusttest_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/trust/trusttest"
)

// sddl is the owner, group and access list of p, the list's control flags among them (whether it
// takes nothing from the folder above, and whether it was marked auto-inherited), as SDDL: before
// and after a change it is read by the same flags, so a put back that changed any of them shows.
func sddl(t *testing.T, p string) string {
	t.Helper()
	sd, err := trusttest.NamedSecurityInfo(p, windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

// What it costs when this fails: on Windows a test leaves a name's access list other than it
// found it, an entry added or one it inherited made its own, for the tests after it.
func TestEachChangeOnWindowsPutsBackTheAccessListItFound(t *testing.T) {
	t.Parallel()
	for _, folder := range []bool{false, true} {
		p, _ := private(t, folder)
		before := sddl(t, p)
		changes := map[string]func(r *recorder){
			"Deny": func(r *recorder) { trusttest.Deny(r, p) },
		}
		for _, who := range []trusttest.Who{trusttest.GroupReads, trusttest.GroupWrites, trusttest.OthersRead, trusttest.OthersWrite} {
			changes["Loosen "+string(rune('0'+who))] = func(r *recorder) { trusttest.Loosen(r, p, who) }
		}
		for name, change := range changes {
			r := call(t, change)
			if r.failed || r.skipped {
				t.Fatalf("%s, a folder %v: %q", name, folder, r.said)
			}
			if during := sddl(t, p); during == before {
				t.Errorf("%s, a folder %v: the list is %s, unchanged", name, folder, during)
			}
			r.end()
			if after := sddl(t, p); after != before || r.failed {
				t.Errorf("%s, a folder %v: the list is %s after, and was %s: %q", name, folder, after, before, r.said)
			}
		}
	}
}

// reuse collects the memory nothing holds, then fills blocks of 16 bytes, the size Go keeps the
// SID of Users and that of Everyone in, with b, at most 16 bytes, enough of them to take each block
// freed; it is the blocks, for the caller to hold. A collection alone does not show a SID freed too
// soon, whose bytes stay as they were until its block is used again.
func reuse(b []byte) [][]byte {
	runtime.GC()
	blocks := make([][]byte, 1<<16)
	for i := range blocks {
		blocks[i] = append(make([]byte, 0, 16), b...)
	}
	return blocks
}

// What it costs when this fails: on Windows a name in the folder denied that ends in a dot or a space
// is taken for one removed, and stays shut after the test with nothing said.
func TestDenyOnWindowsPutsBackTheListOfANameWithADotOrASpaceAtItsEnd(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "folder")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dot.", "space "} {
		p := `\\?\` + filepath.Join(folder, name)
		write(t, p)
		before := sddl(t, p)
		r := call(t, func(r *recorder) { trusttest.Deny(r, folder) })
		if r.failed || r.skipped {
			t.Fatalf("%q: %q", name, r.said)
		}
		r.end()
		if after := sddl(t, p); after != before || r.failed {
			t.Errorf("%q: the list is %s after, and was %s: %q", name, after, before, r.said)
		}
		if err := os.Remove(p); err != nil {
			t.Errorf("remove %q: %v", name, err)
		}
	}
}

// What it costs when this fails: on Windows a folder given in the \\?\ form with a backslash at its
// end stays shut after the test, with nothing said, as its own name is looked for in itself.
func TestDenyAndDenyWriteOnWindowsPutBackAFolderGivenInTheLongFormWithABackslashAtItsEnd(t *testing.T) {
	t.Parallel()
	for name, shut := range map[string]func(r *recorder, p string){
		"Deny":      func(r *recorder, p string) { trusttest.Deny(r, p) },
		"DenyWrite": func(r *recorder, p string) { trusttest.DenyWrite(r, p) },
	} {
		folder := filepath.Join(t.TempDir(), "folder")
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		before := sddl(t, folder)
		r := call(t, func(r *recorder) { shut(r, `\\?\`+folder+`\`) })
		if r.failed || r.skipped {
			t.Fatalf("%s: %q", name, r.said)
		}
		if during := sddl(t, folder); during == before {
			t.Errorf("%s: the list is %s, unchanged", name, during)
		}
		r.end()
		if after := sddl(t, folder); after != before || r.failed {
			t.Errorf("%s: the list is %s after, and was %s: %q", name, after, before, r.said)
		}
	}
}

// What it costs when this fails: on Windows a test that loosens a file fails by chance with "The
// parameter is incorrect", the collector having freed the SID of the group to let in before the
// list was made; or, where another SID took its place, the file lets in a group the test did not
// ask for, and nothing says so.
func TestLoosenOnWindowsLetsInTheGroupAskedForThoughFreedMemoryIsUsedAgain(t *testing.T) {
	t.Parallel()
	noSID := bytes.Repeat([]byte{0xff}, 16) // no SID starts so: its first byte is its revision, 1
	for _, row := range []struct {
		name string
		who  trusttest.Who
		over []byte
		want string
	}{
		{"Users, no SID in its place", trusttest.GroupReads, noSID, "(A;;FR;;;BU)"},
		{"Everyone, no SID in its place", trusttest.OthersRead, noSID, "(A;;FR;;;WD)"},
		{"Users, Guests in its place", trusttest.GroupReads, []byte{1, 2, 0, 0, 0, 0, 0, 5, 32, 0, 0, 0, 0x22, 2, 0, 0}, "(A;;FR;;;BU)"},
		{"Everyone, Authenticated Users in its place", trusttest.OthersRead, []byte{1, 1, 0, 0, 0, 0, 0, 5, 11, 0, 0, 0}, "(A;;FR;;;WD)"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "file")
			write(t, p)
			setList(t, p, "D:P(A;;FA;;;"+me(t)+")")
			before := sddl(t, p)
			var blocks [][]byte
			put, err := trusttest.LoosenAfter(p, row.who, func() { blocks = reuse(row.over) })
			runtime.KeepAlive(blocks)
			if err != nil {
				t.Fatalf("Loosen, with freed memory used again before the list was made: %v", err)
			}
			if during := sddl(t, p); !strings.Contains(during, row.want) {
				t.Errorf("the list is %s, and want %s in it", during, row.want)
			}
			if err := put(); err != nil {
				t.Fatal(err)
			}
			if after := sddl(t, p); after != before {
				t.Errorf("the list is %s after, and was %s", after, before)
			}
		})
	}
}

// What it costs when this fails: on Windows a test that denies a folder leaves each name in it
// with the empty list Windows passed on to it from the folder's, so a test after it cannot open
// what the folder holds, its owner among them.
func TestDenyOnWindowsPutsBackTheListOfEachNameInTheFolder(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "folder")
	inner := filepath.Join(folder, "inner")
	file, deeper := filepath.Join(folder, "file"), filepath.Join(inner, "file")
	if err := os.MkdirAll(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{file, deeper} {
		if err := os.WriteFile(p, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{folder, inner, file, deeper}
	before := map[string]string{}
	for _, p := range names {
		before[p] = sddl(t, p)
	}
	r := call(t, func(r *recorder) { trusttest.Deny(r, folder) })
	if r.failed || r.skipped {
		t.Fatalf("Deny: %q", r.said)
	}
	r.end()
	if r.failed {
		t.Fatalf("Deny's put back: %q", r.said)
	}
	for _, p := range names {
		if after := sddl(t, p); after != before[p] {
			t.Errorf("%s: the list is %s after, and was %s", p, after, before[p])
		}
	}
	for _, p := range []string{file, deeper} {
		if b, err := os.ReadFile(p); err != nil || string(b) != "data" {
			t.Errorf("%s read after the Deny: %q, %v, and want %q", p, b, err, "data")
		}
	}
}

// What it costs when this fails: on Windows a test that denies a folder holding a link gives the
// name the link names, outside the folder, the link's own list in its place.
func TestDenyOnWindowsPutsBackALinkInTheFolderAsItselfAndNotWhatItNames(t *testing.T) {
	t.Parallel()
	folder, target := filepath.Join(t.TempDir(), "folder"), filepath.Join(t.TempDir(), "target")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	// An entry of the target's own, which the link, taking its list from the folder, has not.
	trusttest.Loosen(t, target, trusttest.OthersRead)
	link := filepath.Join(folder, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	before := sddl(t, target)
	r := call(t, func(r *recorder) { trusttest.Deny(r, folder) })
	if r.failed || r.skipped {
		t.Fatalf("Deny: %q", r.said)
	}
	r.end()
	if r.failed {
		t.Fatalf("Deny's put back: %q", r.said)
	}
	if after := sddl(t, target); after != before {
		t.Errorf("the target's list is %s after, and was %s", after, before)
	}
	if b, err := os.ReadFile(link); err != nil || string(b) != "data" {
		t.Errorf("the target read by the link after the Deny: %q, %v, and want %q", b, err, "data")
	}
}

// me is the SID of the account that runs the tests.
func me(t *testing.T) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatalf("the SID of the account that runs the tests: %v", err)
	}
	return u.User.Sid.String()
}

// setList gives p the list sddl writes, which takes nothing from the folder above, and passes its
// inheritable entries on to what a folder holds.
func setList(t *testing.T, p, sddl string) {
	t.Helper()
	sd, err := trusttest.SecurityFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	info := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	if err := windows.SetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, info, nil, nil, dacl, nil); err != nil {
		t.Fatalf("give %s the list %s: %v", p, sddl, err)
	}
}

// ownList is a list a test gives a file outside the folder it denies, or one it removes: one of
// its own, which no file made in a folder of the test's takes from the folder above, and which a
// put of any other name's list changes.
func ownList(t *testing.T) string {
	t.Helper()
	return "D:P(A;;FA;;;" + me(t) + ")(A;;FR;;;WD)"
}

// write makes each of ps a new file holding "data".
func write(t *testing.T, ps ...string) {
	t.Helper()
	for _, p := range ps {
		if err := os.WriteFile(p, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// junction makes at, a new folder, a junction to the folder target, as mklink /J does.
func junction(t *testing.T, at, target string) {
	t.Helper()
	if err := os.Mkdir(at, 0o700); err != nil {
		t.Fatal(err)
	}
	substitute, shown := utf16.Encode([]rune(`\??\`+target)), utf16.Encode([]rune(target))
	names := make([]uint16, 0, len(substitute)+len(shown)+2)
	names = append(append(append(append(names, substitute...), 0), shown...), 0)
	b := binary.LittleEndian.AppendUint32(nil, windows.IO_REPARSE_TAG_MOUNT_POINT)
	for _, v := range []int{8 + 2*len(names), 0, 0, 2 * len(substitute), 2 * (len(substitute) + 1), 2 * len(shown)} {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	for _, c := range names {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	p, err := windows.UTF16PtrFromString(at)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	var n uint32
	err = windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &b[0], uint32(len(b)), nil, 0, &n, nil)
	if cerr := windows.CloseHandle(h); cerr != nil && err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatalf("make %s a junction to %s: %v", at, target, err)
	}
}

// keepBeneath is folder, a new folder of the test's for it to deny, holding keep, a folder whose
// list takes nothing from folder's and lets this account and SYSTEM do anything, on it and on what
// it will hold, as go-files gives its private folders: so while folder is denied, keep and what it
// holds stay this account's to change, as code under a test may. outside is a new folder of the
// test's beside folder.
func keepBeneath(t *testing.T) (folder, keep, outside string) {
	t.Helper()
	folder, outside = filepath.Join(t.TempDir(), "folder"), t.TempDir()
	keep = filepath.Join(folder, "keep")
	if err := os.MkdirAll(keep, 0o700); err != nil {
		t.Fatal(err)
	}
	setList(t, keep, "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;"+me(t)+")")
	return folder, keep, outside
}

// denyWhile denies path, makes change while the Deny holds, then ends the Deny, its put run, and
// is what Deny said.
func denyWhile(t *testing.T, path string, change func()) *recorder {
	t.Helper()
	r := call(t, func(r *recorder) { trusttest.Deny(r, path) })
	if r.failed || r.skipped {
		t.Fatalf("Deny: %q", r.said)
	}
	func() {
		defer r.end()
		change()
	}()
	return r
}

// putRefused fails t unless r, a Deny's, says its put gave the name at name, a path or its end,
// no list, the name holding a file other than the one whose list it read.
func putRefused(t *testing.T, r *recorder, name string) {
	t.Helper()
	if !r.failed || !r.says(name+": "+trusttest.NotRead()) {
		t.Errorf("Deny's put did not say that %s holds a file other than the one whose list it read: %q", name, r.said)
	}
}

// What it costs when this fails: on Windows code under a test that denies a folder swaps a folder
// beneath it, one it may still change, for a junction to a folder outside, and the put gives a
// file there the list of the file it took the place of: a private file outside comes back open to
// the accounts the folder's list lets in.
func TestDenyOnWindowsGivesNoListToAFileReachedByAJunctionSwappedIn(t *testing.T) {
	t.Parallel()
	folder, keep, outside := keepBeneath(t)
	state, there := filepath.Join(keep, "state"), filepath.Join(outside, "x")
	if err := os.Mkdir(state, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(state, "x"), there)
	setList(t, there, ownList(t))
	before := sddl(t, there)
	r := denyWhile(t, folder, func() {
		if err := os.Rename(state, filepath.Join(keep, "old")); err != nil {
			t.Fatal(err)
		}
		junction(t, state, outside)
	})
	if after := sddl(t, there); after != before {
		t.Errorf("%s, reached by the junction: the list is %s after, and was %s", there, after, before)
	}
	putRefused(t, r, filepath.Join("keep", "state", "x"))
}

// What it costs when this fails: on Windows code under a test that denies a folder swaps a file
// beneath it for a hard link to a file of this account's outside, and the put gives that file the
// list of the file it took the place of.
func TestDenyOnWindowsGivesNoListToAFileAHardLinkSwappedInNames(t *testing.T) {
	t.Parallel()
	folder, keep, outside := keepBeneath(t)
	file, there := filepath.Join(keep, "file"), filepath.Join(outside, "file")
	write(t, file, there)
	setList(t, there, ownList(t))
	before := sddl(t, there)
	r := denyWhile(t, folder, func() {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(there, file); err != nil {
			t.Fatal(err)
		}
	})
	if after := sddl(t, there); after != before {
		t.Errorf("%s, named by the hard link: the list is %s after, and was %s", there, after, before)
	}
	putRefused(t, r, filepath.Join("keep", "file"))
}

// What it costs when this fails: on Windows code under a test that denies a folder removes a file
// beneath it and makes it again, and the put gives the new file the old one's list, which may let
// in what the new one's does not.
func TestDenyOnWindowsGivesNoListToANameRemovedAndMadeAgain(t *testing.T) {
	t.Parallel()
	folder, keep, _ := keepBeneath(t)
	again := filepath.Join(keep, "again")
	write(t, again)
	setList(t, again, ownList(t))
	var made string
	r := denyWhile(t, folder, func() {
		if err := os.Remove(again); err != nil {
			t.Fatal(err)
		}
		write(t, again)
		made = sddl(t, again)
	})
	if after := sddl(t, again); after != made {
		t.Errorf("%s, made again: the list is %s after, and was %s when it was made", again, after, made)
	}
	putRefused(t, r, filepath.Join("keep", "again"))
}

// What it costs when this fails: on Windows code under a test that denies a file swaps it, at the
// path denied, for a hard link to another file of this account's, and the put gives that file the
// list of the file denied.
func TestDenyOnWindowsGivesNoListToAFileSwappedInAtThePathDenied(t *testing.T) {
	t.Parallel()
	p, there := filepath.Join(t.TempDir(), "denied"), filepath.Join(t.TempDir(), "there")
	write(t, p, there)
	setList(t, there, ownList(t))
	before := sddl(t, there)
	r := denyWhile(t, p, func() {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(there, p); err != nil {
			t.Fatal(err)
		}
	})
	if after := sddl(t, there); after != before {
		t.Errorf("%s, named by the hard link at the path denied: the list is %s after, and was %s", there, after, before)
	}
	putRefused(t, r, p)
}

// What it costs when this fails: on Windows a Deny of a folder holding a name whose list it cannot
// read fails, as it says, but leaves the folder, and each name in it that only inherits its list,
// with the empty list and nothing to put it back, so a test after it cannot open what the folder
// holds.
func TestDenyOnWindowsFailsANameInTheFolderWhoseListItCannotReadHavingChangedNothing(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "folder")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	file, hidden := filepath.Join(folder, "file"), filepath.Join(folder, "hidden")
	write(t, file, hidden)
	before := map[string]string{folder: sddl(t, folder), file: sddl(t, file)}
	// An OWNER RIGHTS entry stands in for the rights the owner keeps under any list, so one that
	// gives all but READ_CONTROL takes from it the right to read the list; it may still remove it.
	setList(t, hidden, "D:P(A;;FA;;;SY)(A;;0x1d01ff;;;OW)")
	r := call(t, func(r *recorder) { trusttest.Deny(r, folder) })
	r.end()
	if !r.failed || !r.says(filepath.Join("folder", "hidden")) {
		t.Errorf("Deny of a folder holding %s, whose list it cannot read, did not fail naming it: %q", hidden, r.said)
	}
	for p, b := range before {
		if after := sddl(t, p); after != b {
			t.Errorf("%s: the list is %s after the Deny failed, and was %s", p, after, b)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "data" {
		t.Errorf("%s read after the Deny failed: %q, %v, and want %q", file, b, err, "data")
	}
}

// What it costs when this fails: on Windows a test that denies a folder holding a junction walks
// into the folder it names, outside, and the put sets back there the lists read before the Deny,
// undoing what the test changed outside meanwhile; or the empty list, passed on through the
// junction, is left on what the folder outside holds.
func TestDenyOnWindowsWalksNotIntoAJunctionInTheFolder(t *testing.T) {
	t.Parallel()
	folder, outside := filepath.Join(t.TempDir(), "folder"), t.TempDir()
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	changed, kept := filepath.Join(outside, "changed"), filepath.Join(outside, "kept")
	write(t, changed, kept)
	junction(t, filepath.Join(folder, "junction"), outside)
	before := sddl(t, kept)
	var during string
	r := denyWhile(t, folder, func() {
		setList(t, changed, ownList(t))
		during = sddl(t, changed)
	})
	if r.failed {
		t.Fatalf("Deny's put back: %q", r.said)
	}
	if after := sddl(t, changed); after != during {
		t.Errorf("%s, beyond the junction: the list is %s after, and was given %s during the Deny", changed, after, during)
	}
	if after := sddl(t, kept); after != before {
		t.Errorf("%s, beyond the junction: the list is %s after, and was %s", kept, after, before)
	}
}

// What it costs when this fails: on Windows a test that denies a folder gives it, and each name
// in it whose list was marked auto-inherited (AI), as a list SetNamedSecurityInfo or Explorer
// writes is and as one a name made in such a folder takes, its list back without the mark.
func TestDenyOnWindowsPutsBackEachListMarkedAutoInheritedWithTheMark(t *testing.T) {
	t.Parallel()
	_, keep, _ := keepBeneath(t)
	own, made, inner := filepath.Join(keep, "own"), filepath.Join(keep, "made"), filepath.Join(keep, "inner")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, own, made)
	setList(t, own, ownList(t))
	before := map[string]string{}
	for _, p := range []string{keep, own, made, inner} {
		before[p] = sddl(t, p)
		if !strings.Contains(before[p], "D:PAI(") && !strings.Contains(before[p], "D:AI(") {
			t.Fatalf("%s: the list is %s, not marked auto-inherited", p, before[p])
		}
	}
	if r := denyWhile(t, keep, func() {}); r.failed {
		t.Fatalf("Deny's put back: %q", r.said)
	}
	for p, b := range before {
		if after := sddl(t, p); after != b {
			t.Errorf("%s: the list is %s after, and was %s", p, after, b)
		}
	}
}

// denyInThenOf denies name, then the folder that holds it, and ends both, their puts run, failing
// t unless each list in lists is as it was and file reads.
func denyInThenOf(t *testing.T, name, folder, file string, lists ...string) {
	t.Helper()
	before := map[string]string{}
	for _, p := range lists {
		before[p] = sddl(t, p)
	}
	r := call(t, func(r *recorder) {
		trusttest.Deny(r, name)
		trusttest.Deny(r, folder)
	})
	if r.failed || r.skipped {
		t.Fatalf("Deny of %s, then of %s: %q", name, folder, r.said)
	}
	r.end()
	if r.failed {
		t.Fatalf("the Denies' puts back: %q", r.said)
	}
	for p, b := range before {
		if after := sddl(t, p); after != b {
			t.Errorf("%s: the list is %s after, and was %s", p, after, b)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "data" {
		t.Errorf("%s read after the Denies: %q, %v, and want %q", file, b, err, "data")
	}
}

// What it costs when this fails: on Windows a test that denies a file, and then the folder that
// holds it, is failed by the second Deny, which cannot open the file to read the list the first
// gave it, though its owner may read that list under any list.
func TestDenyOnWindowsOfAFolderHoldingAFileDeniedFirstPutsBackBoth(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "folder")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "file")
	write(t, file)
	denyInThenOf(t, file, folder, file, folder, file)
}

// What it costs when this fails: on Windows a test that denies a folder, and then the folder that
// holds it, is failed by the second Deny, whose walk cannot list the first, though nothing passes
// on beneath its empty list and its own Deny puts back what it holds.
func TestDenyOnWindowsOfAFolderHoldingAFolderDeniedFirstPutsBackBoth(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "folder")
	inner := filepath.Join(folder, "inner")
	if err := os.MkdirAll(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(inner, "file")
	write(t, file)
	denyInThenOf(t, inner, folder, file, folder, inner, file)
}

// What it costs when this fails: on Windows a Deny of a folder whose empty list fails partway
// through passing it on fails, as it says, but leaves the folder, and each name in it already given
// the list, with the empty list and nothing to put it back, so a test after it cannot open what
// the folder holds.
func TestDenyOnWindowsWhoseSetFailsPartwayPutsBackWhatItRead(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "folder")
	inner := filepath.Join(folder, "inner")
	file := filepath.Join(inner, "file")
	if err := os.MkdirAll(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, file)
	before := map[string]string{}
	for _, p := range []string{folder, inner, file} {
		before[p] = sddl(t, p)
	}
	fail := errors.New("a failure partway")
	err := trusttest.DenySetFailing(folder, fail)
	if !errors.Is(err, fail) || !strings.Contains(err.Error(), "the lists it read are put back") {
		t.Errorf("Deny whose set failed said %v, and want %v and that the lists it read are put back", err, fail)
	}
	for p, b := range before {
		if after := sddl(t, p); after != b {
			t.Errorf("%s: the list is %s after the set failed, and was %s", p, after, b)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "data" {
		t.Errorf("%s read after the set failed: %q, %v, and want %q", file, b, err, "data")
	}
}

// What it costs when this fails: on Windows a test that denies a junction to a folder leaves each
// name in the folder that only inherits its list with the empty list Windows passed on to it, so a
// test after it cannot open what the folder holds.
func TestDenyOnWindowsOfAJunctionPutsBackTheListOfEachNameInTheFolderItNames(t *testing.T) {
	t.Parallel()
	target := filepath.Join(t.TempDir(), "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(target, "file")
	write(t, file)
	at := filepath.Join(t.TempDir(), "junction")
	junction(t, at, target)
	before := map[string]string{target: sddl(t, target), file: sddl(t, file)}
	if !strings.Contains(before[file], "(A;ID;") {
		t.Fatalf("%s: the list is %s, which inherits no entry", file, before[file])
	}
	if r := denyWhile(t, at, func() {}); r.failed {
		t.Fatalf("Deny's put back: %q", r.said)
	}
	for p, b := range before {
		if after := sddl(t, p); after != b {
			t.Errorf("%s, in the folder the junction names: the list is %s after, and was %s", p, after, b)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "data" {
		t.Errorf("%s read after the Deny of the junction: %q, %v, and want %q", file, b, err, "data")
	}
}

// On Windows Deny's skip for a name this account opens still names the cure: a token with
// SeBackupPrivilege enabled opens it, and trusttest.First, in the test package's TestMain, is what
// disables that.
//
// What it costs when this fails: a program whose TestMain leaves First out has every Deny test skip
// on a hosted runner, and the skip's words send its author to the access list, not to First.
func TestDenysSkipOnWindowsNamesFirst(t *testing.T) {
	t.Parallel()
	p, mode := private(t, false)
	other := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := call(t, func(r *recorder) {
		trusttest.DenyBy(r, p, func(string) (*os.File, error) { return os.Open(other) })
	})
	if !r.skipped || !r.says("SeBackupPrivilege") || !r.says("testkit.Before(trusttest.First)") {
		t.Errorf("Deny of a name this account opens still: skipped %v, %q, and want a skip naming SeBackupPrivilege and testkit.Before(trusttest.First)", r.skipped, r.said)
	}
	trusttest.Perm(t, p, mode)
}
