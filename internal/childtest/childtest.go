// Package childtest fails a test whose child process outlives it, and a test binary whose tests
// left one running. It is the tests' alone.
//
// Main is a package's TestMain's testkit.Main: it gives the run a mark, in the variable Var, that
// every process the tests start carries unless it clears its environment, and once the tests end
// it ends each process still there that carries it, and fails the run, naming each. On Windows the
// run is also a job object of its own that its processes are born into, a child that clears its
// environment among them: the check reads the job's members, and the system ends each one when
// the test binary ends, killed at its timeout included.
//
// Mark gives one child a mark of its test's own, so the test fails, by its own name, when a process
// that carries it outlives the test's cleanups, and arms an end for the run's marks just before the
// run's deadline, where go test kills the binary and runs no cleanup; on Linux the child is also
// sent SIGKILL when the binary dies, by Pdeathsig, a kill no timer foresees. Linux reads a process's
// marks in /proc, and macOS by sysctl's kern.procargs2; on Windows, which keeps no environment a
// process can read of another's, a test's check is the run's, and on the other systems, FreeBSD
// among them, no process is read and neither a test nor the run is checked.
//
// A process is found by the mark its environment started with, so a zombie, which has none, is
// never one, nor a process another account runs. One still in its exec, whose environment cannot
// be read yet, is looked at again, and is found only once its mark is read. A process found is
// given a grace of a second or two to end, as one whose parent the test just ended may be ending,
// and then killed.
package childtest

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: Mark marks a child a test starts itself, with the os/exec the tests use
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/go-testkit"
)

// Var is the variable each process the tests start carries its mark in: the run's, the run's and
// a test's after a colon, or more, a run that a test started nested in its test's.
const Var = "GO_FILES_CHILDTEST_MARK"

// grace is how long a process found is given to end before it is killed, and a killed one to be
// gone; poll is how often the processes are read again in that time.
const (
	grace = 2 * time.Second
	poll  = 20 * time.Millisecond
)

// errNoScan is a system's answer where no process's environment can be read: Windows, whose
// check is the job's, and the systems neither Linux nor macOS.
var errNoScan = errors.New("childtest: this system's processes are not read by their marks")

// A proc is one process a scan found: its id, what it runs, for the failure to say, and its
// executable alone, its command line's first word, for Marked to name it by.
type proc struct {
	pid  int
	argv string
	exe  string
}

func (p proc) String() string { return fmt.Sprintf("pid %d (%s)", p.pid, p.argv) }

// A look is what one scan saw: the processes that carry a mark, and the ids of those whose
// environment could not be read yet, as a process still in its exec has none to read. An unread
// one is never killed nor said to be left: only a mark read makes a process one of the tests'.
type look struct {
	found  []proc
	unread []int
}

// run is the binary's state: its mark, set once Main's tests start, and the end armed for its
// deadline.
var run struct { //nolint:gochecknoglobals // Main sets the run's mark once, before the tests, and Mark reads it; a test binary's TestMain has nowhere else to say it
	mu       sync.Mutex
	mark     string
	deadline *time.Timer
	tests    map[testing.TB]string
	// listed is what says which disks a pid serves in place of serves, the system's listing: set
	// only by this package's own tests, in a planted run whose helper no listing names.
	listed func(pid int) ([]string, error)
}

// Main is testkit.Main with the run's check: m.Run with Var set to a mark of the run's, kept for
// the tests and their children by testkit.Keep, and then each process still there that carries
// it is ended and named in the error, which fails a run that passed. On Windows the run is a job
// object first: one it cannot be is an error, and no test runs.
func Main(m interface{ Run() int }, opts ...testkit.Option) (int, error) {
	c := &checked{m: m}
	code, err := testkit.Main(c, append(slices.Clone(opts), testkit.Keep(Var))...)
	if c.err != nil && code == 0 {
		code = 1
	}
	return code, errors.Join(c.err, err)
}

// checked is the m testkit.Main runs: the tests, between the mark's start and the check.
type checked struct {
	m   interface{ Run() int }
	err error
}

