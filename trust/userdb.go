package trust

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file is OwnGroupContext's rule over systemd's userdb, held on every system: how a record is
// read, and how the records of every source are judged together. trust/docs/userdb.md is its design,
// and each rule here is one of its rules, by the number it has there.

// userRec is one user record: its names, its userName first and its aliases after, each realm it
// names, its uid and primary gid, the groups its memberOf names, and seen where the system's own
// lookup by uid returns it: a line of passwd, the drop-in a lookup by uid reads, or a service
// nss-systemd asks.
type userRec struct {
	names    []string
	realms   []string
	uid, gid uint32
	memberOf []string
	seen     bool
}

// groupRec is one group record: its names, each realm it names, its gid, its members with its
// administrators, whether it has a password neither empty nor locked, whether its service said it
// left part out, and seen as a userRec is, by gid.
type groupRec struct {
	names      []string
	realms     []string
	gid        uint32
	members    []string
	password   bool
	incomplete bool
	seen       bool
}

// union is every record every source gave: the users, the groups, and each membership of a
// .membership file or a service's GetMemberships as its user and group name.
type union struct {
	users   []userRec
	groups  []groupRec
	members [][2]string
}

// filesUnion is the lines of passwd and group as records, each seen, as glibc's files source reads
// them. A group's members are its fourth field split at each comma.
func filesUnion(accounts, groups []record) union {
	var u union
	for _, a := range accounts {
		u.users = append(u.users, userRec{names: []string{a.field[0]}, uid: a.id[0], gid: a.id[1], seen: true})
	}
	for _, g := range groups {
		var members []string
		if g.field[3] != "" {
			members = strings.Split(g.field[3], ",")
		}
		u.groups = append(u.groups, groupRec{names: []string{g.field[0]}, gid: g.id[0], members: members,
			password: g.field[1] != "x" && unlocked(g.field[1]), seen: true})
	}
	return u
}

// unlocked says a password is one: not empty, and not led by ! or *, as alone reads group's.
func unlocked(pw string) bool { return pw != "" && pw[0] != '!' && pw[0] != '*' }

// ownOf is the account uid's name and primary gid by rules 2 and 6: every user record with the uid
// agrees, by one userName and no alias, and one gid, at least one of them is seen, and neither the
// uid nor the gid is one nss-systemd synthesizes.
func ownOf(uid uint32, u union) (name string, gid uint32, ok bool) {
	found, seen := false, false
	for _, a := range u.users {
		if a.uid != uid {
			continue
		}
		if len(a.names) != 1 || a.names[0] == "" || found && (a.names[0] != name || a.gid != gid) {
			return "", 0, false
		}
		name, gid, found, seen = a.names[0], a.gid, true, seen || a.seen
	}
	if !seen || synthesized(uid) || synthesized(gid) {
		return "", 0, false
	}
	return name, gid, true
}

// spellings is each of names, and each of them with @realm after for each realm, every name a record
// answers to as systemd's user-record.c and group-record.c match one. A record that names a realm in
// more than one section gets each: a spelling more only refuses more.
func spellings(names, realms []string) []string {
	all := slices.Clone(names)
	for _, realm := range realms[:0] {
		for _, n := range names {
			all = append(all, n+"@"+realm)
		}
	}
	return all
}

