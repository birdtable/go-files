package trusttest_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test reads the mount's flags and CAP_SYS_ADMIN's bit by them

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/trust/trusttest"
)

// rowsTest is the test that holds BindRun's rows, run by TestBindRunMakesTheRunAgainsResultTheTests
// with rowsArg, one row a run, and by BindRun again in the namespace it makes; refusal is the
// setting a refused row has BindRun take the kernel to refuse a user namespace by.
const (
	rowsTest = "TestBindRunRows"
	rowsArg  = "trusttest-bindrun-rows"
	refusal  = "user.max_user_namespaces is 0, as the row says"
)

// mayMount is unshare's flags for a namespace where the row's run may mount; asRoot for one where
// it runs as root, in a mount namespace not its own, and asRootMayMount for one where it runs as
// root and may mount. rootSays is what BindRun says as root.
var (
	mayMount       = []string{"--user", "--map-current-user", "--mount", "--keep-caps"} //nolint:gochecknoglobals // the rows' unshare flags
	asRoot         = []string{"--user", "--map-root-user"}                              //nolint:gochecknoglobals // the rows' unshare flags
	asRootMayMount = []string{"--user", "--map-root-user", "--mount", "--keep-caps"}    //nolint:gochecknoglobals // the rows' unshare flags
)

const rootSays = "root may not bind: Bind mounts only in a namespace that maps no root"