func (c *checked) Run() int {
	mark, err := newMark()
	if err != nil {
		c.err = err
		return 1
	}
	if outer, ok := os.LookupEnv(Var); ok && outer != "" { //nolint:forbidigo // cli.config.3: the mark of the run or the test that started this one, which this run's nests in
		mark = outer + ":" + mark
	}
	if err := os.Setenv(Var, mark); err != nil {
		c.err = fmt.Errorf("childtest: setting the run's mark: %w", err)
		return 1
	}
	if err := enclose(); err != nil {
		c.err = err
		return 1
	}
	run.mu.Lock()
	run.mark, run.tests = mark, map[testing.TB]string{}
	run.mu.Unlock()
	code := c.m.Run()
	run.mu.Lock()
	if run.deadline != nil {
		run.deadline.Stop()
	}
	run.mark = ""
	run.mu.Unlock()
	left, spare, err := runLeft(func(v string) bool { return within(v, mark) })
	for _, s := range spare {
		fmt.Fprintln(os.Stderr, "childtest:", s) //nolint:forbidigo // a spared helper is said where the run's own output goes
	}
	if err != nil {
		c.err = err
	} else if len(left) > 0 {
		c.err = fmt.Errorf("childtest: %d processes the tests started outlived them, and were ended: %s", len(left), strings.Join(left, "; "))
	}
	return code
}

// Mark gives cmd, before its Start, the test's own mark in Var, in the environment cmd has, or
// its own process's where it has none, and, at the test's first Mark, a cleanup that fails t for
// each process carrying the mark that is still there once the test's other cleanups have run,
// and ends it. The cleanup is the test's first, so it runs last. cmd.Env set after Mark loses
// the test's mark, and keeps the run's. On Linux cmd is also killed when the test binary is,
// by Pdeathsig, unless the test chose another signal. cmd stays in the test's process group, where
// a kill of the run's group reaches it. A test binary whose TestMain is not Main fails t.
func Mark(t testing.TB, cmd *exec.Cmd) {
	t.Helper()
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.mark == "" {
		t.Fatal("childtest.Mark: the package's TestMain does not run childtest.Main, so no child of its tests is checked")
		return
	}
	mark, ok := run.tests[t]
	if !ok {
		own, err := newMark()
		if err != nil {
			t.Fatal(err)
			return
		}
		mark = run.mark + ":" + own
		run.tests[t] = mark
		t.Cleanup(func() { outlived(t, mark) })
		armDeadline(t, run.mark)
	}
	env := cmd.Env
	if env == nil {
		env = cmd.Environ()
	}
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return strings.EqualFold(k, Var)
	})
	cmd.Env = append(env, Var+"="+mark)
	cmd.SysProcAttr = deathsig(cmd.SysProcAttr)
}

// outlived is a test's cleanup: each process that carries the test's mark is ended, and fails t.
func outlived(t testing.TB, mark string) {
	t.Helper()
	run.mu.Lock()
	delete(run.tests, t)
	run.mu.Unlock()
	left, spare, err := leftover(func(v string) bool { return within(v, mark) })
	for _, s := range spare {
		t.Logf("childtest: %s", s)
	}
	switch {
	case errors.Is(err, errNoScan):
	case err != nil:
		t.Errorf("childtest: reading the processes the test started: %v", err)
	default:
		for _, l := range left {
			t.Errorf("childtest: a process the test started outlived it: %s", l)
		}
	}
}

// armDeadline arms, once for the run, an end of every process that carries its mark just before
// t's deadline, the run's -test.timeout, where go test ends the binary with no cleanup run. Main
// stops it once the tests end.
func armDeadline(t testing.TB, mark string) {
	t.Helper()
	d, ok := t.(interface{ Deadline() (time.Time, bool) })
	if run.deadline != nil || !ok {
		return
	}
	at, ok := d.Deadline()
	if !ok || time.Until(at) < 4*grace {
		return // no deadline, or one too near to end anything before it
	}
	run.deadline = time.AfterFunc(time.Until(at)-2*grace, func() {
		_, _, _ = leftover(func(v string) bool { return within(v, mark) }) //nolint:errcheck // the binary is ended next, and go test says so; there is no test left to fail
	})
}

