package trust

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// This file reads systemd's userdb for OwnGroupContext on Linux: the drop-in folders and the
// services under /run/systemd/userdb, each held to a walk from / before it is read.

// dropinFolders are systemd's drop-in folders, in its order, below the root.
func dropinFolders() []string {
	return []string{"etc/userdb", "run/userdb", "run/host/userdb", "usr/local/lib/userdb", "usr/lib/userdb", "lib/userdb"}
}

// service is what the design's table says of a service under /run/systemd/userdb: whether it
// enumerates, whether nss-systemd asks it, so a record it returns is seen, and whether its records
// are shaped, every user's gid 65534 and no memberOf, every group's no member or administrator.
type service struct {
	enumerates, asked, shaped bool
}

// serviceOf is the design's table: what it says of the service name, known false for an entry under
// /run/systemd/userdb by any other name, which answers not ok.
func serviceOf(name string) (svc service, known bool) {
	switch name {
	case "io.systemd.Multiplexer", "io.systemd.NameServiceSwitch", "io.systemd.DropIn":
		return service{enumerates: true}, true
	case "io.systemd.DynamicUser", "io.systemd.Home":
		return service{enumerates: true, asked: true}, true
	case "io.systemd.Machine", "io.systemd.NamespaceResource":
		return service{asked: true, shaped: true}, true
	}
	return service{}, false
}

// membershipOf is a GetMemberships reply's user and group name, or a .membership file's stem's.
func membershipOf(user, group string) ([2]string, bool) {
	return [2]string{user, group}, user != "" && group != ""
}

// The bounds of "Bounds": entries of one drop-in folder, bytes of one drop-in file, entries under
// /run/systemd/userdb, bytes of one varlink reply, and replies to one call.
const (
	maxDropins     = 4096
	maxDropinBytes = 1 << 20
	maxServices    = 32
	maxReplyBytes  = 16 << 20
	maxReplies     = 65536
)

// noRecord is the one varlink error that means no record.
const noRecord = "io.systemd.UserDatabase.NoRecordFound"

// userdbHost is where and how the userdb is read: root holds etc, run, usr and lib, "/" in a
// program; who judges each folder and file on the way, Who{RootOnly: true} in a program; and peer
// says a socket's owner and the peer it serves are trusted, uid 0 alone in a program. A test
// gives its own folder, the default Who and its own uid besides.
type userdbHost struct {
	root      string
	who       Who
	peer      func(uid uint32) bool
	machineID func() (string, bool)
}

// newUserdbHost is a userdbHost whose machine id is root's etc/machine-id, read once, where a
// record first asks for it.
func newUserdbHost(root string, who Who, peer func(uint32) bool) userdbHost {
	h := userdbHost{root: root, who: who, peer: peer}
	h.machineID = sync.OnceValues(func() (string, bool) {
		b, err := os.ReadFile(filepath.Join(root, "etc", "machine-id")) //nolint:gosec // G304: the machine id below the root
		id := strings.TrimSuffix(string(b), "\n")
		return id, err == nil && machineIDForm(id)
	})
	return h
}

// readUserdb is the union of files and every record of the userdb for the account uid, ok false
// where any of it cannot be read in full by ctx's deadline or a rule of the design refuses it. It
// asks every service for the account by uid, and of those that enumerate every record; then by the
// name and gid the union gives the account, every service again; then reads the group's own
// .group-privileged files, and no other.
func readUserdb(ctx context.Context, h userdbHost, uid uint32, files union) (union, bool) {
	u := files
	privileged := map[string][]string{}
	if !h.readDropins(&u, privileged) {
		return union{}, false
	}
	socks, ok := h.sockets()
	if !ok {
		return union{}, false
	}
	byUID := func(s endpoint) []lookup {
		calls := []lookup{{method: "GetUserRecord", key: "uid", id: uid}}
		if s.svc.enumerates {
			calls = append(calls, lookup{method: "GetUserRecord"}, lookup{method: "GetGroupRecord"}, lookup{method: "GetMemberships"})
		}
		return calls
	}
	if !h.askEach(ctx, &u, socks, byUID) {
		return union{}, false
	}
	name, gid, ok := ownOf(uid, u)
	if !ok {
		return union{}, false
	}
	byName := func(endpoint) []lookup {
		return []lookup{
			{method: "GetUserRecord", key: "userName", name: name},
			{method: "GetUserRecord", key: "uid", id: gid},
			{method: "GetGroupRecord", key: "gid", id: gid},
			{method: "GetGroupRecord", key: "groupName", name: name},
			{method: "GetMemberships", key: "groupName", name: name},
		}
	}
	if !h.askEach(ctx, &u, socks, byName) {
		return union{}, false
	}
	if again, gidAgain, ok := ownOf(uid, u); !ok || again != name || gidAgain != gid {
		return union{}, false
	}
	if !h.privilegedOK(privileged, name, gid) {
		return union{}, false
	}
	return u, true
}

