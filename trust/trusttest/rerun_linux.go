package trusttest

import (
	"bytes"
	"errors"
	"flag" //nolint:depguard // cli.config.7: BindRun parses no flag; it reads the test binary's -test.v and -test.timeout, which the testing package parsed, to give them to its run again
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; os/exec takes the run again's namespaces, maps and capability as a syscall.SysProcAttr
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; BindRun reads the mount namespace's owner and the errno of a refused clone by them
)

// rerunVar marks the child BindRun starts, which never runs a test again: its value is "1:" where
// the parent started under CI, "0:" where not, then the full name of the test it was run for, a
// newline, which no test's name holds, and the file the child writes that test's result to.
const rerunVar = "GO_FILES_TRUSTTEST_BINDRUN"

// start is what this process started with, as BindRun reads it: whether it is a BindRun's child,
// whether it runs under CI, as CI said where it started or, in a child, its marker, and, in a
// child, the test it was run for and the file that test's result goes to.
type start struct {
	child bool
	ci    bool
	name  string
	out   string
}

// started is this process's start, read as the package is initialised, before a TestMain's
// testkit takes CI and the marker out of the environment.
var started = startOf(os.Getenv) //nolint:gochecknoglobals,forbidigo // cli.config.3: read once, at init, before a TestMain takes CI and BindRun's marker out of the environment; trusttest has no config package

// again is what a test of the package changes in BindRun, read only under testing.Testing():
// rerun runs the test again in a namespace of its own though this process may mount, noCaps
// gives that run again no CAP_SYS_ADMIN, so it may not mount there, and refuse, where not "", is
// the setting by which BindRun takes the kernel to refuse this account a user namespace.
type again struct {
	rerun, noCaps bool
	refuse        string
}

// reran holds each test this process's BindRun ran again, until the test ends, so a later BindRun
// of the same test runs nothing: the child ran the whole test.
var reran sync.Map //nolint:gochecknoglobals // the tests of one process share it, as they share the process

// startOf is the start getenv says: a child where rerunVar is set, whatever its value, so a marker
// malformed never leads to a run again.
func startOf(getenv func(string) string) start {
	if v := getenv(rerunVar); v != "" {
		ci, rest, _ := strings.Cut(v, ":")
		name, out, _ := strings.Cut(rest, "\n")
		return start{child: true, ci: ci == "1", name: name, out: out}
	}
	return start{ci: getenv("CI") != ""}
}

// rerun is whether the test is done with in this process, run again in a namespace of its own and
// its result made t's, body never reached here. In the child it is false: there it records t's
// result at t's end for the parent where t is the test the child was run for, and any other test,
// as a subtest of it, binds there and records nothing. It is false too where this process may
// mount already, in which BindRun binds here, as Bind does. Where it is false a skip under CI fails
// t at its end, so under CI no BindRun test ends skipped. Root binds nowhere: Bind mounts only in a namespace that maps no root,
// where trust's Who.Overflow holds, and root's namespace maps root, whether it may mount there or
// not, as would a run again's, which maps root's uid, 0. So root fails the test under CI and skips
// it elsewhere, saying why, as a kernel's refusal does, before it is asked whether it may mount.
// h.again changes it, for a test of the package.
func rerun(t testing.TB, h hook) bool {
	t.Helper()
	if started.child && t.Name() == started.name {
		t.Cleanup(func() { record(t) }) // before Bind's own, so after them: its unmount's failure is the test's
		return false
	}
	if started.child {
		t.Cleanup(func() { skipFails(t) }) // a test the child was not run for records nothing
		return false
	}
	if _, done := reran.Load(t); done {
		return true
	}
	if os.Getuid() == 0 { //nolint:forbidigo // arch.ports.24: trust is this library; root's namespace, and a run again's, maps root, which Bind refuses
		unable(t, "root may not bind: Bind mounts only in a namespace that maps no root, where trust.Who.Overflow holds, and root's maps root, as a run again's would; run the test as an account not root")
	}
	if forced := h.again.rerun && testing.Testing(); !forced && mountable() {
		t.Cleanup(func() { skipFails(t) }) // before Bind's own, so after them, as a Bind's skip is
		return false
	}
	why := refused()
	if h.again.refuse != "" && testing.Testing() {
		why = h.again.refuse
	}
	if why != "" {
		refuse(t, why)
	}
	reran.Store(t, true)
	t.Cleanup(func() { reran.Delete(t) })
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("trusttest.BindRun: the test binary: %v", err)
	}
	out := filepath.Join(t.TempDir(), "bindrun-result")
	ci := "0"
	if started.ci {
		ci = "1"
	}
	cmd := exec.CommandContext(t.Context(), exe, runArgs(t.Name(), flag.Lookup)...) //nolint:gosec,forbidigo // G204, cli.process.1: this test binary again, running the calling test alone, its name quoted
	cmd.Env = append(os.Environ(), rerunVar+"="+ci+":"+t.Name()+"\n"+out)           //nolint:forbidigo // cli.config.3: the run again's environment is this process's and the marker, no more
	cmd.SysProcAttr = attr(h.again.noCaps && testing.Testing())
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	if err = cmd.Start(); errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOSPC) {
		refuse(t, "clone of a user namespace: "+errnoOf(err)+", "+err.Error())
	} else if err != nil {
		t.Fatalf("trusttest.BindRun: start %s again in a user and mount namespace of its own: %v", exe, err)
	}
	werr := cmd.Wait()
	res, rerr := os.ReadFile(out) //nolint:gosec // G304: the file BindRun named, in the test's own temp folder, for the run again's result
	report(t, string(res), rerr, werr, b.String())
	return true
}

