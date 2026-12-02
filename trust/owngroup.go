package trust

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// OwnGroup is the running account's primary group, with ok true only where the system's records show
// it is that account's alone. It trusts nothing: a program that lets it in says so in Who.Group, as
// func(g uint32) bool { return ok && g == gid }.
//
// On Linux it reads /etc/nsswitch.conf, /etc/passwd, /etc/group and /etc/subgid at each call, for the
// effective user ID, and answers ok only where all of these hold:
//   - nsswitch.conf names files as a source of passwd and of group, and no other source for either, or
//     for initgroups where it names that, and no # on those lines, which glibc since 2.33 reads as a
//     source, not a comment. Any other source can add an account or a member the files do not show:
//     ldap, sss, nis, extrausers and compat, and systemd, whose userdb records and memberships can give
//     the gid an account or a member with no line in the files. A subid line, where it names one, names
//     files alone on the same terms, as a module there gives ranges subgid does not show;
//   - neither file has a line of NIS's, led by + or -, and group has no line led by # with three or more
//     colons, which glibc's initgroups reads as a group, not a comment;
//   - passwd has one line for the user ID, and no other line has its name, or its gid as the primary group;
//   - group has a line for that gid, and every line for it has the account's name (the rule pam_umask's
//     usergroups option uses), no member but the account, and no password in its second field (x, *,
//     one led by !, and none at all are no password);
//   - subgid, where it is, gives no range that holds the gid, whoever the range is given to: newgidmap
//     lets that account map the gid into a user namespace of its own and act there as the group, and
//     shadow can read a range's owner as another account than the one this account's name or uid
//     reads as, so no range over the gid is taken for the account's own. A range over its own gid
//     grants the account nothing it lacks.
//
// A file that cannot be read, a source it cannot judge and a rule not met answer ok false with no error,
// so no group is let in; a subgid that is not there gives no range. A line of passwd that is not seven
// fields, of group not four or of subgid not three, or an id or a number of a range that is not a
// decimal 32-bit number, is an error, never a guess.
//
// Root can give another account the gid in ways those records do not show, and OwnGroup sees only one
// of them: a range in subgid, which it reads. A group password in /etc/gshadow, unreadable to the
// account, lets another in through newgrp; a pam_group rule in /etc/security/group.conf adds the group
// at a login; a sudoers rule lets another account run with -g as the group. OwnGroup sees none of
// these three: each is root's, as every record here is.
//
// ok speaks for this host's records alone. A gid on a file is honoured for whoever carries the number
// where the file is reached, by that place's records: a tree bound into a container from a host where
// the gid has other members, or an NFS export another host mounts, lets in members OwnGroup never read.
//
// Every other system answers none, ok false, and reads nothing: macOS's primary group is staff, which
// every account shares; Windows keeps no group on a name; and on FreeBSD, NetBSD and the other Unix
// systems Path refuses every name.
func OwnGroup() (gid uint32, ok bool, err error) { return ownGroup() }

// OwnGroupContext is OwnGroup, but on Linux nsswitch.conf's passwd and group lines may each name
// systemd once beside files, and where one does it reads systemd's userdb within ctx's deadline: every
// record of the drop-in folders /etc/userdb, /run/userdb, /run/host/userdb, /usr/local/lib/userdb,
// /usr/lib/userdb and /lib/userdb, and of every service under /run/systemd/userdb, judged with the
// records of passwd and group as one union, as trust/docs/userdb.md sets out. A record of any of them
// that gives the gid to another account or member answers ok false, and the account and its group
// must each have a record the system's own lookup returns: a line of the files, the drop-in a lookup
// by id reads first, unmasked, or a service nss-systemd asks.
//
// It answers ok false, with no error, for a ctx with no deadline or one done; for a folder or socket
// any name above which an account but root can change; for a service not in the design's table, an
// error or a reply not read in full by the deadline; for a .group-privileged file of the group that
// cannot be read; and for a record of systemd-machined or systemd-nsresourced of another shape than
// theirs. initgroups and subid still name files alone. It reads what OwnGroup reads, and its other
// answers are OwnGroup's. Every other system answers as OwnGroup does, reading nothing.
func OwnGroupContext(ctx context.Context) (gid uint32, ok bool, err error) {
	if _, ok := ctx.Deadline(); !ok || ctx.Err() != nil {
		return 0, false, nil
	}
	return ownGroupContext(ctx)
}

