package trust

import (
	"io/fs"
	"strings"
	"testing"
)

// records is what ownGroupOf's read gives: each name's contents, and fs.ErrNotExist for a name left
// out, as a host with no subgid answers.
func records(files map[string]string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		s, ok := files[name]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(s), nil
	}
}

const (
	nsFiles = "passwd: files\ngroup: files\nshadow: files\nhosts: files dns\n"
	pwUser1 = "root:x:0:0:root:/root:/bin/sh\nuser1:x:1000:1000::/home/user1:/bin/sh\n"
	grUser1 = "root:x:0:\nuser1:x:1000:\n"
)

// What it costs when this fails: a program that lets the account's own group write what it runs
// lets in a group another account is in, by a member, a primary gid, a name or a password, or one
// whose accounts come from a source the files do not show, and that account changes what it runs.
func TestOwnGroupIsThePrimaryGroupOnlyWhereTheFilesShowItIsTheAccountsAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		ns, pw, gr string
		gid        uint32
		ok         bool
	}{
		{"the ticket's own", nsFiles, pwUser1, grUser1, 1000, true},
		{"the account listed as its own group's member", nsFiles, pwUser1, "user1:x:1000:user1\n", 1000, true},
		{"a locked group password", nsFiles, pwUser1, "user1:!:1000:\n", 1000, true},
		{"a locked group password with a hash", nsFiles, pwUser1, "user1:!$6$ab$cd:1000:\n", 1000, true},
		{"a star for the group password", nsFiles, pwUser1, "user1:*:1000:\n", 1000, true},
		{"no group password", nsFiles, pwUser1, "user1::1000:\n", 1000, true},
		{"comments, blank lines and leading space", nsFiles, "# accounts\n\n  " + pwUser1, "\t# groups\n" + grUser1 + "\n", 1000, true},
		{"a group comment of two colons", nsFiles, pwUser1, "# name:password:gid\n" + grUser1, 1000, true},
		{"an action after files, and initgroups named", "passwd: files [NOTFOUND=return]\ngroup: files\ninitgroups: files\n", pwUser1, grUser1, 1000, true},
		{"a line commented out, and a comment on another database's line", "# passwd: ldap\npasswd: files\ngroup: files\nhosts: files # dns\n", pwUser1, grUser1, 1000, true},

		{"a second member", nsFiles, pwUser1, "user1:x:1000:user2\n", 0, false},
		{"a second member after the account", nsFiles, pwUser1, "user1:x:1000:user1,user2\n", 0, false},
		{"a second line for the gid with another member", nsFiles, pwUser1, grUser1 + "user1:x:1000:user2\n", 0, false},
		{"a second line for the gid named otherwise", nsFiles, pwUser1, grUser1 + "users:x:1000:\n", 0, false},
		{"another account's primary group", nsFiles, pwUser1 + "user2:x:1001:1000::/home/user2:/bin/sh\n", grUser1, 0, false},
		{"another account of the same name", nsFiles, pwUser1 + "user1:x:1001:1001::/home/user2:/bin/sh\n", grUser1, 0, false},
		{"a second line for the uid", nsFiles, pwUser1 + "other:x:1000:1002::/:/bin/sh\n", grUser1 + "other:x:1002:\n", 0, false},
		{"a group not named for the account", nsFiles, pwUser1, "staff:x:1000:\n", 0, false},
		{"no group line for the gid", nsFiles, pwUser1, "root:x:0:\n", 0, false},
		{"a uid with no passwd line", nsFiles, "root:x:0:0:root:/root:/bin/sh\n", grUser1, 0, false},
		{"an account with no name", nsFiles, ":x:1000:1000::/:/bin/sh\n", ":x:1000:\n", 0, false},
		{"a group password", nsFiles, pwUser1, "user1:$6$ab$cd:1000:\n", 0, false},
		{"a NIS line in passwd", nsFiles, pwUser1 + "+::::::\n", grUser1, 0, false},
		{"a NIS line in group", nsFiles, pwUser1, grUser1 + "+:::\n", 0, false},
		{"a NIS exclusion", nsFiles, "-user2:::::: \n" + pwUser1, grUser1, 0, false},
		{"a NUL in passwd", nsFiles, pwUser1 + "user2\x00:x:1001:1001::/:/bin/sh\n", grUser1, 0, false},
		{"a NUL in group", nsFiles, pwUser1, "user1:x:1000:\x00user2\n", 0, false},
		{"a commented group line for the gid with a member", nsFiles, pwUser1 + "user2:x:1001:1001::/home/user2:/bin/sh\n", grUser1 + "user2:x:1001:\n  #user1:x:1000:user2\n", 0, false},
		{"a commented-out group of another gid", nsFiles, pwUser1, grUser1 + "#staff:x:50:\n", 0, false},

		{"ldap for passwd", "passwd: files ldap\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"sss for group", "passwd: files\ngroup: files sss\n", pwUser1, grUser1, 0, false},
		{"nis for group", "passwd: files\ngroup: nis files\n", pwUser1, grUser1, 0, false},
		{"extrausers", "passwd: files extrausers\ngroup: files extrausers\n", pwUser1, grUser1, 0, false},
		{"compat", "passwd: compat\ngroup: compat\n", pwUser1, grUser1, 0, false},
		{"sss for initgroups", "passwd: files\ngroup: files\ninitgroups: files sss\n", pwUser1, grUser1, 0, false},
		{"systemd alone", "passwd: systemd\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"systemd beside files for passwd", "passwd: files systemd\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"systemd beside files for group", "passwd: files\ngroup: files [SUCCESS=merge] systemd\n", pwUser1, grUser1, 0, false},
		{"systemd for initgroups", "passwd: files\ngroup: files\ninitgroups: files systemd\n", pwUser1, grUser1, 0, false},
		{"no passwd line", "group: files\n", pwUser1, grUser1, 0, false},
		{"no group line", "passwd: files\n", pwUser1, grUser1, 0, false},
		{"a group line commented out", "passwd: files\n#group: files\n", pwUser1, grUser1, 0, false},
		{"a comment after passwd's sources", "passwd: files # ldap\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"a # among group's sources", "passwd: files\ngroup: files #sss\n", pwUser1, grUser1, 0, false},
		{"a comment after initgroups' sources", "passwd: files\ngroup: files\ninitgroups: files # sss\n", pwUser1, grUser1, 0, false},
		{"a group line given twice", "passwd: files\ngroup: files\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"a database named in capitals", "passwd: files\nGROUP: files\n", pwUser1, grUser1, 0, false},
		{"a space before the colon", "passwd : files\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"no colon", "passwd files\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"no source", "passwd:\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"an action before any source", "passwd: [NOTFOUND=return] files\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"an action not closed", "passwd: files [NOTFOUND=return\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"a NUL in nsswitch.conf", "passwd: files\x00 ldap\ngroup: files\n", pwUser1, grUser1, 0, false},
		{"files for subid", nsFiles + "subid: files\n", pwUser1, grUser1, 1000, true},
		{"sss for subid", nsFiles + "subid: sss\n", pwUser1, grUser1, 0, false},
		{"files and a module for subid", nsFiles + "subid: files sss\n", pwUser1, grUser1, 0, false},
		{"a comment after subid's source", nsFiles + "subid: files # sss\n", pwUser1, grUser1, 0, false},
	} {
		gid, ok, err := ownGroupOf(1000, records(map[string]string{"nsswitch.conf": c.ns, "passwd": c.pw, "group": c.gr}))
		if gid != c.gid || ok != c.ok || err != nil {
			t.Errorf("%s: %d, %t, %v, and want %d, %t, nil", c.name, gid, ok, err, c.gid, c.ok)
		}
	}
}

// What it costs when this fails: a file that cannot be read is taken as one with no line against
// the account, and its group is let in on records nobody read.
func TestOwnGroupIsNotOkWhereAFileCannotBeRead(t *testing.T) {
	t.Parallel()
	all := map[string]string{"nsswitch.conf": nsFiles, "passwd": pwUser1, "group": grUser1}
	for name := range all {
		// A read cut short gives what it read with its error: here every line, so only the error
		// stands between the records and ok, as a read that stopped before a second member would.
		read := func(n string) ([]byte, error) {
			if n == name {
				return []byte(all[n]), fs.ErrPermission
			}
			return []byte(all[n]), nil
		}
		if gid, ok, err := ownGroupOf(1000, read); gid != 0 || ok || err != nil {
			t.Errorf("%s unreadable: %d, %t, %v, and want 0, false, nil", name, gid, ok, err)
		}
	}
}

// What it costs when this fails: a record the parser cannot read is guessed at, a gid cut to 32
// bits or a short line read as the account's, or its error prints a password beside the field.
func TestOwnGroupRefusesAMalformedRecordWithAnErrorNamingTheLineAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, pw, gr, want string }{
		{"a gid of 10x0", pwUser1, "user1:x:10x0:\n", `line 1 of group has the gid "10x0"`},
		{"a gid past 32 bits", pwUser1, "user1:x:4294967296:\n", `line 1 of group has the gid "4294967296"`},
		{"a negative uid", "user2:x:-1:1001::/:/bin/sh\n" + pwUser1, grUser1, `line 1 of passwd has the uid "-1"`},
		{"a primary gid with a space", "user1:x:1000: 1000::/home/user1:/bin/sh\n", grUser1, `line 1 of passwd has the gid " 1000"`},
		{"a short passwd line", pwUser1 + "user2:secret:1001:1001\n", grUser1, "line 3 of passwd has 4 fields, and wants 7"},
		{"a long group line", pwUser1, "user1:secret:1000::extra\n", "line 1 of group has 5 fields, and wants 4"},
		{"an error after a line of another account", "user2:x:1001:1001::/:/bin/sh\n" + pwUser1, grUser1 + "user2:x:1O01:\n", `line 3 of group has the gid "1O01"`},
	} {
		gid, ok, err := ownGroupOf(1000, records(map[string]string{"nsswitch.conf": nsFiles, "passwd": c.pw, "group": c.gr}))
		if err == nil || ok || gid != 0 || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %d, %t, %v, and want 0, false and an error saying %s", c.name, gid, ok, err, c.want)
		}
	}
	// A source the files do not show is judged first: its records are not the files', so no error.
	ldap := records(map[string]string{"nsswitch.conf": "passwd: files ldap\ngroup: files\n", "passwd": pwUser1, "group": "user1:x:10x0:\n"})
	if gid, ok, err := ownGroupOf(1000, ldap); gid != 0 || ok || err != nil {
		t.Errorf("a malformed group under ldap: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
}
