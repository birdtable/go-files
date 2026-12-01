package trust

import (
	"os"
	"path/filepath"
	"testing"
)

// What it costs when this fails: on Linux OwnGroup reads records other than the folder's three,
// or reads them for another account than the one asked, and judges a group on what it did not read.
func TestOwnGroupOnLinuxReadsTheThreeRecordsOfItsFolder(t *testing.T) {
	t.Parallel()
	etc := t.TempDir()
	for name, s := range map[string]string{"nsswitch.conf": nsFiles, "passwd": pwUser1, "group": grUser1} {
		if err := os.WriteFile(filepath.Join(etc, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if gid, ok, err := ownGroupAt(etc, 1000); gid != 1000 || !ok || err != nil {
		t.Errorf("uid 1000: %d, %t, %v, and want 1000, true, nil", gid, ok, err)
	}
	if gid, ok, err := ownGroupAt(etc, 0); gid != 0 || ok || err != nil {
		t.Errorf("uid 0, whose group root has no line of its own name: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
	if err := os.Remove(filepath.Join(etc, "group")); err != nil {
		t.Fatal(err)
	}
	if gid, ok, err := ownGroupAt(etc, 1000); gid != 0 || ok || err != nil {
		t.Errorf("no group file: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
}

// What it costs when this fails: OwnGroup on this machine answers an error or a gid other than
// the account's own, and a program that lets it in on a host with user-private groups lets in
// another, or refuses every checkout.
func TestOwnGroupOnThisMachineIsTheEffectiveGroupOrNone(t *testing.T) {
	t.Parallel()
	gid, ok, err := OwnGroup()
	if err != nil || (ok && gid != uint32(os.Getegid())) || (!ok && gid != 0) {
		t.Errorf("OwnGroup: %d, %t, %v, and want the effective gid %d with ok, or 0 without", gid, ok, err, os.Getegid())
	}
}
