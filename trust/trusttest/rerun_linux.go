package trusttest

import (
	"bytes"
	"errors"
	"flag" //nolint:depguard // cli.config.7: BindRun parses no flag; it reads the test binary's -test.v and -test.timeout, which the testing package parsed, to give them to its run again
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; os/exec takes the run again's namespaces, maps and capability as a syscall.SysProcAttr
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; BindRun reads the mount namespace's owner and the errno of a refused clone by them

	"github.com/birdtable/go-files/internal/rerun"
)

// rerunVar marks the child BindRun starts, which never runs a test again: its value is "1:" where
// the parent started under CI, "0:" where not, then the full name of the test it was run for, a
// newline, which no test's name holds, and the file the child writes that test's result to.
const rerunVar = "GO_FILES_TRUSTTEST_BINDRUN"

// started is this process's start, read as the package is initialised, before a TestMain's
// testkit takes CI and the marker out of the environment.
var started = rerun.StartOf(os.Getenv(rerunVar), os.Getenv("CI") != "") //nolint:gochecknoglobals,forbidigo // cli.config.3: read once, at init, before a TestMain takes CI and BindRun's marker out of the environment; trusttest has no config package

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

// runAgain is whether the test is done with in this process, run again in a namespace of its own and
// its result made t's, body never reached here. In the child it is false: there it records t's
// result at t's end for the parent where t is the test the child was run for, and any other test,
// as a subtest of it, binds there and records nothing. It is false too where this process may
// mount already, in which BindRun binds here, as Bind does. Where it is false a skip under CI fails
// t at its end, so under CI no BindRun test ends skipped. Root binds nowhere: Bind mounts only in a namespace that maps no root,
// where trust's Who.Overflow holds, and root's namespace maps root, whether it may mount there or
// not, as would a run again's, which maps root's uid, 0. So root fails the test under CI and skips
// it elsewhere, saying why, as a kernel's refusal does, before it is asked whether it may mount.
// h.again changes it, for a test of the package.
func runAgain(t testing.TB, h hook) bool {
	t.Helper()
	if started.Child && t.Name() == started.Name {
		t.Cleanup(func() { started.Record(t, "trusttest.BindRun") }) // before Bind's own, so after them: its unmount's failure is the test's
		return false
	}
	if started.Child {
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
	cmd := exec.CommandContext(t.Context(), exe, rerun.Args(t.Name(), flag.Lookup, "test.v", "test.timeout")...) //nolint:gosec,forbidigo // G204, cli.process.1: this test binary again, running the calling test alone, its name quoted
	cmd.Env = append(os.Environ(), rerunVar+"="+started.Mark(t.Name(), out))                                     //nolint:forbidigo // cli.config.3: the run again's environment is this process's and the marker, no more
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
	started.Report(t, "trusttest.BindRun: the test, run again in a user and mount namespace of its own,", string(res), rerr, werr, b.String())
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

// skipFails fails t, at its end, where it skipped under CI, as this process started: BindRun binds
// here, in place or in a run again for a test it was not run for, and under CI a skip fails.
func skipFails(t testing.TB) {
	t.Helper()
	if t.Skipped() && !t.Failed() && started.CI {
		t.Errorf("trusttest.BindRun: the test skipped where BindRun binds in place, and under CI, as this process started, a skip fails")
	}
}

// unable fails t where BindRun may bind neither here nor in a run again, for why, under CI, whose
// runner is to run the test as an account Bind may mount for; elsewhere it skips t, saying why.
func unable(t testing.TB, why string) {
	t.Helper()
	if started.CI {
		t.Fatalf("trusttest.BindRun: %s; under CI that fails", why)
	}
	t.Skipf("trusttest.BindRun: %s", why)
}

// refuse fails t where the kernel refuses this account a user namespace, for why, under CI, whose
// runner is to allow one; elsewhere it skips t, saying why.
func refuse(t testing.TB, why string) {
	t.Helper()
	if started.CI {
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
