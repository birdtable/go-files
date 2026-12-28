package fusetest

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"flag" //nolint:depguard // cli.config.7: this package parses no flag; it reads the few flags in handedOn, which the testing package parsed, to give them to the run as root
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; os/exec takes the run's mount namespace as a syscall.SysProcAttr
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; a refused start is told by its errno

	"github.com/birdtable/go-files/internal/rerun"
)

// rerunVar marks the run as root, which never runs a test again; rerun.Start reads its value.
const rerunVar = "GO_FILES_TRUSTTEST_FUSERUN"

const (
	// runLimit is how long the run as root has in all, by its own -test.timeout, since this account may
	// not end root's process.
	runLimit = 90 * time.Second
	// runPast is how long past that a run that has not ended itself is killed, by timeout as root where it
	// is by sudo, and by this process where that is root: as where its TestMain hangs, while no test runs
	// and -test.timeout ends nothing. It is shorter than runSpare, so it comes before the test's deadline.
	runPast = 5 * time.Second
	// runGrace is how long past runLimit this process waits for a run by sudo before it fails the test. It
	// is longer than runPast.
	runGrace = 15 * time.Second
	// runSpare is how long before this process's own deadline the run as root is to have ended.
	runSpare = 10 * time.Second
)

// systemPath is the PATH of every process of root's: the system's folders, so a program the test starts
// by name is the system's, and no folder of the caller's is searched as root.
const systemPath = "PATH=/usr/sbin:/usr/bin:/sbin:/bin"

const (
	// ownFolder is where the run as root has a tmpfs of its own, in its own mount namespace, over what
	// the system keeps there: tempIn, its temp folder, and mountIn, the folder each mount is made on. The
	// tmpfs is root's, 0755, and so is every folder above a mount. It holds all the run writes, and it is
	// gone with the last process of the namespace, however that ends.
	ownFolder = "/mnt"
	tempIn    = "/tmp"
	mountIn   = "/fuse"

	// tmpfs and folders are the script that makes them before the test binary starts, so no code of the
	// caller's runs as root without them. $0 is ownFolder, and "$@" what to run then, which the shell
	// never reads as script.
	tmpfs   = `/bin/mount -t tmpfs -o mode=0755 go-files-fuserun "$0" && `
	folders = `/bin/mkdir -m 0700 "$0` + tempIn + `" && /bin/mkdir -m 0755 "$0` + mountIn + `" && exec "$@"`
)

// handedOn is this process's flags the run as root gets, as they are here: how it prints, whether it is
// short, and whether os.Exit(0) in a test is a failure. Every other flag stays here, so none that names a
// file or a folder, as a profile's or the test log's, has root write there, and no later Go's does.
func handedOn() []string {
	return []string{"test.v", "test.short", "test.fullpath", "test.paniconexit0"}
}

// host is the process and the machine a run starts on. A test of the package gives another: stand-ins
// for sudo and unshare, so it sees each call of them, and for the mount, which wants root.
type host struct {
	started   rerun.Start
	root      bool                 // whether this process is root's already
	sudo, env string               // the programs, by absolute path, never looked up in PATH
	timeout   string               // the program that kills a run by sudo past its limit, by its path
	unshare   []string             // the program that makes the mount namespace, by its path, and its flags
	script    string               // what makes the run's folders in own and then runs its arguments
	own       string               // the folder those are in
	limit     time.Duration        // how long the run as root has in all
	past      time.Duration        // how long past that it is killed
	grace     time.Duration        // how long past limit this process waits for it, by sudo
	stand     time.Duration        // how long one mount stands
	attr      *syscall.SysProcAttr // the run's where this process is root already
	mount     func(h host, t testing.TB, options []string) (dir string, end func())
}

// started is this process's start, read as the package is initialised, before a TestMain's testkit takes
// CI and the marker out of the environment, and before a test could set either.
var started = rerun.StartOf(os.Getenv(rerunVar), underCI(os.Getenv("CI"))) //nolint:gochecknoglobals,forbidigo // cli.config.3: read once, at init, before a TestMain takes CI and the marker out of the environment

// reran holds each test this process ran again, until the test ends, so a later Run of the same test
// runs nothing: the run as root ran the whole test.
var reran sync.Map //nolint:gochecknoglobals // the tests of one process share it, as they share the process

// away holds each test of this process, a run as root, that has a body which has not come back, or whose
// mount has not ended. It is the test's, not one Run's: a test may call Run again after a body came back.
var away sync.Map //nolint:gochecknoglobals // the tests of one process share it, as they share the process

