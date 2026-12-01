package trust

import (
	"fmt"
	"strconv"
	"strings"
)

// OwnGroup is the running account's primary group, with ok true only where the system's records show
// it is that account's alone. It trusts nothing: a program that lets it in says so in Who.Group, as
// func(g uint32) bool { return ok && g == gid }.
//
// On Linux it reads /etc/nsswitch.conf, /etc/passwd and /etc/group at each call, for the effective user
// ID, and answers ok only where all of these hold:
//   - nsswitch.conf names files as a source of passwd and of group, and no other source for either, or
//     for initgroups where it names that, and no # on those lines, which glibc since 2.33 reads as a
//     source, not a comment. Any other source can add an account or a member the files do not show:
//     ldap, sss, nis, extrausers and compat, and systemd, whose userdb records and memberships can give
//     the gid an account or a member with no line in the files;
//   - neither file has a line of NIS's, led by + or -, and group has no line led by # with three or more
//     colons, which glibc's initgroups reads as a group, not a comment;
//   - passwd has one line for the user ID, and no other line has its name, or its gid as the primary group;
//   - group has a line for that gid, and every line for it has the account's name (the rule pam_umask's
//     usergroups option uses), no member but the account, and no password in its second field (x, *,
//     one led by !, and none at all are no password).
//
// A file that cannot be read, a source it cannot judge and a rule not met answer ok false with no error,
// so no group is let in. A line of passwd that is not seven fields or of group not four, or a uid or gid
// that is not a decimal 32-bit number, is an error, never a guess. A group password in /etc/gshadow,
// root's to set and unreadable to the account, can let another account in through newgrp, and OwnGroup
// does not see it.
//
// ok speaks for this host's records alone. A gid on a file is honoured for whoever carries the number
// where the file is reached, by that place's records: a tree bound into a container from a host where
// the gid has other members, or an NFS export another host mounts, lets in members OwnGroup never read.
//
// Every other system answers none, ok false, and reads nothing: macOS's primary group is staff, which
// every account shares; Windows keeps no group on a name; and on FreeBSD, NetBSD and the other Unix
// systems Path refuses every name.
func OwnGroup() (gid uint32, ok bool, err error) { return ownGroup() }

// spaces are the bytes C's isspace reads as space, which glibc cuts from the start of a line.
const spaces = " \t\n\v\f\r"

// ownGroupOf is OwnGroup's rule for the account uid over the records read gives by their names,
// "nsswitch.conf", "passwd" and "group", held on every system. Every line of both files is read, and
// each uid and gid checked, before any account is judged, so a malformed record is an error wherever
// the sources are the files alone.
func ownGroupOf(uid uint32, read func(name string) ([]byte, error)) (uint32, bool, error) {
	var data [3]string
	for i, name := range []string{"nsswitch.conf", "passwd", "group"} {
		b, err := read(name)
		if err != nil {
			return 0, false, nil
		}
		data[i] = string(b)
	}
	if !filesAlone(data[0]) {
		return 0, false, nil
	}
	accounts, okP, err := recordsOf(data[1], "passwd", 7, "uid", "gid")
	if err != nil {
		return 0, false, err
	}
	groups, okG, err := recordsOf(data[2], "group", 4, "gid")
	if err != nil || !okP || !okG {
		return 0, false, err
	}
	gid, ok := primaryAlone(uid, accounts, groups)
	return gid, ok, nil
}

// primaryAlone is the account uid's primary gid, ok only where the records show the group is its alone.
func primaryAlone(uid uint32, accounts, groups []record) (uint32, bool) {
	me := -1
	for i, a := range accounts {
		if a.id[0] == uid {
			if me >= 0 {
				return 0, false // two lines for one uid: which name is the account's is not the files' to say
			}
			me = i
		}
	}
	if me < 0 || accounts[me].field[0] == "" {
		return 0, false
	}
	name, gid := accounts[me].field[0], accounts[me].id[1]
	for i, a := range accounts {
		// Another account of the same name is given, at its login, every group that lists the name.
		if i != me && (a.id[1] == gid || a.field[0] == name) {
			return 0, false
		}
	}
	named := false
	for _, g := range groups {
		if g.id[0] == gid {
			if !alone(g.field, name) {
				return 0, false
			}
			named = true
		}
	}
	if !named {
		return 0, false
	}
	return gid, true
}