// askEach makes each call that calls gives for each service of socks, ok false where one is.
func (h userdbHost) askEach(ctx context.Context, u *union, socks []endpoint, calls func(endpoint) []lookup) bool {
	for _, s := range socks {
		for _, l := range calls(s) {
			if !h.ask(ctx, u, s, l) {
				return false
			}
		}
	}
	return true
}

// privilegedOK says each .group-privileged file of the group, by its name and by its gid, is read
// and holds no password neither empty nor locked. No other such file is read.
func (h userdbHost) privilegedOK(privileged map[string][]string, name string, gid uint32) bool {
	for _, stem := range []string{name, strconv.FormatUint(uint64(gid), 10)} {
		for _, p := range privileged[stem] {
			b, ok := h.read(p)
			o, okO := objectOf(b)
			password, okP := passwordOf(o)
			if !ok || !okO || !okP || password {
				return false
			}
		}
	}
	return true
}

// realOf is path with each link on it followed, ok false where a link's folder does not pass
// h.who's walk, there are more than maxLinks, or a name cannot be read; there is false where a name
// on it is not there, with ok where the deepest folder that is there passes the walk, as only an
// account that can write that folder can make the name. A link is judged by the folder it is in, as
// only an account that can write that folder can change it, and its target by the walk of what it
// leads to. A target is followed as the kernel follows it, uncleaned: each .. steps up from the
// folder walked so far, never over a link not yet followed.
func (h userdbHost) realOf(path string) (real string, there, ok bool) {
	done, rest, links := "/", strings.Split(strings.TrimPrefix(path, "/"), "/"), 0
	for len(rest) > 0 {
		step := rest[0]
		rest = rest[1:]
		switch step {
		case "", ".":
			continue
		case "..":
			done = filepath.Dir(done)
			continue
		}
		next := filepath.Join(done, step)
		fi, err := os.Lstat(next)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			_, err = Path(done, Folder, h.who)
			return "", false, err == nil
		case err != nil:
			return "", false, false
		case fi.Mode()&fs.ModeSymlink == 0 && !fi.IsDir() && len(rest) > 0:
			return "", false, false // the kernel's ENOTDIR, where a .. after it would step up
		case fi.Mode()&fs.ModeSymlink == 0:
			done = next
			continue
		}
		links++
		if _, err := Path(done, Folder, h.who); err != nil || links > maxLinks {
			return "", false, false
		}
		target, err := os.Readlink(next)
		if err != nil {
			return "", false, false
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(done, target)
		}
		rest = append(strings.Split(strings.TrimPrefix(filepath.Clean(target), "/"), "/"), rest...)
		done = "/"
	}
	return done, true, true
}

// read is the file at path, followed and walked as h.who judges a File, ok false where it does not
// pass, cannot be read or holds more than maxDropinBytes.
func (h userdbHost) read(path string) ([]byte, bool) {
	real, there, ok := h.realOf(path)
	if !there || !ok {
		return nil, false
	}
	if _, err := Path(real, File, h.who); err != nil {
		return nil, false
	}
	f, err := os.Open(real) //nolint:gosec // G304: a drop-in its walk passed
	if err != nil {
		return nil, false
	}
	defer f.Close() //nolint:errcheck // a file only read
	b, err := io.ReadAll(io.LimitReader(f, maxDropinBytes+1))
	return b, err == nil && len(b) <= maxDropinBytes
}

// folder is the folder below the root at rel, followed and walked as h.who judges a Folder, with
// its entries, at most limit of them; there false, with ok, where it is not there.
func (h userdbHost) folder(rel string, limit int) (real string, names []string, there, ok bool) {
	real, there, ok = h.realOf(filepath.Join(h.root, rel))
	if !there || !ok {
		return "", nil, there, ok
	}
	if _, err := Path(real, Folder, h.who); err != nil {
		return "", nil, true, false
	}
	d, err := os.Open(real) //nolint:gosec // G304: a folder its walk passed
	if err != nil {
		return "", nil, true, false
	}
	defer d.Close() //nolint:errcheck // a folder only listed
	names, err = d.Readdirnames(limit + 1)
	if err != nil && !errors.Is(err, io.EOF) || len(names) > limit {
		return "", nil, true, false
	}
	slices.Sort(names)
	return real, names, true, true
}