// attr is the child's: a user and a mount namespace of its own, which maps this account's uid and
// gid alone, setgroups denied, and CAP_SYS_ADMIN in that namespace, kept through its exec, and no
// other capability; with noCaps, none. Root makes no child: its map would name uid 0.
func attr(noCaps bool) *syscall.SysProcAttr {
	uid, gid := os.Getuid(), os.Getgid() //nolint:forbidigo // arch.ports.24: trust is this library; the run again's maps name this account's own uid and gid, and no other
	a := &syscall.SysProcAttr{
		Cloneflags:                 syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
		UidMappings:                []syscall.SysProcIDMap{{ContainerID: uid, HostID: uid, Size: 1}},
		GidMappings:                []syscall.SysProcIDMap{{ContainerID: gid, HostID: gid, Size: 1}},
		GidMappingsEnableSetgroups: false,
		AmbientCaps:                []uintptr{unix.CAP_SYS_ADMIN},
	}
	if noCaps {
		a.AmbientCaps = nil
	}
	return a
}

// runArgs is the child's arguments for the test named name: -test.run naming it alone, anchored and
// quoted at each level, -test.count=1, and this run's -test.v and -test.timeout, as lookup gives
// them; no profile, coverage or output file of this run's, which the child would write over.
func runArgs(name string, lookup func(string) *flag.Flag) []string {
	levels := strings.Split(name, "/")
	for i, l := range levels {
		levels[i] = "^" + regexp.QuoteMeta(l) + "$"
	}
	args := []string{"-test.run=" + strings.Join(levels, "/"), "-test.count=1"}
	for _, f := range []string{"test.v", "test.timeout"} {
		if fl := lookup(f); fl != nil {
			args = append(args, "-"+f+"="+fl.Value.String())
		}
	}
	return args
}

// report makes the child's result t's: res is what it recorded, rerr the read's error, werr its
// wait's, and out what it printed.
func report(t testing.TB, res string, rerr, werr error, out string) {
	t.Helper()
	const run = "trusttest.BindRun: the test, run again in a user and mount namespace of its own,"
	switch {
	case werr != nil || res == "fail":
		t.Fatalf("%s failed (%v):\n%s", run, werr, out)
	case rerr != nil:
		t.Fatalf("%s recorded no result, as where -test.run matched no test: %v\n%s", run, rerr, out)
	case res == "skip" && started.ci:
		t.Fatalf("%s skipped, and under CI a skip fails:\n%s", run, out)
	case res == "skip":
		t.Skipf("%s skipped:\n%s", run, out)
	case res != "pass":
		t.Fatalf("%s recorded %q, and want pass, fail or skip:\n%s", run, res, out)
	}
	if testing.Verbose() {
		t.Logf("%s passed:\n%s", run, out)
	}
}