// bindRunRows are BindRun's rows: each runs its test again in a namespace of its own, whatever this
// process may do, with no CAP_SYS_ADMIN where noCaps, taking the kernel to refuse a user namespace
// for refuse where it is not "", under CI where ci, and body is its body there. A plain row calls
// BindRun itself, which binds here where this process may mount and runs the test again where it
// may not; a here row's body is to run here. An unshare row's run is in the namespace unshare makes
// with those flags, and a tmpfs row's temp folders are on a tmpfs. sub, where not nil, runs after
// BindRun returns. want is the run's result, and says what its output holds.
var bindRunRows = []struct { //nolint:gochecknoglobals // the rows TestBindRunRows runs and TestBindRunMakesTheRunAgainsResultTheTests judges
	name, want, says, refuse       string
	ci, noCaps, plain, here, tmpfs bool
	unshare                        []string
	body                           func(t *testing.T, entry, dir string)
	sub                            func(t *testing.T)
}{
	// The name is a pattern unquoted: -test.run must quote it to match this row alone.
	{name: `pass(a|b)[c]+`, want: "pass", says: "the body ran in the run again", body: func(t *testing.T, entry, dir string) {
		t.Helper()
		judgeBound(t, entry, dir, unix.ST_NOSUID, 0)
		judgeRunAgain(t, `-test.run=^TestBindRunRows$/^pass\(a\|b\)\[c\]\+$`)
		t.Log("the body ran in the run again")
	}},
	{name: "fail", want: "fail", says: "the body failed in the run again", body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body failed in the run again")
	}},
	{name: "skip", want: "skip", says: "the body skipped in the run again", body: func(t *testing.T, _, _ string) {
		t.Helper()
		if trusttest.UnderCI() {
			t.Error("the run again takes itself to run under CI, and its parent started without CI")
		}
		t.Skip("the body skipped in the run again") //nolint:forbidigo // tests.admission.5: the row's run again skips, for its parent to skip with it; the run TestBindRunMakesTheRunAgainsResultTheTests judges is its own, not CI's
	}},
	{name: "skip-under-CI", want: "fail", says: "a skip fails", ci: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Skip("the body skipped in the run again, under CI") //nolint:forbidigo // tests.admission.5: the row's run again skips under CI, which BindRun is to fail; the run TestBindRunMakesTheRunAgainsResultTheTests judges is its own, not CI's
	}},
	{name: "sees-CI", want: "pass", says: "the run again sees CI", ci: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		if !trusttest.UnderCI() {
			t.Fatal("the run again does not take itself to run under CI, and its parent started under CI")
		}
		t.Log("the run again sees CI")
	}},
	{name: "no-caps", want: "fail", says: "which is to mount", noCaps: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran in a run again with no capability to mount")
	}},
	// Its parent may mount, in unshare's namespace, and runs the test again all the same: the body
	// is to run there alone, though here it could.
	{name: "body-not-in-parent", want: "pass", says: "the body ran in the run again, and not in its parent", unshare: mayMount, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Log("the body ran in the run again, and not in its parent")
	}},
	// Root binds nowhere, whether it may mount, in a mount namespace of its own, or not, nor in a
	// run again, which would map root: it skips saying so, and under CI fails.
	{name: "root", want: "skip", says: rootSays, unshare: asRoot, plain: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran as root, where Bind may not mount")
	}},
	{name: "root-under-CI", want: "fail", says: "run the test as an account not root; under CI that fails", unshare: asRoot, plain: true, ci: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran as root, where Bind may not mount, under CI")
	}},
	{name: "root-may-mount", want: "skip", says: rootSays, unshare: asRootMayMount, plain: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran as root that may mount, where Bind may not bind")
	}},
	{name: "root-may-mount-under-CI", want: "fail", says: "run the test as an account not root; under CI that fails", unshare: asRootMayMount, plain: true, ci: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran as root that may mount, where Bind may not bind, under CI")
	}},
	{name: "refused", want: "skip", says: "the kernel refuses this account a user namespace: " + refusal, refuse: refusal, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran where the kernel refuses a user namespace")
	}},
	{name: "refused-under-CI", want: "fail", says: "(" + refusal + "), and under CI, whose runner is to allow one, that fails", refuse: refusal, ci: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran where the kernel refuses a user namespace, under CI")
	}},
	{name: "in-place", want: "pass", says: "the body ran here, where this process may mount", unshare: mayMount, plain: true, here: true, body: func(t *testing.T, entry, dir string) {
		t.Helper()
		judgeBound(t, entry, dir, unix.ST_NOSUID, 0)
		if trusttest.InRerun() {
			t.Error("BindRun ran the test again, where this process may mount")
		}
		t.Log("the body ran here, where this process may mount")
	}},
	// In place a Bind that skips, as on a tmpfs temp folder, skips the test, but under CI fails it,
	// as in a run again.
	{name: "in-place-skip", want: "skip", says: "whose flags trust does not judge", unshare: mayMount, plain: true, tmpfs: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran where the temp folder is on a tmpfs")
	}},
	{name: "in-place-skip-under-CI", want: "fail", says: "where BindRun binds in place, and under CI", unshare: mayMount, plain: true, tmpfs: true, ci: true, body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Error("the body ran where the temp folder is on a tmpfs, under CI")
	}},
	// A subtest's BindRun, after the test's own, is run again for itself, and the test's own
	// result in its run again never stands for the subtest's: one whose body skips there skips here.
	{name: "subtest", want: "pass", says: "the subtest skipped here, as its body did in its run again", body: func(t *testing.T, _, _ string) {
		t.Helper()
		t.Log("the test's own body ran in its run again")
	}, sub: func(t *testing.T) {
		t.Helper()
		var st testing.TB
		t.Run("sub", func(t *testing.T) {
			st = t
			trusttest.BindRunHooked(t, trusttest.Nosuid, false, "", func(_, _ string) {
				t.Skip("the subtest's body skipped in its run again") //nolint:forbidigo // tests.admission.5: the row's subtest skips in its run again, for its parent to skip with it; the run TestBindRunMakesTheRunAgainsResultTheTests judges is its own, not CI's
			})
		})
		switch {
		case trusttest.InRerun():
		case !st.Skipped():
			t.Error("the subtest passed here, and its body skipped in its run again")
		default:
			t.Log("the subtest skipped here, as its body did in its run again")
		}
	}},
}