// spaces are the bytes C's isspace reads as space, which glibc cuts from the start of a line.
const spaces = " \t\n\v\f\r"

// ownGroupOf is OwnGroup's rule for the account uid over the records read gives by their names,
// "nsswitch.conf", "passwd", "group" and "subgid", held on every system. A subgid read answering
// fs.ErrNotExist is no range; any other error of any of the four is ok false. Every line of the three
// files is read, and each id and range checked, before any account is judged, so a malformed record is
// an error wherever the sources are the files alone.
func ownGroupOf(uid uint32, read func(name string) ([]byte, error)) (uint32, bool, error) {
	return ownGroupWith(uid, read, nil)
}

// ownGroupWith is ownGroupOf, but where userdb is not nil, nsswitch.conf's passwd and group lines may
// each name systemd once beside files. Where either does, userdb is given the records of passwd and
// group as a union and answers the union of every userdb source with them, or ok false, and
// judgeUnion judges it in place of primaryAlone. subgid is read as ownGroupOf reads it.
func ownGroupWith(uid uint32, read func(name string) ([]byte, error), userdb func(files union) (union, bool)) (uint32, bool, error) {
	var data [4]string
	for i, name := range []string{"nsswitch.conf", "passwd", "group", "subgid"} {
		b, err := read(name)
		if err != nil && (name != "subgid" || !errors.Is(err, fs.ErrNotExist)) {
			return 0, false, nil
		}
		data[i] = string(b)
	}
	systemd, ok := nssSources(data[0], userdb != nil)
	if !ok {
		return 0, false, nil
	}
	accounts, okP, err := recordsOf(data[1], "passwd", 7, "uid", "gid")
	if err != nil {
		return 0, false, err
	}
	groups, okG, err := recordsOf(data[2], "group", 4, "gid")
	if err != nil {
		return 0, false, err
	}
	ranges, okS, err := rangesOf(data[3])
	if err != nil || !okP || !okG || !okS {
		return 0, false, err
	}
	var gid uint32
	if systemd {
		u, okU := userdb(filesUnion(accounts, groups))
		gid, ok = judgeUnion(uid, u)
		ok = ok && okU
	} else {
		gid, ok = primaryAlone(uid, accounts, groups)
	}
	if !ok || rangeHolds(ranges, gid) {
		return 0, false, nil
	}
	return gid, true, nil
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

// subRange is one line of subgid's gids, count of them from start. The account it is given to is not
// kept, as rangeHolds judges no owner.
type subRange struct {
	start, count uint64
}

// rangesOf is each line of subgid, the ranges of gids root gives an account to map into its own user
// namespace by newgidmap. An empty line is none; every other line is name:start:count, with the two
// numbers decimal and 32-bit, or an error naming the line and, for a number, that field alone. shadow
// reads a number with a leading 0 as octal, so a number of two or more digits led by 0 is an error. ok is
// false, with no error, where data holds a NUL, which a line read by C ends at.
func rangesOf(data string) ([]subRange, bool, error) {
	if strings.IndexByte(data, 0) >= 0 {
		return nil, false, nil
	}
	var out []subRange
	for i, s := range strings.Split(data, "\n") {
		if s == "" {
			continue
		}
		f := strings.Split(s, ":")
		if len(f) != 3 {
			return nil, false, fmt.Errorf("trust: line %d of subgid has %d fields, and wants 3", i+1, len(f))
		}
		var n [2]uint64
		for k, what := range []string{"start", "count"} {
			v, err := strconv.ParseUint(f[1+k], 10, 32)
			if err == nil && len(f[1+k]) > 1 && f[1+k][0] == '0' {
				err = strconv.ErrSyntax // octal to shadow
			}
			if err != nil {
				return nil, false, fmt.Errorf("trust: line %d of subgid has the %s %q, not a decimal 32-bit number", i+1, what, f[1+k])
			}
			n[k] = v
		}
		out = append(out, subRange{start: n[0], count: n[1]})
	}
	return out, true, nil
}

// rangeHolds says a range of subgid holds gid, whoever it is given to: newgidmap lets that account map
// gid into a user namespace of its own and act there as the group. No range is taken for this
// account's own, as shadow can read its owner as another account in three ways: as the caller's
// passwd name, which may be all digits; as a uid in decimal; and from 4.20.0, a name that reads as a
// number, leading zeros and all, as that uid by getpwuid. A range holds start through start+count-1,
// as shadow before 4.20.0 reads it in an unsigned long, so a count of 0 from 0 wraps to every gid
// there, and one from above 0 holds none.
func rangeHolds(ranges []subRange, gid uint32) bool {
	for _, r := range ranges {
		if r.start <= uint64(gid) && uint64(gid) <= r.start+r.count-1 {
			return true
		}
	}
	return false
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

// nssSources says nsswitch.conf, as glibc reads it, has one line for passwd and one for group, and at
// most one for initgroups and one for subid, shadow's source of subgid's ranges, each naming files and
// no other source; but where userdb is true the passwd and group lines may each name systemd once
// beside files, and systemd says one of them does. initgroups and subid name files alone. A line has
// its leading space cut, and its database's name ends at a space or a colon, so a line led by # names
// none and is skipped. A # later on one of the four lines answers not ok: glibc since 2.33 cuts no
// comment there, and reads "files # sss" as the sources files, # and sss, asking sss when # loads
// nothing. A name that is one of the four in another case, one not followed by its colon, or one given
// twice, answers not ok, as does a NUL anywhere.
func nssSources(conf string, userdb bool) (systemd, ok bool) {
	if strings.IndexByte(conf, 0) >= 0 {
		return false, false
	}
	seen := map[string]bool{}
	for s := range strings.SplitSeq(conf, "\n") {
		s = strings.TrimLeft(s, spaces)
		end := strings.IndexAny(s, spaces+":")
		if end < 0 {
			end = len(s)
		}
		db := strings.ToLower(s[:end])
		if db != "passwd" && db != "group" && db != "initgroups" && db != "subid" {
			continue
		}
		if s[:end] != db || end == len(s) || s[end] != ':' || seen[db] || strings.IndexByte(s, '#') >= 0 {
			return false, false
		}
		named, ok := sourcesAlone(s[end+1:], userdb && (db == "passwd" || db == "group"))
		if !ok {
			return false, false
		}
		systemd = systemd || named
		seen[db] = true
	}
	return systemd, seen["passwd"] && seen["group"]
}

// goesOn says each item of action, the bracketed actions before a source, is one rule 1 lets steer:
// SUCCESS's three actions, and each other answer's continue, glibc's default. Its case is glibc's
// own spelling.
func goesOn(action string) bool {
	for item := range strings.FieldsSeq(action) {
		switch item {
		case "SUCCESS=return", "SUCCESS=merge", "SUCCESS=continue", "NOTFOUND=continue", "UNAVAIL=continue", "TRYAGAIN=continue":
		default:
			return false
		}
	}
	return true
}

// sourcesAlone says a database's sources are files alone, or where userdb is true, files and systemd
// at most once, which named says it is. A bracketed action steers between them: after the last
// source any, as [NOTFOUND=return]; before a source only one whose every item goesOn allows, which asks
// the next source for each answer but SUCCESS, so no record of a later source goes unreturned. One
// with no closing bracket, or before any source, answers false.
func sourcesAlone(s string, userdb bool) (named, ok bool) {
	files, action := false, ""
	for {
		s = strings.TrimLeft(s, spaces)
		if s == "" {
			return named, files
		}
		if s[0] == '[' {
			end := strings.IndexByte(s, ']')
			if end < 0 || !files && !named {
				return false, false
			}
			action += " " + s[1:end]
			s = s[end+1:]
			continue
		}
		if !goesOn(action) {
			return false, false
		}
		action = ""
		end := strings.IndexAny(s, spaces+"[")
		if end < 0 {
			end = len(s)
		}
		switch {
		case s[:end] == "files":
			files = true
		case s[:end] == "systemd" && userdb && !named:
			named = true
		default:
			return false, false
		}
		s = s[end:]
	}
}
