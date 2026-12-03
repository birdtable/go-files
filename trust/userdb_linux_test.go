package trust

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// udRoot is a root for one row of the userdb: a folder of this account's in /tmp, short enough for
// a socket's name below it to fit the kernel's 108 bytes, that the default Who passes, with
// etc/nsswitch.conf naming systemd for passwd and group, the account user1 (1000) in etc/passwd and
// its group in etc/group unless group is false, and this machine's id.
func udRoot(t *testing.T, group bool) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("run as root, which every rule trusts: the test tier runs as an account that is not root")
	}
	tmp, err := filepath.EvalSymlinks("/tmp")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(tmp, "ud")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Path(root, Folder, Who{}); err != nil {
		t.Fatalf("the row's own root does not pass, so no row here says anything: %v", err)
	}
	gr := "root:x:0:\n"
	if group {
		gr = grUser1
	}
	id, _ := thisMachine()
	put(t, root, "etc/nsswitch.conf", "passwd: files systemd\ngroup: files [SUCCESS=merge] systemd\nshadow: files\n")
	put(t, root, "etc/passwd", pwUser1)
	put(t, root, "etc/group", gr)
	put(t, root, "etc/machine-id", id+"\n")
	return root
}

// dirs makes each folder of rel below root that is not there, 0755 whatever the umask.
func dirs(t *testing.T, root, rel string) {
	t.Helper()
	p := root
	for name := range strings.SplitSeq(rel, "/") {
		p = filepath.Join(p, name)
		if err := os.Mkdir(p, 0o755); err == nil {
			if err := os.Chmod(p, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if !errors.Is(err, fs.ErrExist) {
			t.Fatal(err)
		}
	}
}

// put writes body to rel below root, 0644, making its folders.
func put(t *testing.T, root, rel, body string) {
	t.Helper()
	dirs(t, root, filepath.Dir(rel))
	p := filepath.Join(root, rel)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
}

// symlink makes rel below root a link to target, making its folders.
func symlink(t *testing.T, root, rel, target string) {
	t.Helper()
	dirs(t, root, filepath.Dir(rel))
	if err := os.Symlink(target, filepath.Join(root, rel)); err != nil {
		t.Fatal(err)
	}
}

// chmod sets rel below root to perm.
func chmod(t *testing.T, root, rel string, perm os.FileMode) {
	t.Helper()
	if err := os.Chmod(filepath.Join(root, rel), perm); err != nil {
		t.Fatal(err)
	}
}

// answer is a fake service's reply to one call: each reply's JSON, in order, from the method's
// last name, its parameters and whether it asked for more.
type answer func(method string, params map[string]any, more bool) []string

// serve runs a fake service of the userdb at run/systemd/userdb/name below root, answering each
// call as answer says, until the test ends.
func serve(t *testing.T, root, name string, a answer) {
	t.Helper()
	dirs(t, root, "run/systemd/userdb")
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "unix", filepath.Join(root, "run/systemd/userdb", name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go converse(c, a)
		}
	}()
}

// converse answers each call on c as a says, until c ends.
func converse(c net.Conn, a answer) {
	defer c.Close() // the fake service's end of a call; the test reads the other
	r := bufio.NewReader(c)
	for {
		b, err := r.ReadBytes(0)
		if err != nil {
			return
		}
		var req struct {
			Method     string         `json:"method"`
			Parameters map[string]any `json:"parameters"`
			More       bool           `json:"more"`
		}
		if json.Unmarshal(b[:len(b)-1], &req) != nil {
			return
		}
		for _, rep := range a(strings.TrimPrefix(req.Method, "io.systemd.UserDatabase."), req.Parameters, req.More) {
			if _, err := c.Write([]byte(rep + "\x00")); err != nil {
				return
			}
		}
	}
}

// holding is a service that holds the user and group records, as JSON, and the memberships, and
// answers each call as systemd's services do: each record the call's keys match, every one where
// it asked for more and the first where not, or NoRecordFound.
func holding(users, groups []string, members ...[2]string) answer {
	return func(method string, params map[string]any, more bool) []string {
		var out []string
		match := func(rec, idKey, nameKey string) bool {
			var r map[string]any
			if json.Unmarshal([]byte(rec), &r) != nil {
				return false
			}
			for _, k := range []string{idKey, nameKey} {
				if v, ok := params[k]; ok && r[k] != v {
					return false
				}
			}
			return true
		}
		switch method {
		case "GetUserRecord":
			for _, r := range users {
				if match(r, "uid", "userName") {
					out = append(out, `{"parameters":{"record":`+r+`,"incomplete":false}`)
				}
			}
		case "GetGroupRecord":
			for _, r := range groups {
				if match(r, "gid", "groupName") {
					out = append(out, `{"parameters":{"record":`+r+`,"incomplete":false}`)
				}
			}
		case "GetMemberships":
			for _, m := range members {
				if (params["userName"] == nil || params["userName"] == m[0]) && (params["groupName"] == nil || params["groupName"] == m[1]) {
					out = append(out, `{"parameters":{"userName":"`+m[0]+`","groupName":"`+m[1]+`"}`)
				}
			}
		}
		return replies(out, more)
	}
}

// replies ends each reply, one where more is false, every one with continues but the last where
// it is true, or NoRecordFound where there is none.
func replies(out []string, more bool) []string {
	if len(out) == 0 {
		return []string{`{"error":"io.systemd.UserDatabase.NoRecordFound"}`}
	}
	if !more {
		out = out[:1]
	}
	for i := range out {
		if i < len(out)-1 {
			out[i] += `,"continues":true}`
		} else {
			out[i] += `}`
		}
	}
	return out
}

// mine is a fake service's own user1 and its group, mineRealm that user1 at the realm corp; theirs
// a user2 whose primary group is user1's.
const (
	mineUser   = `{"userName":"user1","uid":1000,"gid":1000}`
	mineGroup  = `{"groupName":"user1","gid":1000}`
	mineRealm  = `{"userName":"user1","uid":1000,"gid":1000,"realm":"corp"}`
	theirsUser = `{"userName":"user2","uid":1001,"gid":1000}`
)

// What it costs when this fails: OwnGroupContext answers ok for a group a record of systemd's userdb
// gives another account, or that only a record nss-systemd never returns names the account's, or
// reads a drop-in, a service or a link another account can change, and a program that lets the
// group in lets in another account; or it answers not ok where every record is the account's own.
func TestOwnGroupContextReadsTheUserdbAsSystemdDoesAndRefusesWhatItCannotTrust(t *testing.T) {
	t.Parallel()
	euid := uint32(os.Geteuid())
	type row struct {
		name  string
		group bool                            // the account's group in etc/group
		plant func(t *testing.T, root string) // the row's drop-ins, links and services
		root  bool                            // trust uid 0 alone for each socket and peer, as a program does
		wait  time.Duration                   // the ctx's deadline, 10 s where none is given
		ok    bool
	}
	rows := []row{
		{name: "files alone, with nothing of the userdb there", group: true, ok: true},
		{name: "the group only in a drop-in named by its name", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/user1.group", mineGroup)
		}},
		{name: "the group in a drop-in masked by a link to /dev/null in a folder before it", plant: func(t *testing.T, root string) {
			t.Helper()
			symlink(t, root, "etc/userdb/1000.group", "/dev/null")
			put(t, root, "usr/lib/userdb/1000.group", mineGroup)
		}},
		{name: "another account of the gid in a drop-in masked before it, read all the same", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			symlink(t, root, "etc/userdb/user2.user", "/dev/null")
			put(t, root, "usr/lib/userdb/user2.user", theirsUser)
		}},
		{name: "the group in two drop-ins of one name, the first with the account as its member", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.group", `{"groupName":"user1","gid":1000,"members":["user1"]}`)
			put(t, root, "usr/lib/userdb/1000.group", mineGroup)
		}, ok: true},
		{name: "the group in a drop-in that is a link to a file in a folder held", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "store/g", mineGroup)
			symlink(t, root, "etc/userdb/1000.group", filepath.Join(root, "store/g"))
		}, ok: true},
		{name: "a drop-in folder that is a link to a folder held", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "store/userdb/1000.group", mineGroup)
			symlink(t, root, "etc/userdb", filepath.Join(root, "store/userdb"))
		}, ok: true},
		{name: "a drop-in folder that is a link to a folder followed, another account of the gid there", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "store/userdb/user2.user", theirsUser)
			symlink(t, root, "etc/userdb", "../store/userdb")
		}},
		{name: "a link's target in a folder its group can write", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "store/g", mineGroup)
			chmod(t, root, "store", 0o775)
			symlink(t, root, "etc/userdb/1000.group", filepath.Join(root, "store/g"))
		}},
		{name: "a drop-in that is a link through a link and .., another account of the gid where the kernel goes", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			dirs(t, root, "store/b/c")
			put(t, root, "store/b/x.user", theirsUser)
			put(t, root, "store/a/x.user", `{"userName":"user2","uid":1001,"gid":1001}`)
			symlink(t, root, "store/a/sub", filepath.Join(root, "store/b/c"))
			symlink(t, root, "etc/userdb/1001.user", root+"/store/a/sub/../x.user")
		}},
		{name: "the group only in a drop-in that is a link to .. below a file", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "store/f", "")
			put(t, root, "store/g", mineGroup)
			symlink(t, root, "etc/userdb/1000.group", root+"/store/f/../g")
		}},
		{name: "the group only in a drop-in by its gid with a status section", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.group", `{"groupName":"user1","gid":1000,"status":{}}`)
		}},
		{name: "the group only in a drop-in by its gid with a secret section", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.group", `{"groupName":"user1","gid":1000,"secret":{}}`)
		}},
		{name: "the group only in a drop-in by its gid with a privileged section and no password", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.group", `{"groupName":"user1","gid":1000,"privileged":{}}`)
		}},
		{name: "the group only in a drop-in by its gid with a status of null", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.group", `{"groupName":"user1","gid":1000,"status":null}`)
		}},
		{name: "the account only in a drop-in by its uid", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/passwd", "root:x:0:0:root:/root:/bin/sh\n")
			put(t, root, "etc/userdb/1000.user", mineUser)
		}, ok: true},
		{name: "the account only in a drop-in by its uid with a status section", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/passwd", "root:x:0:0:root:/root:/bin/sh\n")
			put(t, root, "etc/userdb/1000.user", `{"userName":"user1","uid":1000,"gid":1000,"status":{}}`)
		}},
		{name: "the account only in a drop-in by its uid with a privileged section", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/passwd", "root:x:0:0:root:/root:/bin/sh\n")
			put(t, root, "etc/userdb/1000.user", `{"userName":"user1","uid":1000,"gid":1000,"privileged":{}}`)
		}},
		{name: "a folder above a drop-in folder its group can write", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "usr/lib/userdb/1000.group", mineGroup)
			chmod(t, root, "usr", 0o775)
		}},
		{name: "a drop-in folder not there, below a folder its group can write", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			dirs(t, root, "usr/local/lib")
			chmod(t, root, "usr/local/lib", 0o775)
		}},
		{name: "a drop-in folder others can write", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "run/userdb/1000.group", mineGroup)
			chmod(t, root, "run/userdb", 0o777)
		}},
		{name: "a drop-in others can write", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.group", mineGroup)
			chmod(t, root, "etc/userdb/1000.group", 0o666)
		}},
		{name: "a user record with no uid", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/user2.user", `{"userName":"user2","gid":1001}`)
		}},
		{name: "a group record with no gid", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/staff.group", `{"groupName":"staff"}`)
		}},
		{name: "a drop-in whose name is another id than its record's", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1001.group", mineGroup)
		}},
		{name: "the group only in a drop-in named by its gid with a leading 0", plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/01000.group", mineGroup)
		}},
		{name: "two records of the account that disagree on its gid", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.user", `{"userName":"user1","uid":1000,"gid":1001}`)
		}},
		{name: "another account given the gid for this machine alone", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			id, _ := thisMachine()
			put(t, root, "usr/lib/userdb/user2.user", `{"userName":"user2","uid":1001,"perMachine":[{"matchMachineId":"`+id+`","gid":1000}]}`)
		}},
		{name: "another account given the gid for another machine alone", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "usr/lib/userdb/user2.user", `{"userName":"user2","uid":1001,"perMachine":[{"matchMachineId":"`+strings.Repeat("01", 16)+`","gid":1000}]}`)
		}, ok: true},
		{name: "a membership of another account in the group", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/user2:user1.membership", "")
		}},
		{name: "a membership whose stem is not one user:group", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/user1.membership", "")
		}},
		{name: "the account's own membership in its group", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/user1:user1.membership", "")
		}, ok: true},
		{name: "the group's .group-privileged by gid with a password", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/1000.group-privileged", `{"privileged":{"hashedPassword":["$6$a$b"]}}`)
		}},
		{name: "the group's .group-privileged by name with a password", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/user1.group-privileged", `{"privileged":{"hashedPassword":["$6$a$b"]}}`)
		}},
		{name: "the group's .group-privileged by name with a locked password", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "etc/userdb/user1.group-privileged", `{"privileged":{"hashedPassword":["!$6$a$b"]}}`)
		}, ok: true},
		{name: "the group's .group-privileged unreadable", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "run/userdb/1000.group-privileged", `{"privileged":{}}`)
			chmod(t, root, "run/userdb/1000.group-privileged", 0)
		}},
		{name: "another group's .group-privileged and a .user-privileged, each unreadable", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "run/userdb/staff.group-privileged", `{"privileged":{}}`)
			put(t, root, "run/userdb/1000.user-privileged", `{"privileged":{}}`)
			chmod(t, root, "run/userdb/staff.group-privileged", 0)
			chmod(t, root, "run/userdb/1000.user-privileged", 0)
		}, ok: true},

		{name: "the group only in Home's records", plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", holding([]string{mineUser}, []string{mineGroup}))
		}, ok: true},
		{name: "the account at a realm in Home's records, and a drop-in membership of another account in its name at the realm", plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", holding([]string{mineRealm}, []string{mineGroup}))
			put(t, root, "etc/userdb/user2:user1@corp"+".membership", "") // stem and suffix apart: a membership, not an address
		}},
		{name: "the account at a realm in Home's records, and another account whose memberOf names it at the realm", plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", holding([]string{mineRealm}, []string{mineGroup}))
			put(t, root, "etc/userdb/user2.user", `{"userName":"user2","uid":1001,"gid":1001,"memberOf":["user1@corp"]}`)
		}},
		{name: "the group only in DynamicUser's records", plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.DynamicUser", holding([]string{mineUser}, []string{mineGroup}))
		}, ok: true},
		{name: "the group only in the Multiplexer's records", plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Multiplexer", holding([]string{mineUser}, []string{mineGroup}))
		}},
		{name: "the group only in the DropIn service's records", plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.DropIn", holding(nil, []string{mineGroup}))
		}},
		{name: "the group only in the NameServiceSwitch service's records", plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.NameServiceSwitch", holding(nil, []string{mineGroup}))
		}},
		{name: "another account of the gid among DynamicUser's", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.DynamicUser", holding([]string{theirsUser}, nil))
		}},
		{name: "another account's membership among the Multiplexer's", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Multiplexer", holding(nil, nil, [2]string{"user2", "user1"}))
		}},
		{name: "Machine and NamespaceResource with no record", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Machine", holding(nil, nil))
			serve(t, root, "io.systemd.NamespaceResource", holding(nil, nil))
		}, ok: true},
		{name: "Machine with a user of the uid whose gid is not 65534", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Machine", holding([]string{mineUser}, nil))
		}},
		{name: "NamespaceResource with a group of the gid with a member", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.NamespaceResource", holding(nil, []string{`{"groupName":"user1","gid":1000,"members":["user1"]}`}))
		}},
		{name: "a service that answers another uid than it was asked", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", func(method string, _ map[string]any, more bool) []string {
				if method == "GetUserRecord" && !more {
					return replies([]string{`{"parameters":{"record":{"userName":"user9","uid":1009}}`}, false)
				}
				return replies(nil, more)
			})
		}},
		{name: "a service that answers an error", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", func(string, map[string]any, bool) []string {
				return []string{`{"error":"io.systemd.UserDatabase.ServiceNotAvailable"}`}
			})
		}},
		{name: "a service that continues where no more was asked", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", func(method string, _ map[string]any, more bool) []string {
				if method == "GetUserRecord" && !more {
					return []string{`{"parameters":{"record":` + mineUser + `},"continues":true}`, `{"parameters":{"record":` + mineUser + `}}`}
				}
				return replies(nil, more)
			})
		}},
		{name: "a service that never answers, by the deadline", group: true, wait: 300 * time.Millisecond, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", func(string, map[string]any, bool) []string {
				<-t.Context().Done()
				return nil
			})
		}},
		{name: "a socket of a service not in the table", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Other", holding(nil, nil))
		}},
		{name: "a plain file in the services' folder", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			put(t, root, "run/systemd/userdb/io.systemd.Home", "")
		}},
		{name: "the services' folder its group can write", group: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", holding(nil, nil))
			chmod(t, root, "run/systemd/userdb", 0o775)
		}},
		{name: "a service's socket and peer not root's", group: true, root: true, plant: func(t *testing.T, root string) {
			t.Helper()
			serve(t, root, "io.systemd.Home", holding(nil, nil))
		}},
	}
	for _, folder := range dropinFolders() {
		rows = append(rows,
			row{name: "the group only in " + folder + ", by its gid", plant: func(t *testing.T, root string) {
				t.Helper()
				put(t, root, folder+"/1000.group", mineGroup)
			}, ok: true},
			row{name: "another account of the gid in " + folder, group: true, plant: func(t *testing.T, root string) {
				t.Helper()
				put(t, root, folder+"/user2.user", theirsUser)
			}},
		)
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root := udRoot(t, c.group)
			if c.plant != nil {
				c.plant(t, root)
			}
			peer := func(uid uint32) bool { return uid == euid }
			if c.root {
				peer = func(uid uint32) bool { return uid == 0 }
			}
			wait := c.wait
			if wait == 0 {
				wait = 10 * time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), wait)
			defer cancel()
			start := time.Now()
			gid, ok, err := ownGroupContextAt(ctx, newUserdbHost(root, Who{}, peer), 1000)
			want := uint32(0)
			if c.ok {
				want = 1000
			}
			if gid != want || ok != c.ok || err != nil {
				t.Errorf("%d, %t, %v, and want %d, %t, nil", gid, ok, err, want, c.ok)
			}
			if since := time.Since(start); since > wait+5*time.Second {
				t.Errorf("it answered %s after a deadline of %s", since, wait)
			}
		})
	}
}

// What it costs when this fails: OwnGroupContext on a Linux host errs, outlives its deadline, or
// answers a group that is not the account's effective one.
func TestOwnGroupContextOnThisMachineIsTheEffectiveGroupOrNoneByItsDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	gid, ok, err := OwnGroupContext(ctx)
	if err != nil || ok && int64(gid) != int64(os.Getegid()) || !ok && gid != 0 {
		t.Errorf("%d, %t, %v, and want the effective group %d with true, or 0 and false, and nil", gid, ok, err, os.Getegid())
	}
	if ctx.Err() != nil {
		t.Errorf("it answered after its deadline: %v", ctx.Err())
	}
}
