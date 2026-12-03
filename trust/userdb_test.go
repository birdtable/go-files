package trust

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// usr and grp are a user and a group record, written short for a row.
func usr(name string, uid, gid uint32, seen bool, memberOf ...string) userRec {
	return userRec{names: []string{name}, uid: uid, gid: gid, seen: seen, memberOf: memberOf}
}

func grp(name string, gid uint32, seen bool, members ...string) groupRec {
	return groupRec{names: []string{name}, gid: gid, seen: seen, members: members}
}

// thisMachine is the machine id a row's record is read on, and noMachine a host with none.
func thisMachine() (string, bool) { return strings.Repeat("ab", 16), true }
func noMachine() (string, bool)   { return "", false }

// What it costs when this fails: a record of userdb that gives the account's group to another account
// or member is passed over, or a group only a masked drop-in, a drop-in named by name or userdbd's own
// services show is taken as the account's, and a program that lets that group in lets in another.
func TestUserdbsRuleOverTheUnionNeedsASeenRecordAndRefusesOnAnyRecord(t *testing.T) {
	t.Parallel()
	me, mine := usr("user1", 1000, 1000, true), grp("user1", 1000, true)
	alias := me
	alias.names = []string{"user1", "u1"}
	aliased := usr("user2", 1001, 1001, false)
	aliased.names = append(aliased.names, "user1")
	groupAlias := mine
	groupAlias.names = []string{"user1", "g1"}
	password, incomplete := mine, mine
	password.password, incomplete.incomplete = true, true
	realm, groupRealm := me, mine
	realm.realms, groupRealm.realms = []string{"corp"}, []string{"corp"}
	for _, c := range []struct {
		name string
		u    union
		gid  uint32
		ok   bool
	}{
		{"the account and its group, each seen", union{users: []userRec{me}, groups: []groupRec{mine}}, 1000, true},
		{"the account in no record the system's lookup returns", union{users: []userRec{usr("user1", 1000, 1000, false)}, groups: []groupRec{mine}}, 0, false},
		{"the group only where no lookup by gid finds it", union{users: []userRec{me}, groups: []groupRec{grp("user1", 1000, false)}}, 0, false},
		{"no record of the uid", union{groups: []groupRec{mine}}, 0, false},
		{"no group of the gid", union{users: []userRec{me}}, 0, false},
		{"two records of the account that agree, one seen", union{users: []userRec{me, usr("user1", 1000, 1000, false)}, groups: []groupRec{mine, grp("user1", 1000, false)}}, 1000, true},
		{"a second record of the uid under another name", union{users: []userRec{me, usr("user9", 1000, 1000, false)}, groups: []groupRec{mine}}, 0, false},
		{"a second record of the uid with another gid", union{users: []userRec{me, usr("user1", 1000, 1009, false)}, groups: []groupRec{mine}}, 0, false},
		{"the account with an alias", union{users: []userRec{alias}, groups: []groupRec{mine}}, 0, false},
		{"another account of the gid, seen nowhere", union{users: []userRec{me, usr("user2", 1001, 1000, false)}, groups: []groupRec{mine}}, 0, false},
		{"another account of the name", union{users: []userRec{me, usr("user1", 1001, 1001, false)}, groups: []groupRec{mine}}, 0, false},
		{"another account aliased as the name", union{users: []userRec{me, aliased}, groups: []groupRec{mine}}, 0, false},
		{"another account whose memberOf names the group", union{users: []userRec{me, usr("user2", 1001, 1001, false, "user1")}, groups: []groupRec{mine}}, 0, false},
		{"the account's own memberOf naming its group", union{users: []userRec{usr("user1", 1000, 1000, true, "user1", "wheel")}, groups: []groupRec{mine}}, 1000, true},
		{"an unrelated account", union{users: []userRec{me, usr("user2", 1001, 1001, false, "wheel")}, groups: []groupRec{mine}}, 1000, true},
		{"a group of the gid under another name", union{users: []userRec{me}, groups: []groupRec{mine, grp("staff", 1000, false)}}, 0, false},
		{"a group of the gid with an alias", union{users: []userRec{me}, groups: []groupRec{groupAlias}}, 0, false},
		{"a group of the gid with another member or administrator", union{users: []userRec{me}, groups: []groupRec{grp("user1", 1000, true, "user1", "user2")}}, 0, false},
		{"a group of the gid with an empty member", union{users: []userRec{me}, groups: []groupRec{grp("user1", 1000, true, "")}}, 0, false},
		{"a group of the gid with a password", union{users: []userRec{me}, groups: []groupRec{password}}, 0, false},
		{"a group of the gid left incomplete", union{users: []userRec{me}, groups: []groupRec{incomplete}}, 0, false},
		{"a group of the name at another gid with a member", union{users: []userRec{me}, groups: []groupRec{mine, grp("user1", 1009, false, "user2")}}, 0, false},
		{"a membership of another account in the group", union{users: []userRec{me}, groups: []groupRec{mine}, members: [][2]string{{"user2", "user1"}}}, 0, false},
		{"the account's own membership and another's elsewhere", union{users: []userRec{me}, groups: []groupRec{mine}, members: [][2]string{{"user1", "user1"}, {"user2", "wheel"}}}, 1000, true},
		{"the account at a realm, and an unrelated account", union{users: []userRec{realm, usr("user2", 1001, 1001, false, "user1@other")}, groups: []groupRec{mine}}, 1000, true},
		{"a membership of another account in the group by its name at the account's realm", union{users: []userRec{realm}, groups: []groupRec{mine}, members: [][2]string{{"user2", "user1@corp"}}}, 0, false},
		{"another account whose memberOf names the group at the account's realm", union{users: []userRec{realm, usr("user2", 1001, 1001, false, "user1@corp")}, groups: []groupRec{mine}}, 0, false},
		{"another account whose memberOf names the group at the group's realm", union{users: []userRec{me, usr("user2", 1001, 1001, false, "user1@corp")}, groups: []groupRec{groupRealm}}, 0, false},
		{"another account named the name at the account's realm", union{users: []userRec{realm, usr("user1@corp", 1001, 1001, false)}, groups: []groupRec{mine}}, 0, false},
		{"a group of the name at the group's realm at another gid with a member", union{users: []userRec{me}, groups: []groupRec{groupRealm, grp("user1@corp", 1009, false, "user2")}}, 0, false},
		{"a member of the group spelled at the account's realm", union{users: []userRec{realm}, groups: []groupRec{grp("user1", 1000, true, "user1@corp")}}, 0, false},
		{"root, uid 0", union{users: []userRec{usr("root", 0, 0, true)}, groups: []groupRec{grp("root", 0, true)}}, 0, false},
		{"gid 65534, nobody's", union{users: []userRec{usr("user1", 1000, 65534, true)}, groups: []groupRec{grp("user1", 65534, true)}}, 0, false},
		{"a uid of the foreign range", union{users: []userRec{usr("user1", 0x7FFE0001, 1000, true)}, groups: []groupRec{mine}}, 0, false},
		{"a gid of the foreign range", union{users: []userRec{usr("user1", 1000, 0x7FFEFFFF, true)}, groups: []groupRec{grp("user1", 0x7FFEFFFF, true)}}, 0, false},
	} {
		uid := uint32(1000)
		if len(c.u.users) > 0 {
			uid = c.u.users[0].uid
		}
		if gid, ok := judgeUnion(uid, c.u); gid != c.gid || ok != c.ok {
			t.Errorf("%s: %d, %t, and want %d, %t", c.name, gid, ok, c.gid, c.ok)
		}
	}
}