// readDropins adds every record of the drop-in folders to u, and puts the path of each
// .group-privileged file in privileged by its stem, unread. A user or group record is seen where
// its file is named by its id and is the first of that name in systemd's order, and no link to
// /dev/null, which masks the name in every folder after it.
func (h userdbHost) readDropins(u *union, privileged map[string][]string) bool {
	decided := map[string]bool{}
	var reals []string
	for _, rel := range dropinFolders() {
		real, names, there, ok := h.folder(rel, maxDropins)
		if !ok {
			return false
		}
		if !there || slices.Contains(reals, real) {
			continue
		}
		reals = append(reals, real)
		for _, name := range names {
			ext := filepath.Ext(name)
			stem := strings.TrimSuffix(name, ext)
			if !slices.Contains([]string{".user", ".group", ".membership", ".group-privileged", ".user-privileged"}, ext) {
				continue
			}
			first := !decided[name]
			decided[name] = true
			p := filepath.Join(real, name)
			if target, err := os.Readlink(p); err == nil && target == "/dev/null" {
				continue
			}
			if !h.dropin(u, privileged, p, ext, stem, first) {
				return false
			}
		}
	}
	return true
}

// dropin adds the record of the drop-in file p to u, by its suffix ext and stem.
func (h userdbHost) dropin(u *union, privileged map[string][]string, p, ext, stem string, first bool) bool {
	id, err := strconv.ParseUint(stem, 10, 32)
	byID := err == nil && stem == strconv.FormatUint(id, 10) // the one name a lookup by id reads
	switch ext {
	case ".membership":
		user, group, _ := strings.Cut(stem, ":")
		m, ok := membershipOf(user, group)
		u.members = append(u.members, m)
		return ok && strings.Count(stem, ":") == 1
	case ".group-privileged":
		privileged[stem] = append(privileged[stem], p)
		return true
	case ".user-privileged":
		return true
	}
	b, ok := h.read(p)
	if !ok {
		return false
	}
	// systemd's drop-in loader allows no status or secret section, and nss-systemd looks up by id with
	// USERDB_SUPPRESS_SHADOW, which allows no privileged one: it refuses a drop-in with any of the three
	// keys whole, whatever its value, null too.
	o, _ := objectOf(b)
	seen := first && byID && !slices.ContainsFunc([]string{"status", "secret", "privileged"}, func(key string) bool {
		_, ok := o[key]
		return ok
	})
	if ext == ".user" {
		r, ok := userOf(b, h.machineID)
		r.seen = seen
		u.users = append(u.users, r)
		return ok && (byID && uint64(r.uid) == id || !byID && r.names[0] == stem)
	}
	r, ok := groupOf(b, h.machineID)
	r.seen = seen
	u.groups = append(u.groups, r)
	return ok && (byID && uint64(r.gid) == id || !byID && r.names[0] == stem)
}

// endpoint is one service under /run/systemd/userdb: its name, the socket's path, followed, and what
// the design's table says of it.
type endpoint struct {
	svc        service
	name, path string
}