// Marked is the process id of each process of this account, but this one, whose executable is
// named name and whose environment carries the run's mark, as Main finds the processes the tests
// started that outlive them, while the run's tests run; none where the run has no mark, as one
// whose TestMain is not Main has none, and before or after its tests. One still in its exec at the
// first look is looked at again, as Main does. A scan that fails is its
// error, as it is on a system whose processes are not read by their marks.
func Marked(name string) ([]int, error) {
	run.mu.Lock()
	mark := run.mark
	run.mu.Unlock()
	if mark == "" {
		return nil, nil
	}
	found, err := settle(func() (look, error) {
		return scan(func(v string) bool { return within(v, mark) })
	}, func([]proc) bool { return true })
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, p := range found {
		if filepath.Base(p.exe) == name {
			pids = append(pids, p.pid)
		}
	}
	return pids, nil
}

// within is whether the mark v is mark or one nested in it.
func within(v, mark string) bool {
	return v == mark || strings.HasPrefix(v, mark+":")
}

// newMark is a mark no other run or test has: 64 random bits.
func newMark() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("childtest: a mark: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// leftover finds the processes whose mark match takes, gives them grace to end, then kills each
// still there and says each, with whether it was still there after its kill. A process spared
// is not ended, and is said in spare: a diskimages-helper of a disk an excused hold's fixed line
// names, on a GitHub Actions job's run, as spared says. A system whose processes are not read by
// mark is errNoScan.
func leftover(match func(string) bool) (left, spare []string, err error) {
	left, err = ended(func() (look, error) {
		seen, err := scan(match)
		if err != nil {
			return look{}, err
		}
		hosted, lines, err := held()
		if err != nil {
			return look{}, err
		}
		end, said := spared(seen.found, hosted, lines, match, listing())
		spare = said
		return look{found: end, unread: seen.unread}, nil
	}, kill)
	return left, spare, err
}

// listing is what says which disks a pid serves: serves, the system's listing, unless this
// package's own test set another.
func listing() func(pid int) ([]string, error) {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.listed != nil {
		return run.listed
	}
	return serves
}

// ended is leftover of the processes list finds, each ended by end, which is given no other's id.
func ended(list func() (look, error), end func(pid int) error) ([]string, error) {
	found, err := settled(list)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	for _, p := range found {
		_ = end(p.pid) //nolint:errcheck // one gone since it was read is gone, and the scan after says each still there
	}
	after, err := settled(list)
	if err != nil {
		return nil, err
	}
	var said []string
	for _, p := range found {
		if slices.ContainsFunc(after, func(a proc) bool { return a.pid == p.pid }) {
			said = append(said, p.String()+", still there after its kill")
		} else {
			said = append(said, p.String()+", killed")
		}
	}
	return said, nil
}

// settled is the processes list finds once there are none, or once grace has passed with some left.
func settled(list func() (look, error)) ([]proc, error) {
	return settle(list, func(found []proc) bool { return len(found) == 0 })
}

// settle is the processes list finds once done takes them and none it waits for is unread, or once
// grace has passed. It waits for each process unread at the first look, and at a look after one done
// did not take, which may have started it; not for one that starts later, so a machine where some
// process is always in its exec does not hold it. One unread to the end is passed over.
func settle(list func() (look, error), done func([]proc) bool) ([]proc, error) {
	end := time.Now().Add(grace)
	tick := time.NewTicker(poll)
	defer tick.Stop()
	var unread []int
	for all := true; ; {
		seen, err := list()
		if err != nil {
			return nil, err
		}
		waited := unread
		unread = slices.DeleteFunc(slices.Clone(seen.unread), func(pid int) bool { return !all && !slices.Contains(waited, pid) })
		all = !done(seen.found)
		if !all && len(unread) == 0 || time.Now().After(end) {
			return seen.found, nil
		}
		// No process a scan finds is this one's child to wait on, so the scan is read again.
		<-tick.C
	}
}