// here is this process on this machine.
func here() host {
	return host{
		started: started,
		root:    os.Getuid() == 0, //nolint:forbidigo // arch.ports.24: go-files is the platform library; root mounts with no sudo
		sudo:    "/usr/bin/sudo", env: "/usr/bin/env",
		timeout: "/usr/bin/timeout",
		unshare: []string{"/usr/bin/unshare", "--mount", "--propagation", "private"},
		script:  tmpfs + folders, own: ownFolder,
		limit: runLimit, past: runPast, grace: runGrace, stand: mountLimit,
		attr:  &syscall.SysProcAttr{Unshareflags: syscall.CLONE_NEWNS}, // which os/exec also makes private, so no mount leaves it
		mount: host.mountFUSE,
	}
}

// Able is whether Run would try to mount here rather than skip: as root, or under CI.
func Able() bool {
	h := here()
	return h.root || h.started.CI
}

// Run is trusttest.FUSERun, whose doc says what it does.
func Run(t testing.TB, options string, body func(dir string)) {
	t.Helper()
	here().run(t, options, body)
}

// run is Run on h.
func (h host) run(t testing.TB, options string, body func(dir string)) {
	t.Helper()
	words, err := optionsOf(options)
	if err != nil {
		t.Fatalf("%s: %v", who, err)
	}
	if h.started.Child {
		t.Cleanup(func() { h.ended(t) })
		away.Store(t, true)
		dir, end := h.mount(h, t, words)
		func() {
			defer end() // when body returns, panics or ends its goroutine
			body(dir)
		}()
		away.Delete(t) // reached only where body returned
		return
	}
	if _, done := reran.Load(t); done {
		return
	}
	if !h.root && !h.started.CI {
		t.Skipf("%s: a FUSE mount wants root: run the test as root; sudo is asked under CI alone", who)
	}
	reran.Store(t, true)
	t.Cleanup(func() { reran.Delete(t) })
	h.again(t)
}

// ended says how t ended, in the run as root: for the test it was run for, to the process that started
// it. Where a body of t's has not come back and t neither failed nor skipped, as where body panics, it
// says nothing. Another test, as a subtest, records nothing, and fails where it skipped under CI.
func (h host) ended(t testing.TB) {
	t.Helper()
	if t.Name() == h.started.Name {
		if _, out := away.Load(t); out && !t.Failed() && !t.Skipped() {
			return
		}
		// The output, not a file: root writes nothing in a folder of the caller's.
		line := "\n" + resultLine(h.started.Out) + h.started.Result(t, who) + "\n"
		if _, err := os.Stdout.WriteString(line); err != nil { //nolint:forbidigo // cli.errors.3: a test binary's output is what the process that started it reads
			t.Errorf("%s: say the result to the process that started this one: %v", who, err)
		}
	} else if t.Skipped() && !t.Failed() && h.started.CI {
		t.Errorf("%s: the test skipped in the run as root, and under CI a skip fails", who)
	}
}

// resultLine is how the line of the run's output that says its result starts, word being the one drawn for
// that run, so no line a test prints is taken for it.
func resultLine(word string) string { return rerunVar + " " + word + " " }

// again runs t's test again as root and makes that run's result t's.
func (h host) again(t testing.TB) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil || !filepath.IsAbs(exe) {
		t.Fatalf("%s: the test binary, %q: %v", who, exe, err)
	}
	if err := h.reaches(exe); err != nil {
		t.Fatalf("%s: %v", who, err)
	}
	word := rand.Text()
	limit := limitOf(t, h.limit)
	cmd := h.command(t.Context(), limit, exe, append(rerun.Args(t.Name(), flag.Lookup, handedOn()...), "-test.timeout="+limit.String()), h.started.Mark(t.Name(), word))
	cmd.WaitDelay = 5 * time.Second
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	if err := cmd.Start(); cannot(err) {
		h.unable(t, "the run as root did not start: "+err.Error())
	} else if err != nil {
		t.Fatalf("%s: start the test again as root: %v", who, err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	wait := h.grace
	if h.root {
		wait = h.past
	}
	var werr error
	select {
	case werr = <-ended:
	case <-time.After(limit + wait):
		if err := cmd.Process.Kill(); err != nil { // as where the run is by sudo, which timeout was to have killed
			t.Fatalf("%s: the run as root, given %v, had not ended %v later, and can't be killed: %v", who, limit, wait, err)
		}
		werr = <-ended // so nothing writes b now
		t.Fatalf("%s: the run as root, given %v, had not ended %v later, and was killed (%v):\n%s", who, limit, wait, werr, &b)
	}
	_, rest, said := strings.Cut(b.String(), "\n"+resultLine(word))
	if !said {
		t.Fatalf("%s: the run as root, given %v, recorded no result: sudo -n, unshare or mount refused it, or it ended or was killed before the test ended (%v):\n%s", who, limit, werr, &b)
	}
	res, _, _ := strings.Cut(rest, "\n")
	h.started.Report(t, who+": the test, run again as root in a mount namespace of its own,", res, nil, werr, b.String())
}

// reaches is an error where the run as root could not start the test binary, exe, or would start it in a
// folder it can't name: where either is in own, under the run's tmpfs, or exe's path holds a =, which env
// takes for a variable's.
func (h host) reaches(exe string) error {
	if strings.Contains(exe, "=") {
		return fmt.Errorf("the test binary's path, %s, holds a =, so env can't start it as root", exe)
	}
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("the working folder, which the run as root starts in: %w", err)
	}
	real, err := filepath.EvalSymlinks(wd)
	if err != nil {
		return fmt.Errorf("the working folder, which the run as root starts in: %w", err)
	}
	for _, p := range []string{exe, wd, real} {
		if p == h.own || strings.HasPrefix(p, h.own+"/") {
			return fmt.Errorf("%s is in %s, which the run as root has a tmpfs of its own over; build and run the test elsewhere", p, h.own)
		}
	}
	return nil
}

