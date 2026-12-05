package confine_test

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the rows run stat, ls and setfacl as other accounts or the runner's, which only a process can; the module has no runner
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/birdtable/go-files/confine"
)

// liveRow is what GO_FILES_GROUP_ROW names, "<folder> <group> <in> <out>": a new folder of this
// row's beneath the folder, which every account searches, the group, the account in it and the
// account in none of the runner's groups, with a run of a command as an account through sudo.
type liveRow struct {
	dir, group, in, out string
	root                *os.Root
	as                  func(account string, args ...string) error
}

// groupRow is the row GO_FILES_GROUP_ROW names, which CI's Linux jobs make. Where it is unset: in
// CI (GITHUB_ACTIONS=true), whose Linux jobs make the accounts, the row fails, as the name was
// dropped on its way; elsewhere, as on a run that made no accounts, it logs why, and ok is false.
func groupRow(t *testing.T) (row liveRow, ok bool) {
	t.Helper()
	named := os.Getenv("GO_FILES_GROUP_ROW") //nolint:forbidigo // cli.config.3: the folder, group and accounts CI's Linux jobs make before go test, kept by TestMain
	if named == "" {
		if os.Getenv("GITHUB_ACTIONS") == "true" { //nolint:forbidigo // cli.config.3: whether the run is CI's, whose Linux jobs make the accounts, kept by TestMain
			t.Fatal("GO_FILES_GROUP_ROW names no accounts in CI, whose Linux jobs make them: the name was dropped before the test")
		}
		// A skip fails the run (tests.admission.5), so the row logs and shows nothing here.
		t.Log("GO_FILES_GROUP_ROW names no accounts, which CI's Linux jobs make, so the row shows nothing")
		return liveRow{}, false
	}
	fields := strings.Fields(named)
	if len(fields) != 4 {
		t.Fatalf("GO_FILES_GROUP_ROW is %q, and wants a folder, a group and two accounts", named)
	}
	dir, err := os.MkdirTemp(fields[0], "row")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	as := func(account string, args ...string) error {
		return exec.CommandContext(t.Context(), "sudo", append([]string{"-n", "-u", account, "--"}, args...)...).Run() //nolint:gosec // G204: sudo as one of the two accounts CI made, running stat or ls on a path of this row's
	}
	row = liveRow{dir: dir, group: fields[1], in: fields[2], out: fields[3], root: root, as: as}
	if err := as(row.out, "stat", "--", dir); err != nil {
		t.Fatalf("stat of %s as %s, which every account searches: %v, and want it to pass", dir, row.out, err)
	}
	return row, true
}

// TestMkdirGroupLetsAnAccountInTheGroupSearchAndNoOtherOnLinux holds MkdirGroup with two other
// accounts, which CI's Linux jobs make and GO_FILES_GROUP_ROW names (groupRow). In a folder every
// account searches, MkdirGroup makes one folder for the group with 0o750 and one with 0o710, and a
// file in each. As in, sudo runs stat of each file, which passes, and ls of each folder, which
// passes for 0o750 alone; as out, stat of the folder above passes and stat of each file is refused.
//
// What it costs when this fails: the folder made for one group lets every account reach the
// socket in it, or the group's own account cannot reach it, and the service it serves fails.
func TestMkdirGroupLetsAnAccountInTheGroupSearchAndNoOtherOnLinux(t *testing.T) {
	t.Parallel()
	row, ok := groupRow(t)
	if !ok {
		return
	}
	for _, perm := range []fs.FileMode{0o750, 0o710} {
		name := fmt.Sprintf("g%o", perm)
		r, err := confine.MkdirGroup(row.root, name, row.group, perm)
		if err != nil {
			t.Fatalf("MkdirGroup for %q, %v: %v, and want it made", row.group, perm, err)
		}
		f, err := r.OpenFile("f", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			err = f.Chmod(0o644)
		}
		if err == nil {
			err = f.Close()
		}
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		folder := filepath.Join(row.dir, name)
		file := filepath.Join(folder, "f")
		if err := row.as(row.in, "stat", "--", file); err != nil {
			t.Errorf("stat of %s as %s, in the group %s: %v, and want it to pass", file, row.in, row.group, err)
		}
		if err := row.as(row.in, "ls", "--", folder); (err == nil) != (perm == 0o750) {
			t.Errorf("ls of %s, made %v, as %s, in the group %s: %v, and want it to pass for 0o750 alone", folder, perm, row.in, row.group, err)
		}
		if err := row.as(row.out, "stat", "--", file); err == nil {
			t.Errorf("stat of %s as %s, in none of the runner's groups: passed, and want it refused", file, row.out)
		}
	}
}

