//go:build windows

package confine

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// heldMake is one of the makes of an owner-only folder. at is the path of the folder it makes in
// dir; make makes it, calling reached at each step, and answers the look of the root it answers,
// read by handle, or nil where it answers none.
type heldMake struct {
	name string
	at   func(dir string) string
	make func(t *testing.T, dir string, reached func(step string)) (os.FileInfo, error)
}

// freshFixed is the random part MkdirFresh is given in these rows, so its folder's name is known.
func freshFixed() string { return strings.Repeat("0", 2*freshBytes) }

// heldMakes are the owner-only makes: Mkdir, which MkdirPrivate is at 0o700; MkdirFresh, its random
// part fixed; and CopyTree's make of a folder it copies, made beneath dst, into which the file f
// is then copied.
func heldMakes() []heldMake {
	return []heldMake{
		{"Mkdir", func(dir string) string { return filepath.Join(dir, "made") },
			func(t *testing.T, dir string, reached func(string)) (os.FileInfo, error) {
				t.Helper()
				r, err := mkdirAs(rootAt(t, dir), "made", 0o700, ownerOnly, reached, false)
				return answeredLook(t, r, err)
			}},
		{"MkdirFresh", func(dir string) string { return filepath.Join(dir, "made"+freshFixed()) },
			func(t *testing.T, dir string, reached func(string)) (os.FileInfo, error) {
				t.Helper()
				r, _, err := mkdirFresh(rootAt(t, dir), "made", freshFixed, reached, false)
				return answeredLook(t, r, err)
			}},
		{"CopyTree", func(dir string) string { return filepath.Join(dir, "dst", "made") },
			func(t *testing.T, dir string, reached func(string)) (os.FileInfo, error) {
				t.Helper()
				src := filepath.Join(dir, "src")
				if err := os.MkdirAll(filepath.Join(src, "made"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(src, "made", "f"), []byte("f"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(dir, "dst"), 0o700); err != nil {
					t.Fatal(err)
				}
				return nil, copyTree(rootAt(t, filepath.Join(dir, "dst")), rootAt(t, src), reached)
			}},
	}
}

// answeredLook is the look of r, read through a handle on it, and closes r; err, the make's, is
// answered as it is.
func answeredLook(t *testing.T, r *os.Root, err error) (os.FileInfo, error) {
	t.Helper()
	if err != nil {
		return nil, err
	}
	f, err := r.Open(".")
	if err != nil {
		t.Fatal(errors.Join(err, r.Close()))
	}
	look, err := f.Stat()
	if err := errors.Join(err, f.Close(), r.Close()); err != nil {
		t.Fatal(err)
	}
	return look, nil
}

// Each make of an owner-only folder on Windows (Mkdir and MkdirPrivate, MkdirFresh, and CopyTree's
// make of a folder it copies) holds the folder it made at its name while it judges it, so a decoy
// renamed in at the name between the make and the judgement is never answered or copied into.
// Two decoys: an empty folder of this account made under a folder handing BUILTIN\Users every
// right by inheritance, as #348's row, and an empty folder of this account with the owner-only
// list Mkdir gives, which no read of owner and list tells apart from the one made. With a handle
// kept on the decoy, its list is rewritten to grant BUILTIN\Users once the call is over, and the
// folder at the name keeps the owner-only list. Nor can either decoy be renamed over the name by
// POSIX semantics, which need no remove first (winapi.RenamePOSIX), as #348's row: that rename
// replaces only a name whose every open handle shares delete, and the make's does not.
//
// What it costs when this fails: an account that may rename in the folder above swaps in a folder
// of this account's, the make answers it or copies into it, and who reaches what is put there is
// that account's say, by the handle it kept.
func TestOwnerOnlyMakesNeverAnswerADecoyRenamedIn(t *testing.T) {
	t.Parallel()
	u, err := windows.GetCurrentThreadEffectiveToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	me := u.User.Sid.String()
	decoys := map[string]func(t *testing.T, elsewhere string){
		"an inherited decoy": func(t *testing.T, elsewhere string) {
			t.Helper()
			setList(t, elsewhere, "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;"+me+")(A;OICI;FA;;;"+usersSID+")",
				windows.PROTECTED_DACL_SECURITY_INFORMATION)
			if err := os.Mkdir(filepath.Join(elsewhere, "decoy"), 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"an owner-only decoy": func(t *testing.T, elsewhere string) {
			t.Helper()
			r, err := Mkdir(rootAt(t, elsewhere), "decoy", 0o700)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}
		},
	}
	for _, m := range heldMakes() {
		for decoyName, plant := range decoys {
			for _, row := range []struct {
				how         string
				kept, posix bool
			}{
				{"", false, false},
				{" with a handle kept on it", true, false},
				{" renamed over the name by POSIX semantics", false, true},
			} {
				t.Run(m.name+", "+decoyName+row.how, func(t *testing.T) {
					t.Parallel()
					heldRow(t, m, plant, row.kept, row.posix)
				})
			}
		}
	}
}

// heldRow is one row of TestOwnerOnlyMakesNeverAnswerADecoyRenamedIn: m's make in a fresh folder,
// with the decoy plant makes renamed in at the name at the step after the make, and a handle kept
// on it where kept, or renamed over the name by POSIX semantics, with no remove first, where posix.
func heldRow(t *testing.T, m heldMake, plant func(t *testing.T, elsewhere string), kept, posix bool) {
	t.Helper()
	dir := t.TempDir()
	elsewhere := filepath.Join(dir, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	plant(t, elsewhere)
	decoy := filepath.Join(elsewhere, "decoy")
	decoyLook := lookByHandle(t, decoy)
	made := m.at(dir)
	var h windows.Handle
	var madeLook os.FileInfo
	var removed error
	done := false
	answered, err := m.make(t, dir, func(step string) {
		if step != stepMadeFolder || done {
			return
		}
		done = true
		madeLook = lookByHandle(t, made)
		if kept {
			h = keptOn(t, decoy)
		}
		if posix {
			removed = renameOver(t, decoy, filepath.Dir(made), filepath.Base(made))
			return
		}
		if removed = os.Remove(made); removed != nil {
			return
		}
		if err := os.Rename(decoy, made); err != nil {
			t.Fatalf("rename the decoy in at the name: %v", err)
		}
	})
	if !done {
		t.Fatal("the make never reached the step after a folder is made")
	}
	if !heldAtName(removed) {
		t.Errorf("the folder made, removed or replaced while it was judged: %v, and want a sharing violation: it is held at its name", removed)
	}
	if kept {
		listByHandle(t, h, "D:(A;OICI;FA;;;"+usersSID+")")
	}
	if err != nil {
		t.Fatalf("the make: %v, and want the folder it made answered", err)
	}
	atName := lookByHandle(t, made)
	if os.SameFile(atName, decoyLook) {
		t.Errorf("the folder at the name is the decoy renamed in, and want the folder made")
	}
	if !os.SameFile(atName, madeLook) {
		t.Errorf("the folder at the name is not the one made")
	}
	if answered != nil && !os.SameFile(answered, madeLook) {
		t.Errorf("the make answered a folder that is not the one it made")
	}
	if m.name == "CopyTree" {
		if names := namesIn(made); !slices.Equal(names, []string{"f"}) {
			t.Errorf("the folder made holds %q, and want the copied f", names)
		}
	}
	_, protected, entries := listAt(t, made)
	if !protected || slices.ContainsFunc(entries, func(e entry) bool { return e.who == usersSID }) {
		t.Errorf("the folder at the name is protected %v, with the list %+v, and want the owner-only list, which grants BUILTIN\\Users nothing", protected, entries)
	}
}