// TestBindRunRows holds BindRun's rows, which run only where TestBindRunMakesTheRunAgainsResultTheTests
// asks, or BindRun runs one again; in each, the body runs in the run again, and never in its parent.
func TestBindRunRows(t *testing.T) {
	t.Parallel()
	if !slices.Contains(os.Args, rowsArg) && !trusttest.InRerun() {
		t.Log("BindRun's rows run where TestBindRunMakesTheRunAgainsResultTheTests runs them")
		return
	}
	for _, r := range bindRunRows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			ran := false
			body := func(entry, dir string) {
				ran = true
				r.body(t, entry, dir)
			}
			if r.plain {
				trusttest.BindRun(t, trusttest.Nosuid, body)
			} else {
				trusttest.BindRunHooked(t, trusttest.Nosuid, r.noCaps, r.refuse, body)
			}
			switch {
			case r.here && !ran:
				t.Error("BindRun, where this process may mount, did not run the body here")
			case !r.here && ran && !trusttest.InRerun():
				t.Error("the body ran in the parent, outside the namespace made for it")
			}
			if r.sub != nil {
				r.sub(t)
			}
		})
	}
}

// BindRun runs the test that calls it again, alone, in a user and mount namespace of its own,
// where this process may not mount, and makes that run's result the test's; its body runs there
// and never here. The run again is given -test.run naming the test alone, quoted at each level,
// -test.count=1, this run's -test.v and -test.timeout, and no profile; one uid and one gid map line,
// setgroups denied, CAP_SYS_ADMIN alone; this process's environment and the marker, once, which
// carries CI. A run again that fails fails the test, one that skips skips it, saying why, unless
// under CI, where it fails, and one that still may not mount fails, never running again itself.
// Root that may not mount, and the kernel's refusal of a user namespace, skip saying why, naming
// the setting, but under CI they fail.
//
// What it costs when this fails: a test of a nosuid or noexec disk passes having run nothing, or
// runs its body on the host, outside the namespace, or skips under CI, or as root, where it is to
// run; or a run again runs other tests, or loops, or holds more than it needs.
func TestBindRunMakesTheRunAgainsResultTheTests(t *testing.T) {
	t.Parallel()
	if why := trusttest.Refused(); why != "" && !trusttest.UnderCI() {
		// A skip fails the run (tests.admission.5), so the test logs and shows nothing here; under
		// CI, whose runner is to allow a user namespace, the rows run and fail.
		t.Logf("the kernel refuses this account a user namespace, %s, so BindRun's rows show nothing", why)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tmp := diskTemp(t)
	for _, r := range bindRunRows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			args := []string{exe, "-test.run=^" + rowsTest + "$/^" + regexp.QuoteMeta(r.name) + "$", "-test.count=1", "-test.v=true",
				"-test.timeout=0", "-test.cpuprofile=" + filepath.Join(t.TempDir(), "cpu.out"), rowsArg}
			if r.unshare != nil {
				args = append(append([]string{"unshare"}, r.unshare...), args...)
			}
			cmd := exec.CommandContext(t.Context(), args[0], args[1:]...) //nolint:gosec // G204: this test binary, in unshare or not, running one row, its name quoted
			env := slices.DeleteFunc(cmd.Environ(), func(e string) bool {
				return strings.HasPrefix(e, "CI=") || strings.HasPrefix(e, trusttest.RerunVar+"=") || strings.HasPrefix(e, "TMPDIR=")
			})
			if r.tmpfs {
				env = append(env, "TMPDIR="+tmpfsTemp(t))
			} else {
				env = append(env, "TMPDIR="+tmp)
			}
			if r.ci {
				env = append(env, "CI=true")
			}
			cmd.Env = env
			childtest.Mark(t, cmd)
			out, err := cmd.CombinedOutput()
			got := "no row"
			switch name := rowsTest + "/" + r.name; {
			case err != nil:
				got = "fail"
			case strings.Contains(string(out), "--- SKIP: "+name+" "):
				got = "skip"
			case strings.Contains(string(out), "--- PASS: "+name+" "):
				got = "pass"
			}
			if got != r.want || !strings.Contains(string(out), r.says) {
				t.Errorf("the row %s, CI %v, gave %s (%v), and want %s, saying %q:\n%s", r.name, r.ci, got, err, r.want, r.says, out)
			}
		})
	}
}

