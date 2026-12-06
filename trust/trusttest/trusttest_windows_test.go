package trusttest_test

import (
	"os"
	"path/filepath"
	"testing"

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