// TestMkdirGroupRefusesAFolderWithAPOSIXListOnLinux holds MkdirGroup's refusal of a POSIX list,
// with the accounts groupRow names. A default list for out (setfacl -d -m u:<out>:rx) is put on a
// folder every account searches; the folder MkdirGroup makes in it takes the list, and is refused
// with ErrOutside before it is given the group or a group bit, and out cannot list it. A last
// folder there already, made by MkdirGroup and then given a default list alone, is refused with
// ErrOutside too, and its mode is left as it was. Where the runner has no setfacl, the row writes
// the default list's attribute itself (setxattr).
//
// What it costs when this fails: a default list on the folder above names an account the folder's
// mode does not, the mode's group bits open the list's mask, and that account reaches the socket.
func TestMkdirGroupRefusesAFolderWithAPOSIXListOnLinux(t *testing.T) {
	t.Parallel()
	row, ok := groupRow(t)
	if !ok {
		return
	}
	above := filepath.Join(row.dir, "above")
	if err := os.Mkdir(above, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(above, 0o755); err != nil {
		t.Fatal(err)
	}
	defaultList(t, above, row.out)
	r, err := confine.MkdirGroup(row.root, "above/g", row.group, 0o750)
	if err == nil {
		r.Close()
	}
	if !errors.Is(err, confine.ErrOutside) || !strings.Contains(err.Error(), "system.posix_acl_access") {
		t.Errorf("MkdirGroup in a folder with a default list for %s: %v, and want ErrOutside naming the access list it took", row.out, err)
	}
	made := filepath.Join(above, "g")
	if fi, err := os.Stat(made); err != nil || fi.Mode() != fs.ModeDir|0o700 {
		t.Errorf("the folder refused: %v, %v, and want mode drwx------, no group bit set", fi, err)
	}
	if err := row.as(row.out, "ls", "--", made); err == nil {
		t.Errorf("ls of %s as %s, whom the folder above's default list names: passed, and want it refused", made, row.out)
	}

	r, err = confine.MkdirGroup(row.root, "last", row.group, 0o750)
	if err != nil {
		t.Fatalf("MkdirGroup of last: %v, and want it made", err)
	}
	r.Close()
	last := filepath.Join(row.dir, "last")
	defaultList(t, last, row.out)
	r, err = confine.MkdirGroup(row.root, "last", row.group, 0o750)
	if err == nil {
		r.Close()
	}
	if !errors.Is(err, confine.ErrOutside) || !strings.Contains(err.Error(), "system.posix_acl_default") {
		t.Errorf("MkdirGroup of last, there already with a default list alone: %v, and want ErrOutside naming it", err)
	}
	if fi, err := os.Stat(last); err != nil || fi.Mode()&fs.ModePerm != 0o750 {
		t.Errorf("the last folder refused: %v, %v, and want its mode -rwxr-x--- as it was", fi, err)
	}
}

// defaultList gives the folder at path a default POSIX list that lets account read and search what
// is made in it: by setfacl where the runner has it, else by writing the attribute (setxattr) in
// the kernel's form, a version and then each entry's tag, permission and id, in the tags' order.
func defaultList(t *testing.T, path, account string) {
	t.Helper()
	if _, err := exec.LookPath("setfacl"); err == nil {
		out, err := exec.CommandContext(t.Context(), "setfacl", "-d", "-m", "u:"+account+":rx", "--", path).CombinedOutput() //nolint:gosec // G204: setfacl on a folder of this row's, for one of the two accounts CI made
		if err != nil {
			t.Fatalf("setfacl -d on %s: %v: %s", path, err, out)
		}
		return
	}
	u, err := user.Lookup(account)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	const none = 0xffffffff // ACL_UNDEFINED_ID
	b := binary.LittleEndian.AppendUint32(nil, 2)
	for _, e := range [][3]uint32{{0x01, 7, none}, {0x02, 5, uint32(uid)}, {0x04, 5, none}, {0x10, 5, none}, {0x20, 5, none}} {
		b = binary.LittleEndian.AppendUint16(b, uint16(e[0]))
		b = binary.LittleEndian.AppendUint16(b, uint16(e[1]))
		b = binary.LittleEndian.AppendUint32(b, e[2])
	}
	if err := unix.Setxattr(path, "system.posix_acl_default", b, 0); err != nil {
		t.Fatalf("setxattr of a default list on %s: %v", path, err)
	}
}