// judgeUnion is OwnGroupContext's rule over u for the account uid: its gid, ok only where rules 2 to
// 6 hold. A rule that needs a record to be there, one user with the uid and one group with the gid,
// is met only by a seen record; a rule that refuses reads every record. A rule that refuses a name
// refuses each spelling of the account's records and its group's; a member must be the name itself.
func judgeUnion(uid uint32, u union) (uint32, bool) {
	name, gid, ok := ownOf(uid, u)
	if !ok {
		return 0, false
	}
	set := namesOf(uid, gid, name, u)
	named := func(names []string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return slices.Contains(set, n) })
	}
	other := func(m string) bool { return m != name }
	for _, a := range u.users {
		// Rule 3, and rule 5 for memberOf.
		if a.uid != uid && (a.gid == gid || named(spellings(a.names, a.realms)) || named(a.memberOf)) {
			return 0, false
		}
	}
	seen := false
	for _, g := range u.groups {
		switch {
		case g.gid == gid: // rule 4
			if len(g.names) != 1 || g.names[0] != name || g.password || g.incomplete || slices.ContainsFunc(g.members, other) {
				return 0, false
			}
			seen = seen || g.seen
		case named(spellings(g.names, g.realms)) && slices.ContainsFunc(g.members, other): // rule 5
			return 0, false
		}
	}
	if !seen || slices.ContainsFunc(u.members, func(m [2]string) bool { return slices.Contains(set, m[1]) && m[0] != name }) { // rule 5
		return 0, false
	}
	return gid, true
}

// namesOf is name, and each spelling of every record of the account uid and of its group gid: the
// names rules 3 and 5 refuse to another account or group.
func namesOf(uid, gid uint32, name string, u union) []string {
	set := []string{name}
	for _, a := range u.users {
		if a.uid == uid {
			set = append(set, spellings(a.names, a.realms)...)
		}
	}
	for _, g := range u.groups {
		if g.gid == gid {
			set = append(set, spellings(g.names, g.realms)...)
		}
	}
	return set
}

// synthesized says nss-systemd or its client makes a record for id with no file and no service: root,
// nobody, and from v258 the foreign range, 0x7FFE0000 through 0x7FFEFFFF.
func synthesized(id uint32) bool {
	return id == 0 || id == 65534 || id>>16 == 0x7FFE
}