// record is one line of passwd or group: its fields, and the ids from its third field on.
type record struct {
	field []string
	id    []uint32
}

// recordsOf is each line of data glibc's files source reads as a record of the file named file, split
// at each colon into want fields, with the fields from the third on named by ids read as decimal 32-bit
// numbers: a line has its leading space cut, and an empty line or one led by # is none. ok is false,
// with no error, where a line is NIS's, led by + or -, or data holds a NUL, which a line read by C ends
// at. In group it is false too where a line led by # holds three or more colons: glibc's initgroups,
// which gives a login its groups, skips no comment, and reads such a line as a group whose members
// get its gid. A line of other than want fields, or an id that is no such number, is an error naming
// the line and, for an id, that field alone, so a password beside it is never printed.
func recordsOf(data, file string, want int, ids ...string) ([]record, bool, error) {
	if strings.IndexByte(data, 0) >= 0 {
		return nil, false, nil
	}
	var out []record
	refused := false
	for i, s := range strings.Split(data, "\n") {
		s = strings.TrimLeft(s, spaces)
		switch {
		case s == "":
			continue
		case s[0] == '#':
			refused = refused || (file == "group" && strings.Count(s, ":") >= 3)
			continue
		case s[0] == '+' || s[0] == '-':
			refused = true
			continue
		}
		r := record{field: strings.Split(s, ":")}
		if len(r.field) != want {
			return nil, false, fmt.Errorf("trust: line %d of %s has %d fields, and wants %d", i+1, file, len(r.field), want)
		}
		for k, what := range ids {
			n, err := strconv.ParseUint(r.field[2+k], 10, 32)
			if err != nil {
				return nil, false, fmt.Errorf("trust: line %d of %s has the %s %q, not a decimal 32-bit number", i+1, file, what, r.field[2+k])
			}
			r.id = append(r.id, uint32(n))
		}
		out = append(out, r)
	}
	return out, !refused, nil
}

// alone says a group's fields have the account's name, no password (x, gshadow's; *; one led by !,
// locked; or none) and no member but the account.
func alone(g []string, name string) bool {
	if g[0] != name || g[1] != "" && g[1] != "x" && g[1] != "*" && !strings.HasPrefix(g[1], "!") {
		return false
	}
	for m := range strings.SplitSeq(g[3], ",") {
		if m != name && g[3] != "" {
			return false
		}
	}
	return true
}

// filesAlone says nsswitch.conf, as glibc reads it, has one line for passwd and one for group, and at
// most one for initgroups, each naming files and no other source. A line has its leading
// space cut, and its database's name ends at a space or a colon, so a line led by # names none and is
// skipped. A # later on one of the three lines answers false: glibc since 2.33 cuts no comment there, and
// reads "files # sss" as the sources files, # and sss, asking sss when # loads nothing. A name that is
// one of the three in another case, one not followed by its colon, or one given twice, answers false, as
// does a NUL anywhere.
func filesAlone(conf string) bool {
	if strings.IndexByte(conf, 0) >= 0 {
		return false
	}
	seen := map[string]bool{}
	for s := range strings.SplitSeq(conf, "\n") {
		s = strings.TrimLeft(s, spaces)
		end := strings.IndexAny(s, spaces+":")
		if end < 0 {
			end = len(s)
		}
		db := strings.ToLower(s[:end])
		if db != "passwd" && db != "group" && db != "initgroups" {
			continue
		}
		if s[:end] != db || end == len(s) || s[end] != ':' || seen[db] || strings.IndexByte(s, '#') >= 0 || !sourcesAlone(s[end+1:]) {
			return false
		}
		seen[db] = true
	}
	return seen["passwd"] && seen["group"]
}

// sourcesAlone says a database's sources are files alone. A bracketed action, as [NOTFOUND=return], only
// steers between them; one with no closing bracket, or before any source, answers false.
func sourcesAlone(s string) bool {
	files := false
	for {
		s = strings.TrimLeft(s, spaces)
		if s == "" {
			return files
		}
		if s[0] == '[' {
			end := strings.IndexByte(s, ']')
			if end < 0 || !files {
				return false
			}
			s = s[end+1:]
			continue
		}
		end := strings.IndexAny(s, spaces+"[")
		if end < 0 {
			end = len(s)
		}
		if s[:end] != "files" {
			return false
		}
		files = true
		s = s[end:]
	}
}