// BindRun binds each Bound over an entry where the test runs, in a namespace of its own on a
// runner that may not mount, as CI's, and its body judges the mount there.
//
// What it costs when this fails: the nosuid and noexec tests that use BindRun skip, or fail, on a
// runner where they are to run.
func TestBindRunBindsEachBoundWhereTheTestRuns(t *testing.T) {
	t.Setenv("TMPDIR", diskTemp(t))
	for _, c := range []struct { //nolint:paralleltest // serial: the rows run under the test's TMPDIR
		name     string
		how      trusttest.Bound
		set, not int64
	}{
		{"nosuid", trusttest.Nosuid, unix.ST_NOSUID, 0},
		{"noexec and nodev without nosuid", trusttest.NoexecWithoutNosuid, unix.ST_NOEXEC | unix.ST_NODEV, unix.ST_NOSUID},
	} {
		t.Run(c.name, func(t *testing.T) {
			trusttest.BindRun(t, c.how, func(entry, dir string) { judgeBound(t, entry, dir, c.set, c.not) })
		})
	}
}

// tmpfsTemp is a folder of the test's on /dev/shm, a tmpfs, whose flags trust does not judge, for
// a row whose Bind is to skip; a /dev/shm that is no tmpfs fails the test.
func tmpfsTemp(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("/dev/shm", "bindrun-")
	if err != nil {
		t.Fatalf("a folder on /dev/shm, for a temp folder on a tmpfs: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(d); err != nil {
			t.Errorf("remove %s: %v", d, err)
		}
	})
	var sf unix.Statfs_t
	if err := unix.Statfs(d, &sf); err != nil || sf.Type != unix.TMPFS_MAGIC {
		t.Fatalf("%s is on no tmpfs (%v), and the row wants one", d, err)
	}
	return d
}

// judgeRunAgain fails t unless this process is a run again BindRun started with run as its
// -test.run and this file's other flags alone, one map line each for its uid and gid, setgroups
// denied, CAP_SYS_ADMIN its one capability, and the marker once in its environment.
func judgeRunAgain(t *testing.T, run string) {
	t.Helper()
	if !trusttest.InRerun() {
		t.Fatal("the body ran outside a run again")
	}
	want := []string{run, "-test.count=1", "-test.v=true", "-test.timeout=0s"}
	if got := os.Args[1:]; !slices.Equal(got, want) {
		t.Errorf("the run again's arguments are %q, and want %q", got, want)
	}
	for f, id := range map[string]int{"/proc/self/uid_map": os.Getuid(), "/proc/self/gid_map": os.Getgid()} { //nolint:forbidigo // arch.ports.24: trust is the library that covers it; the test reads this account's own ids, which the run again's maps are to name alone
		b, err := os.ReadFile(f)
		n := strconv.Itoa(id)
		if lines := strings.Split(strings.TrimSpace(string(b)), "\n"); err != nil || len(lines) != 1 || !slices.Equal(strings.Fields(lines[0]), []string{n, n, "1"}) {
			t.Errorf("%s is %q (%v), and want the one line %s %s 1", f, b, err, n, n)
		}
	}
	if b, err := os.ReadFile("/proc/self/setgroups"); err != nil || strings.TrimSpace(string(b)) != "deny" {
		t.Errorf("/proc/self/setgroups is %q (%v), and want deny", b, err)
	}
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(status)) {
		if k, v, ok := strings.Cut(line, ":"); ok && (k == "CapEff" || k == "CapPrm") {
			if n, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64); err != nil || n != 1<<unix.CAP_SYS_ADMIN {
				t.Errorf("%s is %s, and want CAP_SYS_ADMIN alone", k, strings.TrimSpace(v))
			}
		}
	}
	env, err := os.ReadFile("/proc/self/environ")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(slices.DeleteFunc(strings.Split(string(env), "\x00"), func(e string) bool { return !strings.HasPrefix(e, trusttest.RerunVar+"=") })); n != 1 {
		t.Errorf("the run again's environment holds %s %d times, and want once", trusttest.RerunVar, n)
	}
}