// record writes t's result, at its end in the child, for the parent: pass, fail or skip, a skip
// under CI failing t first.
func record(t testing.TB) {
	t.Helper()
	res := "pass"
	switch {
	case t.Failed():
		res = "fail"
	case t.Skipped() && started.ci:
		t.Errorf("trusttest.BindRun: the test skipped in the namespace made for it, and under CI, as its parent started, a skip fails")
		res = "fail"
	case t.Skipped():
		res = "skip"
	}
	if started.out == "" {
		t.Errorf("trusttest.BindRun: %s names no file for the result", rerunVar)
		return
	}
	if err := os.WriteFile(started.out, []byte(res), 0o600); err != nil {
		t.Errorf("trusttest.BindRun: write the result for the parent: %v", err)
	}
}

// skipFails fails t, at its end, where it skipped under CI, as this process started: BindRun binds
// here, in place or in a run again for a test it was not run for, and under CI a skip fails.
func skipFails(t testing.TB) {
	t.Helper()
	if t.Skipped() && !t.Failed() && started.ci {
		t.Errorf("trusttest.BindRun: the test skipped where BindRun binds in place, and under CI, as this process started, a skip fails")
	}
}

// unable fails t where BindRun may bind neither here nor in a run again, for why, under CI, whose
// runner is to run the test as an account Bind may mount for; elsewhere it skips t, saying why.
func unable(t testing.TB, why string) {
	t.Helper()
	if started.ci {
		t.Fatalf("trusttest.BindRun: %s; under CI that fails", why)
	}
	t.Skipf("trusttest.BindRun: %s", why)
}

// refuse fails t where the kernel refuses this account a user namespace, for why, under CI, whose
// runner is to allow one; elsewhere it skips t, saying why.
func refuse(t testing.TB, why string) {
	t.Helper()
	if started.ci {
		t.Fatalf("trusttest.BindRun: the kernel refuses this account a user namespace (%s), and under CI, whose runner is to allow one, that fails", why)
	}
	t.Skipf("trusttest.BindRun: the kernel refuses this account a user namespace: %s", why)
}

// refused is the setting by which the kernel refuses this account a user namespace, or "".
func refused() string {
	for _, s := range [...]struct{ file, refuses string }{
		{"/proc/sys/user/max_user_namespaces", "0"},
		{"/proc/sys/kernel/unprivileged_userns_clone", "0"},
		{"/proc/sys/kernel/apparmor_restrict_unprivileged_userns", "1"},
	} {
		if b, err := os.ReadFile(s.file); err == nil && strings.TrimSpace(string(b)) == s.refuses {
			return strings.ReplaceAll(strings.TrimPrefix(s.file, "/proc/sys/"), "/", ".") + " is " + s.refuses
		}
	}
	return ""
}

// mountable is whether this process may mount already: its user namespace is not the first, it
// holds CAP_SYS_ADMIN, and its mount namespace is its user namespace's own.
func mountable() bool {
	if m, err := os.ReadFile("/proc/self/uid_map"); err != nil || slices.Equal(strings.Fields(string(m)), []string{"0", "0", "4294967295"}) {
		return false
	}
	s, err := os.ReadFile("/proc/self/status")
	if err != nil || !capEff(string(s), unix.CAP_SYS_ADMIN) {
		return false
	}
	return ownsMounts()
}

// capEff is whether status, the text of /proc/self/status, shows c in the effective set.
func capEff(status string, c uint) bool {
	for line := range strings.Lines(status) {
		if v, ok := strings.CutPrefix(line, "CapEff:"); ok {
			n, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			return err == nil && n&(1<<c) != 0
		}
	}
	return false
}

// ownsMounts is whether this process's user namespace owns its mount namespace, which a mount
// there needs.
func ownsMounts() bool {
	fd, err := unix.Open("/proc/self/ns/mnt", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	owner, err := unix.IoctlRetInt(fd, unix.NS_GET_USERNS)
	if errors.Join(err, unix.Close(fd)) != nil {
		return false
	}
	var o, u unix.Stat_t
	same := unix.Fstat(owner, &o) == nil && unix.Stat("/proc/self/ns/user", &u) == nil && o.Dev == u.Dev && o.Ino == u.Ino
	return unix.Close(owner) == nil && same
}
