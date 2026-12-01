package trust

import (
	"os"
	"path/filepath"
	"strings"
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
	// The records give root gid 0 and a group root of no member, so its group is its own alone:
	// a read for another account than the one asked answers 1000, or none.
	if gid, ok, err := ownGroupAt(etc, 0); gid != 0 || !ok || err != nil {
		t.Errorf("uid 0, whose group root is its own alone: %d, %t, %v, and want 0, true, nil", gid, ok, err)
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

// What it costs when this fails: root gives another account a subgid range that holds the gid, under
// its name or under an owner string shadow reads as it, that account maps the gid into a user
// namespace of its own by newgidmap, and writes as the group what a program that lets its own group
// in runs.
func TestOwnGroupOnLinuxIsNotOkWhereAnySubgidRangeHoldsTheGid(t *testing.T) {
	t.Parallel()
	pw := pwUser1 + "user2:x:1001:1001::/home/user2:/bin/sh\n"
	gr := grUser1 + "user2:x:1001:\n"
	for _, c := range []struct {
		name, subgid string
		gid          uint32
		ok           bool
	}{
		{"another account's range by name", "user2:1000:1\n", 0, false},
		{"another account's range by uid", "1001:999:2\n", 0, false},
		{"another account's range among others", "user1:100000:65536\nuser2:165536:65536\nuser3:500:1000\n", 0, false},
		{"ranges ending one below the gid and starting one above it", "user2:900:100\nuser2:1001:65536\n", 1000, true},
		{"the account's own range by name, which shadow may read as another's", "user1:1000:1\n", 0, false},
		{"the account's own range by uid, which shadow may read as another's", "1000:990:20\n", 0, false},
		{"a range of no gids at the gid", "user2:1000:0\n", 1000, true},
		{"the ranges useradd writes", "user1:100000:65536\nuser2:165536:65536\n", 1000, true},
		{"a NUL in subgid", "user2:\x00100000:65536\n", 0, false},
		{"another account's range of no gids from 0, every gid to shadow before 4.20.0", "user2:0:0\n", 0, false},
	} {
		etc := etcOf(t, pw, gr)
		if err := os.WriteFile(filepath.Join(etc, "subgid"), []byte(c.subgid), 0o600); err != nil {
			t.Fatal(err)
		}
		if gid, ok, err := ownGroupAt(etc, 1000); gid != c.gid || ok != c.ok || err != nil {
			t.Errorf("%s: %d, %t, %v, and want %d, %t, nil", c.name, gid, ok, err, c.gid, c.ok)
		}
	}

	// An account named 1000, uid 1001: to newgidmap the range 1000:990:20 is its own by name, and
	// from shadow 4.20.0 user1's ranges are its own too, as 1000 reads as uid 1000. It maps gid 1000.
	etc := etcOf(t, pwUser1+"1000:x:1001:1001::/home/n:/bin/sh\n", grUser1+"1000:x:1001:\n")
	if err := os.WriteFile(filepath.Join(etc, "subgid"), []byte("user1:1000:1\n1000:990:20\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if gid, ok, err := ownGroupAt(etc, 1000); gid != 0 || ok || err != nil {
		t.Errorf("an account named by the uid, given a range over the gid: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}

	// A subgid that cannot be read is no proof of no range: here a folder, which no account can read.
	etc = etcOf(t, pw, gr)
	if err := os.Mkdir(filepath.Join(etc, "subgid"), 0o700); err != nil {
		t.Fatal(err)
	}
	if gid, ok, err := ownGroupAt(etc, 1000); gid != 0 || ok || err != nil {
		t.Errorf("subgid unreadable: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}

	for _, c := range []struct{ name, subgid, want string }{
		{"a line of two fields", "user2:1000\n", "line 1 of subgid has 2 fields, and wants 3"},
		{"a start of 10x0", "user1:100000:65536\nuser2:10x0:1\n", `line 2 of subgid has the start "10x0"`},
		{"a count past 32 bits", "user2:100000:4294967296\n", `line 1 of subgid has the count "4294967296"`},
		{"a start of 01750, gid 1000 to shadow", "user2:01750:1\n", `line 1 of subgid has the start "01750"`},
		{"a count of 010", "user2:100000:010\n", `line 1 of subgid has the count "010"`},
	} {
		etc := etcOf(t, pw, gr)
		if err := os.WriteFile(filepath.Join(etc, "subgid"), []byte(c.subgid), 0o600); err != nil {
			t.Fatal(err)
		}
		gid, ok, err := ownGroupAt(etc, 1000)
		if err == nil || ok || gid != 0 || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %d, %t, %v, and want 0, false and an error saying %s", c.name, gid, ok, err, c.want)
		}
	}
}

// etcOf is a folder holding nsswitch.conf of files alone, and the passwd and group given.
func etcOf(t *testing.T, pw, gr string) string {
	t.Helper()
	etc := t.TempDir()
	for name, s := range map[string]string{"nsswitch.conf": nsFiles, "passwd": pw, "group": gr} {
		if err := os.WriteFile(filepath.Join(etc, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return etc
}