// environ is the environment of the run as root, whole: systemPath; HOME and TMPDIR, the run's own temp
// folder, so what the test and its TestMain keep in either is written there; CI where this process
// started under it, since a TestMain may have dropped it and a test may read it; and the marker. Nothing
// in it is the caller's, so no token is.
func (h host) environ(mark string) []string {
	env := []string{systemPath, "HOME=" + h.own + tempIn, "TMPDIR=" + h.own + tempIn}
	if h.started.CI {
		env = append(env, "CI=true")
	}
	return append(env, rerunVar+"="+mark)
}

// command is this test binary, exe, with args, as root in a mount namespace and a tmpfs of its own, with
// environ alone for its environment. Where this process is not root it is
//
//	sudo -n timeout -s KILL seconds unshare --mount --propagation private sh -c script /mnt env -i NAME=value... exe args
//
// with each program by its fixed path; where it is root, the same from sh on, in the namespace attr
// makes. timeout kills the run past after limit. It stands before unshare, since it stays as the parent
// of what it starts, and mountFUSE mounts nothing in its parent's namespace. env -i, not a setting of
// sudo's, drops what sudo and the shell keep or add, and sudo and the shell start with systemPath alone,
// so the caller's environment is in no process of root's.
func (h host) command(ctx context.Context, limit time.Duration, exe string, args []string, mark string) *exec.Cmd { //nolint:forbidigo // cli.process.1: go-files is no product and has no runner; its caller starts the command
	line := slices.Concat([]string{"/bin/sh", "-c", h.script, h.own, h.env, "-i"}, h.environ(mark), []string{exe}, args)
	if !h.root {
		line = slices.Concat([]string{h.sudo, "-n", h.timeout, "-s", "KILL", fmt.Sprintf("%.0f", (limit + h.past).Seconds())}, h.unshare, line)
	}
	cmd := exec.CommandContext(ctx, line[0], line[1:]...) //nolint:gosec,forbidigo // G204, cli.process.1: programs at fixed paths, running this test binary again, the calling test alone, its name quoted
	cmd.Env = []string{systemPath}
	if h.root {
		cmd.SysProcAttr = h.attr
	}
	return cmd
}

// limitOf is how long the run as root has: limit, or less where t's own deadline comes sooner.
func limitOf(t testing.TB, limit time.Duration) time.Duration {
	t.Helper()
	if d, ok := t.(interface{ Deadline() (time.Time, bool) }); ok {
		if at, ok := d.Deadline(); ok {
			limit = min(limit, time.Until(at)-runSpare)
		}
	}
	return max(limit, time.Second)
}

// cannot is whether err says this machine or account can't do it, rather than that it went wrong: a
// call refused, no such program or device, or a kernel without FUSE.
func cannot(err error) bool {
	return slices.ContainsFunc([]error{unix.EPERM, unix.EACCES, unix.ENOENT, unix.ENODEV, unix.ENXIO}, func(e error) bool { return errors.Is(err, e) })
}

// unable skips t where Run can't mount, for why; under CI, whose runner is to allow it, it fails t.
func (h host) unable(t testing.TB, why string) {
	t.Helper()
	if h.started.CI {
		t.Fatalf("%s can't mount: %s; under CI that fails", who, why)
	}
	t.Skipf("%s can't mount: %s", who, why)
}