// sockets is each service under /run/systemd/userdb, ok false where the folder or a link on the way
// to a socket does not pass h.who's walk, an entry is not a service of the table or not a socket
// whose owner h.peer trusts, or there are more than maxServices.
func (h userdbHost) sockets() ([]endpoint, bool) {
	real, names, there, ok := h.folder("run/systemd/userdb", maxServices)
	if !there || !ok {
		return nil, ok
	}
	var out []endpoint
	for _, name := range names {
		svc, known := serviceOf(name)
		if !known {
			return nil, false
		}
		p, there, ok := h.realOf(filepath.Join(real, name))
		if !there || !ok {
			return nil, false
		}
		if _, err := Path(filepath.Dir(p), Folder, h.who); err != nil {
			return nil, false
		}
		fi, err := os.Stat(p)
		if err != nil || fi.Mode().Type() != fs.ModeSocket {
			return nil, false
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || !h.peer(st.Uid) {
			return nil, false
		}
		out = append(out, endpoint{svc: svc, name: name, path: p})
	}
	return out, true
}

// lookup is one call of io.systemd.UserDatabase: its method, and the key it looks up by with the id
// or name it asks for, or no key for an enumeration, which asks for every reply.
type lookup struct {
	method, key, name string
	id                uint32
}

// params is l's parameters as JSON members, none for an enumeration.
func (l lookup) params() string {
	switch {
	case l.key == "":
		return ""
	case l.name != "":
		return quote(l.key) + ":" + quote(l.name)
	}
	return quote(l.key) + ":" + strconv.FormatUint(uint64(l.id), 10)
}

// matches says a record of names and id is the one l asked for: any record for an enumeration, one
// that answers to the name for a lookup by name, one of the id for a lookup by id.
func (l lookup) matches(names []string, id uint32) bool {
	return l.key == "" || l.name != "" && slices.Contains(names, l.name) || l.name == "" && id == l.id
}

// ask makes the call l of s and adds each record or membership it returns to u, ok false where one
// is not the one l asked for. A record of a service nss-systemd asks is seen, and one of a shaped
// service must have its shape.
func (h userdbHost) ask(ctx context.Context, u *union, s endpoint, l lookup) bool {
	svc := s.svc
	return h.call(ctx, s.path, request(l.method, s.name, l.params(), l.key == ""), l.key == "", func(p object) bool {
		if l.method == "GetMemberships" {
			user, okU := p.str("userName")
			group, okG := p.str("groupName")
			m, ok := membershipOf(user, group)
			u.members = append(u.members, m)
			return okU && okG && ok && l.matches([]string{group}, 0)
		}
		incomplete, ok := p.boolean("incomplete")
		if !ok || !p.has("record") {
			return false
		}
		if l.method == "GetUserRecord" {
			r, ok := userOf(p["record"], h.machineID)
			r.seen = svc.asked
			u.users = append(u.users, r)
			return ok && (!svc.shaped || shapedUser(r)) && l.matches(r.names, r.uid)
		}
		r, ok := groupOf(p["record"], h.machineID)
		r.seen, r.incomplete = svc.asked, incomplete
		u.groups = append(u.groups, r)
		return ok && (!svc.shaped || shapedGroup(r)) && l.matches(r.names, r.gid)
	})
}

// call writes req to the socket at path and gives each reply's parameters to each, by ctx's
// deadline, ok false where the peer is not one h.peer trusts, a reply is an error but a first and
// only NoRecordFound, a reply is malformed or more than maxReplyBytes, there are more than
// maxReplies, or one continues where more is false.
func (h userdbHost) call(ctx context.Context, path string, req []byte, more bool, each func(object) bool) bool {
	deadline, _ := ctx.Deadline()
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return false
	}
	defer c.Close() //nolint:errcheck // a call only read; its close loses nothing
	if c.SetDeadline(deadline) != nil {
		return false
	}
	stop := context.AfterFunc(ctx, func() {
		c.SetDeadline(time.Unix(1, 0)) //nolint:errcheck,gosec // a done ctx ends the call at once; a deadline not set leaves the ctx's own
	})
	defer stop()
	if !h.peerOf(c) {
		return false
	}
	if _, err := c.Write(req); err != nil {
		return false
	}
	r := bufio.NewReader(c)
	for n := 0; ; n++ {
		b, err := readNUL(r)
		if err != nil || n >= maxReplies {
			return false
		}
		rep, ok := replyOf(b)
		switch {
		case !ok:
			return false
		case rep.err == noRecord && n == 0 && !rep.continues:
			return true
		case rep.err != "" || rep.continues && !more || !each(rep.params):
			return false
		case !rep.continues:
			return true
		}
	}
}

// readNUL is the next reply of r, its NUL cut, an error past maxReplyBytes.
func readNUL(r *bufio.Reader) ([]byte, error) {
	var b bytes.Buffer
	for {
		chunk, err := r.ReadSlice(0)
		if b.Len()+len(chunk) > maxReplyBytes+1 {
			return nil, errReplyBound
		}
		b.Write(chunk)
		switch {
		case err == nil:
			return bytes.TrimSuffix(b.Bytes(), []byte{0}), nil
		case !errors.Is(err, bufio.ErrBufferFull):
			return nil, err
		}
	}
}

// errReplyBound is a reply past maxReplyBytes.
var errReplyBound = errors.New("trust: a userdb reply passes 16 MiB")

// peerOf says the peer of c, by SO_PEERCRED, is one h.peer trusts.
func (h userdbHost) peerOf(c net.Conn) bool {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return false
	}
	var cred *unix.Ucred
	var gerr error
	if err := raw.Control(func(fd uintptr) { cred, gerr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); err != nil || gerr != nil {
		return false
	}
	return h.peer(cred.Uid)
}
