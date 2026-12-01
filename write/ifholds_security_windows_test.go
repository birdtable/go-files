package write

import (
	"crypto/sha256"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Under IfHolds, another program's change to the old file's access list, with KeepMode, or to its
// owner, with KeepOwner, is ErrChanged wherever it lands after the first look: while the temp file
// is written (the step "written"), before the second look, or while the first rename try's look
// hashes the file ("relooked"). The new file, this account's with the owner-only list, would put
// back what the program changed (#464). The old file keeps "old" and the change.
//
// What it costs when this fails: a program that narrows who reaches a file, or hands it to another
// account, while this one rewrites it, has that change undone by a write that answers nil.
func TestIfHoldsRefusesAnOwnerOrAccessListChangedOnceTheFileWasHashed(t *testing.T) {
	t.Parallel()
	list := "D:P(A;;FA;;;SY)(A;;FA;;;" + me(t) + ")" // narrow, as KeepMode needs, and not the file's
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	toList := func(path string) error { return setList(path, list) }
	toAdmins := func(path string) error {
		return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, admins, nil, nil, nil)
	}
	for _, c := range []struct {
		name, at string
		owner    bool // KeepOwner and an owner given to Administrators, or KeepMode and another narrow list
	}{
		{"an access list at the second look", "written", false},
		{"an access list at a try's look", "relooked", false},
		{"an owner at the second look", "written", true},
		{"an owner at a try's look", "relooked", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "app.toml")
			put0(t, path, "old")
			keep, change := KeepMode(), toList
			if c.owner {
				keep, change = KeepOwner(), toAdmins
			}
			changed := 0
			err := File(path, []byte("new"), keep, IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
				if at == c.at {
					if changed++; changed == 1 {
						if err := change(path); err != nil {
							t.Fatalf("the other program's change at %q: %v", c.at, err)
						}
					}
				}
			}))
			if changed == 0 {
				t.Fatalf("the write never reached the step %q", c.at)
			}
			if !errors.Is(err, ErrChanged) {
				t.Errorf("%s: the write answered %v, and want ErrChanged: the change would be undone", c.name, err)
			}
			holds(t, path, "old")
			owner, protected, entries := listOf(t, path)
			if c.owner && owner != admins.String() || !c.owner && (!protected || len(entries) != 2) {
				t.Errorf("%s: the old file lost the other program's change", c.name)
			}
			alone(t, dir, "app.toml")
		})
	}
}

// Under IfHolds and KeepMode, the access list heldBy judges is the one the first look read, which
// every later look holds the file to: an old list granting Users is ErrNoMode though another program
// narrows it while heldBy looks (the step "kept") and would put it back exactly before the second
// look ("written"). The old file keeps "old".
//
// What it costs when this fails: a list narrowed only while heldBy reads it passes, the later looks
// find the first look's list again, and the new file's owner-only list locks Users out with nil
// answered.
func TestIfHoldsJudgesTheAccessListTheFirstLookRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "app.toml")
	put0(t, path, "old")
	narrow := "D:P(A;;FA;;;SY)(A;;FA;;;" + me(t) + ")"
	wide := narrow + "(A;;FR;;;BU)" // Users may read it, which the owner-only list would end
	if err := setList(path, wide); err != nil {
		t.Fatal(err)
	}
	lists := map[string]string{"kept": narrow, "written": wide}
	reached := false
	err := File(path, []byte("new"), KeepMode(), IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
		if list, ok := lists[at]; ok {
			delete(lists, at)
			reached = reached || at == "kept"
			if err := setList(path, list); err != nil {
				t.Fatalf("the other program's list at %q: %v", at, err)
			}
		}
	}))
	if !reached {
		t.Fatal("the write never reached the step \"kept\"")
	}
	if !errors.Is(err, ErrNoMode) {
		t.Errorf("the write answered %v, and want ErrNoMode: the first look's list grants Users", err)
	}
	holds(t, path, "old")
	alone(t, dir, "app.toml")
}

// Under IfHolds and KeepMode, an owner and access list that cannot be written as SDDL is the
// write's error at the first look, never "" taken as nothing to compare. The old file keeps "old".
//
// What it costs when this fails: two failed conversions compare equal, so a list changed between
// them is undone by a write that answers nil.
func TestIfHoldsRefusesAnAccessListItCannotWriteAsSDDL(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "app.toml")
	put0(t, path, "old")
	err := File(path, []byte("new"), KeepMode(), IfHolds(sha256.Sum256([]byte("old"))), noSDDL())
	if err == nil || !strings.Contains(err.Error(), "could not be written as SDDL") {
		t.Errorf("the write answered %v, and want the failed conversion: two of them compare equal", err)
	}
	holds(t, path, "old")
	alone(t, dir, "app.toml")
}
