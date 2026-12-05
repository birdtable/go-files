package confine_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the row runs stat and ls as two other accounts through sudo, which only a process can; the module has no runner
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// TestMkdirGroupLetsAnAccountInTheGroupSearchAndNoOtherOnLinux holds MkdirGroup with two other
// accounts, which CI's Linux jobs make and GO_FILES_GROUP_ROW names with a folder of the runner's
// beneath /run and the group: "<folder> <group> <in> <out>", the account in being in the group and
// the account out in none of the runner's. In a folder every account searches, MkdirGroup makes
// one folder for the group with 0o750 and one with 0o710, and a file in each. As in, sudo runs
// stat of each file, which passes, and ls of each folder, which passes for 0o750 alone; as out,
// stat of the folder above passes and stat of each file is refused. Where GO_FILES_GROUP_ROW is
// unset: in CI (GITHUB_ACTIONS=true), whose Linux jobs make the accounts, the row fails, as the
// name was dropped on its way; elsewhere, as on a run that made no accounts, it logs why and shows
// nothing.
//
// What it costs when this fails: the folder made for one group lets every account reach the
// socket in it, or the group's own account cannot reach it, and the service it serves fails.
func TestMkdirGroupLetsAnAccountInTheGroupSearchAndNoOtherOnLinux(t *testing.T) {
	t.Parallel()
	row := os.Getenv("GO_FILES_GROUP_ROW") //nolint:forbidigo // cli.config.3: the folder, group and accounts CI's Linux jobs make before go test, kept by TestMain
	if row == "" {
		if os.Getenv("GITHUB_ACTIONS") == "true" { //nolint:forbidigo // cli.config.3: whether the run is CI's, whose Linux jobs make the accounts, kept by TestMain
			t.Fatal("GO_FILES_GROUP_ROW names no accounts in CI, whose Linux jobs make them: the name was dropped before the test")
		}
		// A skip fails the run (tests.admission.5), so the row logs and shows nothing here.
		t.Log("GO_FILES_GROUP_ROW names no accounts, which CI's Linux jobs make, so the row shows nothing")
		return
	}
	fields := strings.Fields(row)
	if len(fields) != 4 {
		t.Fatalf("GO_FILES_GROUP_ROW is %q, and wants a folder, a group and two accounts", row)
	}
	base, group, in, out := fields[0], fields[1], fields[2], fields[3]
	dir, err := os.MkdirTemp(base, "row")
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
	defer root.Close()
	as := func(account string, args ...string) error {
		return exec.CommandContext(t.Context(), "sudo", append([]string{"-n", "-u", account, "--"}, args...)...).Run() //nolint:gosec // G204: sudo as one of the two accounts CI made, running stat or ls on a path of this row's
	}
	if err := as(out, "stat", "--", dir); err != nil {
		t.Fatalf("stat of %s as %s, which every account searches: %v, and want it to pass", dir, out, err)
	}
	for _, perm := range []fs.FileMode{0o750, 0o710} {
		name := fmt.Sprintf("g%o", perm)
		r, err := confine.MkdirGroup(root, name, group, perm)
		if err != nil {
			t.Fatalf("MkdirGroup for %q, %v: %v, and want it made", group, perm, err)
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
		folder := filepath.Join(dir, name)
		file := filepath.Join(folder, "f")
		if err := as(in, "stat", "--", file); err != nil {
			t.Errorf("stat of %s as %s, in the group %s: %v, and want it to pass", file, in, group, err)
		}
		if err := as(in, "ls", "--", folder); (err == nil) != (perm == 0o750) {
			t.Errorf("ls of %s, made %v, as %s, in the group %s: %v, and want it to pass for 0o750 alone", folder, perm, in, group, err)
		}
		if err := as(out, "stat", "--", file); err == nil {
			t.Errorf("stat of %s as %s, in none of the runner's groups: passed, and want it refused", file, out)
		}
	}
}