// What it costs when this fails: a record systemd reads one way is read another here, by a key
// twice, a key in another case, an id past its range or a machine's section, and a member or a gid
// systemd gives the account's group is never seen.
func TestUserdbRecordsAreReadAsSystemdReadsThemOrRefused(t *testing.T) {
	t.Parallel()
	this := strings.Repeat("ab", 16)
	other := strings.Repeat("01", 16) // another machine's id
	users := []struct {
		name, json string
		machine    func() (string, bool)
		gid        uint32
		memberOf   []string
		ok         bool
	}{
		{"uid and gid", `{"userName":"a","uid":1000,"gid":1001}`, thisMachine, 1001, nil, true},
		{"no gid, read as the uid", `{"userName":"a","uid":1000}`, thisMachine, 1000, nil, true},
		{"memberOf as a list", `{"userName":"a","uid":1000,"memberOf":["x","y"]}`, thisMachine, 1000, []string{"x", "y"}, true},
		{"memberOf as one string", `{"userName":"a","uid":1000,"memberOf":"x"}`, thisMachine, 1000, []string{"x"}, true},
		{"no uid", `{"userName":"a","gid":1000}`, thisMachine, 0, nil, false},
		{"no userName", `{"uid":1000}`, thisMachine, 0, nil, false},
		{"an empty userName", `{"userName":"","uid":1000}`, thisMachine, 0, nil, false},
		{"userName in another case", `{"UserName":"a","uid":1000}`, thisMachine, 0, nil, false},
		{"a key twice", `{"userName":"a","uid":1000,"gid":1000,"gid":0}`, thisMachine, 0, nil, false},
		{"a key twice in a section", `{"userName":"a","uid":1000,"binding":{"` + this + `":{"gid":1,"gid":2}}}`, thisMachine, 0, nil, false},
		{"uid 65535", `{"userName":"a","uid":65535}`, thisMachine, 0, nil, false},
		{"uid 4294967295", `{"userName":"a","uid":4294967295}`, thisMachine, 0, nil, false},
		{"a negative uid", `{"userName":"a","uid":-1}`, thisMachine, 0, nil, false},
		{"a uid as a string", `{"userName":"a","uid":"1000"}`, thisMachine, 0, nil, false},
		{"a uid with a fraction", `{"userName":"a","uid":1000.0}`, thisMachine, 0, nil, false},
		{"a realm not a string", `{"userName":"a","uid":1000,"realm":1}`, thisMachine, 0, nil, false},
		{"a realm by hostname", `{"userName":"a","uid":1000,"perMachine":[{"matchHostname":"h","realm":"corp"}]}`, thisMachine, 0, nil, false},
		{"a memberOf of numbers", `{"userName":"a","uid":1000,"memberOf":[1]}`, thisMachine, 0, nil, false},
		{"bytes past the record", `{"userName":"a","uid":1000} {}`, thisMachine, 0, nil, false},
		{"not UTF-8", "{\"userName\":\"a\xff\",\"uid\":1000}", thisMachine, 0, nil, false},
		{"nested 70 deep", `{"userName":"a","uid":1000,"x":` + strings.Repeat("[", 70) + strings.Repeat("]", 70) + `}`, thisMachine, 0, nil, false},
		{"not an object", `["a"]`, thisMachine, 0, nil, false},
		{"perMachine for this machine", `{"userName":"a","uid":1000,"perMachine":[{"matchMachineId":"` + this + `","gid":7,"memberOf":["x"]}]}`, thisMachine, 7, []string{"x"}, true},
		{"perMachine for this machine among others", `{"userName":"a","uid":1000,"perMachine":[{"matchMachineId":["` + other + `","` + this + `"],"gid":7}]}`, thisMachine, 7, nil, true},
		{"perMachine for another machine", `{"userName":"a","uid":1000,"perMachine":[{"matchMachineId":"` + other + `","gid":7}]}`, thisMachine, 1000, nil, true},
		{"perMachine for every machine but another", `{"userName":"a","uid":1000,"perMachine":[{"matchNotMachineId":"` + other + `","gid":7}]}`, thisMachine, 7, nil, true},
		{"perMachine for every machine but this", `{"userName":"a","uid":1000,"perMachine":[{"matchNotMachineId":"` + this + `","gid":7}]}`, thisMachine, 1000, nil, true},
		{"perMachine for this machine in capitals", `{"userName":"a","uid":1000,"perMachine":[{"matchMachineId":"` + strings.ToUpper(this) + `","gid":7}]}`, thisMachine, 0, nil, false},
		{"perMachine for every machine but one named as a UUID", `{"userName":"a","uid":1000,"perMachine":[{"matchNotMachineId":"abababab-abab-abab-abab-abababababab","gid":7}]}`, thisMachine, 0, nil, false},
		{"a later perMachine entry over an earlier", `{"userName":"a","uid":1000,"perMachine":[{"matchMachineId":"` + this + `","gid":7},{"matchMachineId":"` + this + `","gid":8}]}`, thisMachine, 8, nil, true},
		{"perMachine by hostname setting gid", `{"userName":"a","uid":1000,"perMachine":[{"matchHostname":"h","gid":7}]}`, thisMachine, 0, nil, false},
		{"perMachine by hostname and machine setting memberOf", `{"userName":"a","uid":1000,"perMachine":[{"matchMachineId":"` + other + `","matchHostname":"h","memberOf":["x"]}]}`, thisMachine, 0, nil, false},
		{"perMachine by hostname setting nothing judged", `{"userName":"a","uid":1000,"perMachine":[{"matchHostname":"h","realName":"A"}]}`, thisMachine, 1000, nil, true},
		{"perMachine matching nothing, setting gid", `{"userName":"a","uid":1000,"perMachine":[{"gid":7}]}`, thisMachine, 0, nil, false},
		{"binding for this machine", `{"userName":"a","uid":1000,"binding":{"` + this + `":{"gid":9}}}`, thisMachine, 9, nil, true},
		{"binding for another machine", `{"userName":"a","uid":1000,"binding":{"` + other + `":{"gid":9}}}`, thisMachine, 1000, nil, true},
		{"binding after perMachine", `{"userName":"a","uid":1000,"perMachine":[{"matchMachineId":"` + this + `","gid":7}],"binding":{"` + this + `":{"gid":9}}}`, thisMachine, 9, nil, true},
		{"a section where the machine id cannot be read", `{"userName":"a","uid":1000,"binding":{}}`, noMachine, 0, nil, false},
		{"no section where the machine id cannot be read", `{"userName":"a","uid":1000}`, noMachine, 1000, nil, true},
	}
	for _, c := range users {
		r, ok := userOf([]byte(c.json), c.machine)
		if ok != c.ok || ok && (r.gid != c.gid || !slices.Equal(r.memberOf, c.memberOf)) {
			t.Errorf("user, %s: gid %d, memberOf %q, %t, and want %d, %q, %t", c.name, r.gid, r.memberOf, ok, c.gid, c.memberOf, c.ok)
		}
	}
	if r, ok := userOf([]byte(`{"userName":"a","uid":1000,"aliases":["b"]}`), thisMachine); !ok || !slices.Equal(r.names, []string{"a", "b"}) {
		t.Errorf("user with aliases: %q, %t, and want [a b], true", r.names, ok)
	}
	if r, ok := userOf([]byte(`{"userName":"a","uid":1000,"realm":"corp","binding":{"`+this+`":{"realm":"lab"}}}`), thisMachine); !ok || !slices.Equal(r.realms, []string{"corp", "lab"}) {
		t.Errorf("user with a realm and a binding's: %q, %t, and want [corp lab], true", r.realms, ok)
	}
	if r, ok := groupOf([]byte(`{"groupName":"g","gid":1000,"realm":"corp"}`), thisMachine); !ok || !slices.Equal(r.realms, []string{"corp"}) {
		t.Errorf("group with a realm: %q, %t, and want [corp], true", r.realms, ok)
	}

	groups := []struct {
		name, json string
		members    []string
		password   bool
		ok         bool
	}{
		{"members and administrators", `{"groupName":"g","gid":1000,"members":["a"],"administrators":["b"]}`, []string{"a", "b"}, false, true},
		{"no gid", `{"groupName":"g"}`, nil, false, false},
		{"no groupName", `{"gid":1000}`, nil, false, false},
		{"a hashed password", `{"groupName":"g","gid":1000,"privileged":{"hashedPassword":["$6$x$y"]}}`, nil, true, true},
		{"a locked password", `{"groupName":"g","gid":1000,"privileged":{"hashedPassword":["!$6$x$y","*"]}}`, nil, false, true},
		{"an empty password", `{"groupName":"g","gid":1000,"privileged":{"hashedPassword":[""]}}`, nil, false, true},
		{"a privileged section not an object", `{"groupName":"g","gid":1000,"privileged":[]}`, nil, false, false},
		{"members for this machine", `{"groupName":"g","gid":1000,"perMachine":[{"matchMachineId":"` + this + `","members":["c"]}]}`, []string{"c"}, false, true},
		{"administrators by hostname", `{"groupName":"g","gid":1000,"perMachine":[{"matchHostname":"h","administrators":["c"]}]}`, nil, false, false},
	}
	for _, c := range groups {
		r, ok := groupOf([]byte(c.json), thisMachine)
		if ok != c.ok || ok && (!slices.Equal(r.members, c.members) || r.password != c.password) {
			t.Errorf("group, %s: members %q, password %t, %t, and want %q, %t, %t", c.name, r.members, r.password, ok, c.members, c.password, c.ok)
		}
	}
	for _, c := range []struct {
		name string
		r    userRec
		ok   bool
	}{
		{"nobody's gid and no memberOf", usr("vu-m-70000", 70000, 65534, true), true},
		{"another gid", usr("vu-m-70000", 70000, 1000, true), false},
		{"nobody's gid with a memberOf", usr("vu-m-70000", 70000, 65534, true, "user1"), false},
	} {
		if shapedUser(c.r) != c.ok {
			t.Errorf("Machine's or NamespaceResource's user, %s: %t, and want %t", c.name, !c.ok, c.ok)
		}
	}
	if !shapedGroup(grp("vg-m-70000", 70000, true)) || shapedGroup(grp("vg-m-70000", 70000, true, "user1")) {
		t.Error("Machine's or NamespaceResource's group: no member must pass, and a member must not")
	}
}