// strictJSON says b is one JSON value that systemd and Go read alike: valid UTF-8, no key twice in an
// object, nested no deeper than 64, and nothing after it.
func strictJSON(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if !strictValue(d, 0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

// strictValue reads one value of d, as strictJSON judges it, at the nesting depth.
func strictValue(d *json.Decoder, depth int) bool {
	t, err := d.Token()
	if err != nil || depth > 64 {
		return false
	}
	switch t {
	case json.Delim('{'):
		keys := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			s, ok := k.(string)
			if err != nil || !ok || keys[s] || !strictValue(d, depth+1) {
				return false
			}
			keys[s] = true
		}
	case json.Delim('['):
		for d.More() {
			if !strictValue(d, depth+1) {
				return false
			}
		}
	default:
		return true
	}
	_, err = d.Token()
	return err == nil
}

// object is a JSON object by its exact keys. encoding/json matches a struct's field in any case,
// where systemd matches a key exactly, so no record is read into a struct.
type object map[string]json.RawMessage

// objectOf is b as an object, ok false where it is no object or strictJSON refuses it.
func objectOf(b []byte) (object, bool) {
	var o object
	if !strictJSON(b) || json.Unmarshal(b, &o) != nil || o == nil {
		return nil, false
	}
	return o, true
}

// has says o holds key with a value other than null.
func (o object) has(key string) bool {
	v, ok := o[key]
	return ok && string(v) != "null"
}

// id is o's key as a uid or gid: a JSON integer from 0 to 4294967294 but 65535, which systemd
// refuses as an id. set is false where o has no such key, ok false where its value is no such id.
func (o object) id(key string) (id uint32, set, ok bool) {
	if !o.has(key) {
		return 0, false, true
	}
	n, err := strconv.ParseUint(string(o[key]), 10, 32)
	if err != nil || n == 65535 || n == 4294967295 {
		return 0, true, false
	}
	return uint32(n), true, true
}

// str is o's key as a string, "" where it has none.
func (o object) str(key string) (string, bool) {
	if !o.has(key) {
		return "", true
	}
	var s string
	err := json.Unmarshal(o[key], &s)
	return s, err == nil
}

// strs is o's key as an array of strings, or one string as a list of it, as systemd reads a list.
func (o object) strs(key string) ([]string, bool) {
	if !o.has(key) {
		return nil, true
	}
	var list []string
	if json.Unmarshal(o[key], &list) == nil {
		return list, true
	}
	var s string
	err := json.Unmarshal(o[key], &s)
	return []string{s}, err == nil
}

// boolean is o's key as true or false, false where it has none.
func (o object) boolean(key string) (bool, bool) {
	if !o.has(key) {
		return false, true
	}
	var b bool
	err := json.Unmarshal(o[key], &b)
	return b, err == nil
}

// sections applies each of o's perMachine entries that matches the machine id, then its binding for
// the id, to apply, in that order, as systemd's client does: an entry matches where matchMachineId
// names the id or matchNotMachineId is there and does not. An entry that sets a key judgeUnion reads
// and matches by hostname, or by nothing, answers false: the hostname can change between this call
// and a login. machineID is asked only where o has either section; its ok false answers false, as
// does apply's.
func sections(o object, machineID func() (string, bool), apply func(e object) bool) bool {
	if !o.has("perMachine") && !o.has("binding") {
		return true
	}
	id, ok := machineID()
	if !ok {
		return false
	}
	if o.has("perMachine") && !perMachine(o, id, apply) {
		return false
	}
	if !o.has("binding") {
		return true
	}
	var binding map[string]json.RawMessage
	if json.Unmarshal(o["binding"], &binding) != nil {
		return false
	}
	raw, ok := binding[id]
	if !ok {
		return true
	}
	b, ok := objectOf(raw)
	return ok && apply(b)
}

// perMachine applies each of o's perMachine entries that matches the machine id to apply, as
// sections says, ok false where the section or an entry is malformed, or an entry that sets a key
// judgeUnion reads matches by hostname or by nothing, or names a machine id not as machineIDForm
// has it.
func perMachine(o object, id string, apply func(e object) bool) bool {
	var entries []json.RawMessage
	if json.Unmarshal(o["perMachine"], &entries) != nil {
		return false
	}
	judged := []string{"uid", "gid", "memberOf", "aliases", "members", "administrators"}
	for _, raw := range entries {
		e, ok := objectOf(raw)
		if !ok {
			return false
		}
		yes, okY := e.strs("matchMachineId")
		no, okN := e.strs("matchNotMachineId")
		if !okY || !okN {
			return false
		}
		if !slices.ContainsFunc(judged, e.has) {
			continue
		}
		if e.has("matchHostname") || e.has("matchNotHostname") || !e.has("matchMachineId") && !e.has("matchNotMachineId") {
			return false
		}
		if slices.ContainsFunc(slices.Concat(yes, no), func(s string) bool { return !machineIDForm(s) }) {
			return false // systemd reads an id in capitals or as a UUID too, which a string compare would miss
		}
		if (slices.Contains(yes, id) || e.has("matchNotMachineId") && !slices.Contains(no, id)) && !apply(e) {
			return false
		}
	}
	return true
}

// machineIDForm says s is a machine id as /etc/machine-id holds it: 32 lowercase hex digits.
func machineIDForm(s string) bool { return len(s) == 32 && strings.Trim(s, "0123456789abcdef") == "" }

// lists adds each of keys that e holds as a list to the list into gives at the key's place, in the
// order of keys, so a group's members come before its administrators however its JSON orders them.
func lists(e object, keys []string, into ...*[]string) bool {
	for i, k := range keys {
		more, ok := e.strs(k)
		if !ok {
			return false
		}
		*into[i] = append(*into[i], more...)
	}
	return true
}

// strInto adds e's key to *s where e has it and it is not empty, ok false where its value is no string.
func strInto(e object, key string, s *[]string) bool {
	v, ok := e.str(key)
	if ok && v != "" && key == "" {
		*s = append(*s, v)
	}
	return ok
}

// idInto sets *id to e's key where e has it, ok false where its value is no id.
func idInto(e object, key string, id *uint32, set *bool) bool {
	n, has, ok := e.id(key)
	if has && ok {
		*id, *set = n, true
	}
	return ok
}

// userOf is the user record b as a userRec, ok false where it is not one strictJSON reads, a key
// judgeUnion reads is not of its type, or the record has no userName or no uid. Its gid is its uid
// where it gives none (rules 1 and 5 of "Reading a record").
func userOf(b []byte, machineID func() (string, bool)) (userRec, bool) {
	o, ok := objectOf(b)
	if !ok {
		return userRec{}, false
	}
	var r userRec
	var uidSet, gidSet bool
	name, ok := o.str("userName")
	apply := func(e object) bool {
		return idInto(e, "uid", &r.uid, &uidSet) && idInto(e, "gid", &r.gid, &gidSet) && strInto(e, "realm", &r.realms) &&
			lists(e, []string{"aliases", "memberOf"}, &r.names, &r.memberOf)
	}
	r.names = []string{name}
	if !ok || name == "" || !apply(o) || !sections(o, machineID, apply) || !uidSet {
		return userRec{}, false
	}
	if !gidSet {
		r.gid = r.uid
	}
	return r, true
}

// groupOf is the group record b as a groupRec, ok false as userOf's is, or where it has no groupName
// or no gid. Its administrators are counted as members, and a hashedPassword in its privileged
// section neither empty nor locked is a password.
func groupOf(b []byte, machineID func() (string, bool)) (groupRec, bool) {
	o, ok := objectOf(b)
	if !ok {
		return groupRec{}, false
	}
	var r groupRec
	var gidSet bool
	name, ok := o.str("groupName")
	apply := func(e object) bool {
		return idInto(e, "gid", &r.gid, &gidSet) && strInto(e, "realm", &r.realms) &&
			lists(e, []string{"aliases", "members", "administrators"}, &r.names, &r.members, &r.members)
	}
	r.names = []string{name}
	password, okPassword := passwordOf(o)
	if !ok || !okPassword || name == "" || !apply(o) || !sections(o, machineID, apply) || !gidSet {
		return groupRec{}, false
	}
	r.password = password
	return r, true
}

// passwordOf says o's privileged section holds a hashedPassword neither empty nor locked. A
// .group-privileged file is read through it too, as systemd takes that key alone from such a file.
func passwordOf(o object) (bool, bool) {
	if !o.has("privileged") {
		return false, true
	}
	p, ok := objectOf(o["privileged"])
	if !ok {
		return false, false
	}
	hashes, ok := p.strs("hashedPassword")
	return slices.ContainsFunc(hashes, unlocked), ok
}

// shapedUser and shapedGroup say a record of Machine or NamespaceResource has the shape the
// ruling holds them to.
func shapedUser(r userRec) bool   { return r.gid == 65534 && len(r.memberOf) == 0 }
func shapedGroup(r groupRec) bool { return len(r.members) == 0 }

// request is a varlink call of method, io.systemd.UserDatabase's, to service with the parameters
// params, written as JSON members or none, with more where every reply is wanted, ended by its NUL.
func request(method, service, params string, more bool) []byte {
	if params != "" {
		params += ","
	}
	s := `{"method":"io.systemd.UserDatabase.` + method + `","parameters":{` + params + `"service":` + quote(service) + `}`
	if more {
		s += `,"more":true`
	}
	return []byte(s + "}\x00")
}

// reply is one varlink reply: its parameters, whether more follow, and its error's name, "" for none.
type reply struct {
	params    object
	continues bool
	err       string
}

// replyOf is the varlink reply b, its NUL cut, ok false where it is not one strictJSON reads.
func replyOf(b []byte) (reply, bool) {
	o, ok := objectOf(b)
	if !ok {
		return reply{}, false
	}
	var r reply
	params := []byte(o["parameters"])
	if !o.has("parameters") {
		params = []byte("{}")
	}
	r.params, ok = objectOf(params)
	continues, okC := o.boolean("continues")
	name, okE := o.str("error")
	r.continues, r.err = continues, name
	return r, ok && okC && okE
}

// quote is s as a JSON string; json.Marshal is the root command's alone, under the lint.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20:
			b.WriteString(`\u00`)
			b.WriteByte("0123456789abcdef"[r>>4])
			b.WriteByte("0123456789abcdef"[r&15])
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