// What it costs when this fails: a call names another service than its socket's, or a reply's error
// or its continues is misread, and a record a service holds is never asked for or never read.
func TestUserdbCallsAndRepliesAreVarlinks(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ got, want string }{
		{string(request("GetUserRecord", "io.systemd.Home", `"uid":1000`, false)), `{"method":"io.systemd.UserDatabase.GetUserRecord","parameters":{"uid":1000,"service":"io.systemd.Home"}}` + "\x00"},
		{string(request("GetMemberships", "io.systemd.Home", "", true)), `{"method":"io.systemd.UserDatabase.GetMemberships","parameters":{"service":"io.systemd.Home"},"more":true}` + "\x00"},
		{quote("a\"b\\c\n"), `"a\"b\\c\u000a"`},
	} {
		if c.got != c.want {
			t.Errorf("%q, and want %q", c.got, c.want)
		}
	}
	for _, c := range []struct {
		json, err string
		continues bool
		ok        bool
	}{
		{`{"parameters":{"record":{}},"continues":true}`, "", true, true},
		{`{"error":"io.systemd.UserDatabase.NoRecordFound"}`, "io.systemd.UserDatabase.NoRecordFound", false, true},
		{`{"parameters":{}}`, "", false, true},
		{`{"parameters":[]}`, "", false, false},
		{`{"continues":"yes"}`, "", false, false},
		{`{"error":1}`, "", false, false},
		{`{"parameters":{},"parameters":{}}`, "", false, false},
	} {
		r, ok := replyOf([]byte(c.json))
		if ok != c.ok || ok && (r.err != c.err || r.continues != c.continues) {
			t.Errorf("%s: %q, %t, %t, and want %q, %t, %t", c.json, r.err, r.continues, ok, c.err, c.continues, c.ok)
		}
	}
}

// What it costs when this fails: OwnGroupContext reads a source nsswitch.conf names that it does not
// judge, or gives up the files' own rules where systemd is named, and lets in a group another
// account holds; or it reads userdb with no deadline, and a program waits on a service for ever.
func TestOwnGroupContextTakesSystemdBesideFilesForPasswdAndGroupAlone(t *testing.T) {
	t.Parallel()
	nsSystemd := "passwd: files systemd\ngroup: files [SUCCESS=merge] systemd\nshadow: files\n"
	same := func(files union) (union, bool) { return files, true }
	for _, c := range []struct {
		name, ns, subgid string
		userdb           func(union) (union, bool)
		gid              uint32
		ok               bool
	}{
		{"systemd for passwd and group", nsSystemd, "", same, 1000, true},
		{"systemd for passwd alone", "passwd: files systemd\ngroup: files\n", "", same, 1000, true},
		{"systemd first", "passwd: systemd files\ngroup: files\n", "", same, 1000, true},
		{"files alone, with userdb not asked", nsFiles, "", func(union) (union, bool) { return union{}, false }, 1000, true},
		{"a userdb that cannot be read", nsSystemd, "", func(union) (union, bool) { return union{}, false }, 0, false},
		{"a userdb that gives the gid to another account", nsSystemd, "", func(files union) (union, bool) {
			files.users = append(files.users, usr("user2", 1001, 1000, false))
			return files, true
		}, 0, false},
		{"systemd twice", "passwd: files systemd systemd\ngroup: files\n", "", same, 0, false},
		{"systemd without files", "passwd: systemd\ngroup: files\n", "", same, 0, false},
		{"systemd beside another source", "passwd: files systemd sss\ngroup: files\n", "", same, 0, false},
		{"systemd for initgroups", nsSystemd + "initgroups: files systemd\n", "", same, 0, false},
		{"systemd for subid", nsSystemd + "subid: systemd\n", "", same, 0, false},
		{"an action that returns before systemd", "passwd: files\ngroup: files [NOTFOUND=return] systemd\n", "", same, 0, false},
		{"an action that goes on to systemd for each answer but SUCCESS", "passwd: files [SUCCESS=return NOTFOUND=continue UNAVAIL=continue] systemd\ngroup: files\n", "", same, 1000, true},
		{"systemd after a #", "passwd: files # systemd\ngroup: files\n", "", same, 0, false},
		{"a subgid range over the gid", nsSystemd, "user2:1000:1\n", same, 0, false},
	} {
		files := map[string]string{"nsswitch.conf": c.ns, "passwd": pwUser1, "group": grUser1}
		if c.subgid != "" {
			files["subgid"] = c.subgid
		}
		if gid, ok, err := ownGroupWith(1000, records(files), c.userdb); gid != c.gid || ok != c.ok || err != nil {
			t.Errorf("%s: %d, %t, %v, and want %d, %t, nil", c.name, gid, ok, err, c.gid, c.ok)
		}
	}
	files := records(map[string]string{"nsswitch.conf": nsSystemd, "passwd": pwUser1, "group": grUser1})
	if gid, ok, err := ownGroupOf(1000, files); gid != 0 || ok || err != nil {
		t.Errorf("OwnGroup's rule with systemd named: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	if gid, ok, err := OwnGroupContext(ctx); gid != 0 || ok || err != nil {
		t.Errorf("a ctx with no deadline: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
	cancel()
	done, stop := context.WithTimeout(t.Context(), time.Hour)
	stop()
	if gid, ok, err := OwnGroupContext(done); gid != 0 || ok || err != nil {
		t.Errorf("a ctx done: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
}
