package fusetest

import (
	"context"
	"flag" //nolint:depguard // cli.config.7: the test parses no flag; rerun.Args takes a lookup of them
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test reads the run's mount namespace from its syscall.SysProcAttr
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/internal/rerun"
)

// token is a value like a CI token's, planted in the caller's environment.
const token = "planted-ci"

// told is a testing.TB that keeps what a helper tells it, so a test sees a Run fail or skip.
type told struct {
	testing.TB
	name            string
	failed, skipped bool
	said            strings.Builder
	after           []func()
}

func (f *told) Helper()                      {}
func (f *told) Name() string                 { return f.name }
func (f *told) Failed() bool                 { return f.failed }
func (f *told) Skipped() bool                { return f.skipped }
func (f *told) Cleanup(after func())         { f.after = append(f.after, after) }
func (f *told) Logf(format string, a ...any) { fmt.Fprintf(&f.said, format+"\n", a...) }
func (f *told) Errorf(format string, a ...any) {
	f.Logf(format, a...)
	f.failed = true
}

func (f *told) Fatalf(format string, a ...any) {
	f.Errorf(format, a...)
	runtime.Goexit()
}

func (f *told) Skipf(format string, a ...any) {
	f.Logf(format, a...)
	f.skipped = true
	runtime.Goexit()
}

// outcome is what do told a testing.TB of t's name, its cleanups run. A panic of do's is told as one.
func outcome(t *testing.T, do func(tb testing.TB)) *told {
	t.Helper()
	f := &told{TB: t, name: t.Name()}
	each := func(do func()) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() {
				if p := recover(); p != nil {
					f.Errorf("panic: %v", p)
				}
			}()
			do()
		}()
		<-done
	}
	each(func() { do(f) })
	for _, after := range slices.Backward(f.after) {
		each(after)
	}
	return f
}

// ran is what Run on h, with options and body, told a testing.TB of t's name.
func ran(t *testing.T, h host, options string, body func(dir string)) *told {
	t.Helper()
	return outcome(t, func(tb testing.TB) {
		tb.Helper()
		h.run(tb, options, body)
	})
}

// standIn is a host, under CI where ci and root's where root, whose sudo is a program of the test's that
// does what sudo -n does but become root, or, where refuses, refuses as sudo does. calls is each call of
// it, by its arguments, and env what sudo itself was started with. Its unshare makes no namespace, and the
// run's folders are in a folder of the test's, with no tmpfs.
func standIn(t *testing.T, ci, root, refuses bool) (h host, calls, env func() string) {
	t.Helper()
	dir := t.TempDir()
	called, environ := filepath.Join(dir, "calls"), filepath.Join(dir, "environ")
	does := `shift; exec "$@"`
	if refuses {
		does = `echo "sudo: a password is required" >&2; exit 1`
	}
	script := "#!/bin/sh\necho \"$*\" >>'" + called + "'\n/usr/bin/env >'" + environ + "'\n[ \"$1\" = -n ] || exit 3\n" + does + "\n"
	sudo := filepath.Join(dir, "sudo")
	filestest.WriteProgram(t, sudo, []byte(script))
	h = here()
	h.started, h.root, h.attr = rerun.Start{CI: ci}, root, nil
	h.sudo, h.unshare = sudo, []string{h.env}
	h.script, h.own = folders, t.TempDir()
	read := func(name string) func() string {
		return func() string {
			b, err := os.ReadFile(name)
			if err != nil && !os.IsNotExist(err) {
				t.Error(err)
			}
			return string(b)
		}
	}
	return h, read(called), read(environ)
}

// inRunAgain is this process's host in a run again, with a folder of the test's for the mount.
func inRunAgain() host {
	h := here()
	h.mount = func(_ host, t testing.TB, _ []string) (string, func()) {
		t.Helper()
		return t.TempDir(), func() {}
	}
	return h
}

// What it costs when this fails: a test of a library asks sudo on a person's machine, which prompts, is
// logged, or runs as root unasked; or a refused sudo under CI passes, its body never run.
func TestSudoIsAskedUnderCIAloneAndItsRefusalIsRed(t *testing.T) {
	t.Parallel()
	never := func(string) { t.Error("the body ran in the process that is not root") }
	for _, r := range []struct {
		name, options, says string
		ci, asked           bool
		failed, skipped     bool
	}{
		{name: "without CI", says: "sudo is asked under CI alone", skipped: true},
		{name: "a refusal under CI", says: "sudo: a password is required", ci: true, asked: true, failed: true},
		{name: "a word that is no option", options: "suid", says: `"suid"`, ci: true, failed: true},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			h, calls, _ := standIn(t, r.ci, false, true)
			got := ran(t, h, r.options, never)
			if (calls() != "") != r.asked {
				t.Errorf("sudo was asked %q, and want it asked %v", calls(), r.asked)
			}
			if got.failed != r.failed || got.skipped != r.skipped || !strings.Contains(got.said.String(), r.says) {
				t.Errorf("failed %v, skipped %v, saying %q; want failed %v, skipped %v, saying %q", got.failed, got.skipped, &got.said, r.failed, r.skipped, r.says)
			}
		})
	}
	t.Run("no sudo there, under CI", func(t *testing.T) {
		t.Parallel()
		h, _, _ := standIn(t, true, false, true)
		h.sudo = filepath.Join(t.TempDir(), "none")
		if got := ran(t, h, "", never); !got.failed || !strings.Contains(got.said.String(), "did not start") {
			t.Errorf("failed %v, saying %q; want a failure that says the run did not start", got.failed, &got.said)
		}
	})
}

// The run as root is started with PATH, HOME, TMPDIR, CI and its marker, and no other name, whether sudo
// starts it or a process that is root already, and sudo itself with PATH alone. Of this run's flags it
// gets handedOn's, though go test gives this one a file for its log. The test runs itself again through a
// stand-in for sudo and reads there what the system says that run was started with.
//
// What it costs when this fails: a CI job's token is in the environment of a process of root's, of every
// program it starts, and of a log that prints it; or root writes a profile or a log over a file of the
// caller's; or a TestMain that drops CI turns the red of a mount that failed into a skip.
func TestTheRunAsRootHoldsNoVariableOfTheCallers(t *testing.T) {
	for _, r := range []struct {
		name string
		root bool
	}{{"by sudo", false}, {"root already", true}} {
		t.Run(r.name, func(t *testing.T) {
			if started.Child {
				b, err := os.ReadFile("/proc/self/environ") // as it was started, before TestMain changed it
				if err != nil {
					t.Fatal(err)
				}
				got := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
				h := inRunAgain()
				for _, v := range got {
					if temp, ok := strings.CutPrefix(v, "TMPDIR="); ok {
						h.own = strings.TrimSuffix(temp, tempIn)
					}
				}
				want := h.environ(started.Mark(t.Name(), started.Out))
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) || !slices.Contains(got, "CI=true") {
					t.Errorf("the run was started with %q, and want %q, CI=true in it", got, want)
				}
				if i, err := os.Stat(h.own + tempIn); err != nil || i.Mode() != os.ModeDir|0o700 {
					t.Errorf("the run's temp folder is %v (%v), and want it there, 0700", i, err)
				}
				if v, ok := os.LookupEnv("CI"); ok || !started.CI {
					t.Errorf("after TestMain CI is %q (%v), and the helper has it %v; want it dropped, and the helper to have it", v, ok, started.CI)
				}
				for _, arg := range os.Args[1:] {
					name, _, _ := strings.Cut(strings.TrimPrefix(arg, "-"), "=")
					if !slices.Contains(append(handedOn(), "test.run", "test.count", "test.timeout"), name) {
						t.Errorf("the run was given %q, a flag that is not handed on", arg)
					}
				}
				h.run(t, "", func(string) {})
				return
			}
			t.Setenv("GITHUB_TOKEN", token)
			t.Setenv("LD_PRELOAD_PLANTED", token)
			h, calls, env := standIn(t, true, r.root, false)
			got := ran(t, h, "", func(string) { t.Error("the body ran here") })
			if got.failed || got.skipped {
				t.Errorf("failed %v, skipped %v, and want a pass:\n%s", got.failed, got.skipped, &got.said)
			}
			if (calls() == "") != r.root {
				t.Errorf("sudo was asked %q, by a process that is root %v", calls(), r.root)
			}
			if strings.Contains(calls()+env()+got.said.String(), token) {
				t.Error("the planted token reached sudo's arguments or environment, or the run's output")
			}
		})
	}
}

// What it costs when this fails: a run as root that failed, skipped under CI, hung, or ended before its
// test did passes for one whose body ran.
func TestOnlyARunThatRecordedAPassPasses(t *testing.T) {
	t.Parallel()
	for _, r := range []struct {
		name, says string
		body       func(t *testing.T)
		failed     bool
	}{
		{"pass", "", func(*testing.T) {}, false},
		{"fail", "the body failed", func(t *testing.T) { t.Helper(); t.Error("the body failed") }, true},
		{"skip", "a skip fails", func(t *testing.T) {
			t.Helper()
			t.Skip("the body skipped") //nolint:forbidigo // tests.admission.5: the row's run again skips under CI, which Run is to fail
		}, true},
		{"exit", "recorded no result", func(*testing.T) { os.Exit(0) }, true}, //nolint:revive // deep-exit: the row's run again ends before its test does
		{"hang", "recorded no result", func(*testing.T) { <-time.After(time.Minute) }, true},
		{"panic", "recorded no result", func(*testing.T) { panic("the row's") }, true},
		{"panic in a second body", "recorded no result", func(*testing.T) { panic("the row's") }, true},
		{"panic after the body", "failed (exit status 2)", func(*testing.T) {}, true},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			if started.Child {
				if r.name == "panic in a second body" {
					inRunAgain().run(t, "", func(string) {})
				}
				inRunAgain().run(t, "", func(string) { r.body(t) })
				if r.name == "panic after the body" {
					panic("the row's")
				}
				return
			}
			h, _, _ := standIn(t, true, false, false)
			if r.name == "hang" {
				h.limit = 2 * time.Second
			}
			got := ran(t, h, "", func(string) { t.Error("the body ran here") })
			if got.failed != r.failed || got.skipped || !strings.Contains(got.said.String(), r.says) {
				t.Errorf("failed %v, skipped %v, saying %q; want failed %v, saying %q", got.failed, got.skipped, &got.said, r.failed, r.says)
			}
		})
	}
}

// What it costs when this fails: root runs another program than the system's, as one a folder on PATH
// holds, or a test's name becomes an argument of its own.
func TestTheCommandAsRootIsFixedButForTheTestsQuotedName(t *testing.T) {
	t.Parallel()
	h := here()
	h.root = false
	args := rerun.Args("TestA/b c;$(id) --help", func(string) *flag.Flag { return nil })
	h.started = rerun.Start{CI: true}
	want := []string{
		"/usr/bin/sudo", "-n", "/usr/bin/timeout", "-s", "KILL", "95", "/usr/bin/unshare", "--mount", "--propagation", "private",
		"/bin/sh", "-c", `/bin/mount -t tmpfs -o mode=0755 go-files-fuserun "$0" && /bin/mkdir -m 0700 "$0/tmp" && /bin/mkdir -m 0755 "$0/fuse" && exec "$@"`, "/mnt",
		"/usr/bin/env", "-i", "PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/mnt/tmp", "TMPDIR=/mnt/tmp", "CI=true", rerunVar + "=1:n\nword", "/t/x.test",
		`-test.run=^TestA$/^b c;\$\(id\) --help$`, "-test.count=1",
	}
	for _, root := range []bool{false, true} {
		h.root = root
		if root {
			want = want[slices.Index(want, "/bin/sh"):]
		}
		cmd := h.command(context.Background(), h.limit, "/t/x.test", args, "1:n\nword")
		if cmd.Path != want[0] || !slices.Equal(cmd.Args, want) || !slices.Equal(cmd.Env, []string{systemPath}) {
			t.Errorf("root already %v: the command is %s %q with %q, and want %q with %q", root, cmd.Path, cmd.Args, cmd.Env, want, systemPath)
		}
		if own := cmd.SysProcAttr != nil && cmd.SysProcAttr.Unshareflags&syscall.CLONE_NEWNS != 0; own != root {
			t.Errorf("root already %v: the start makes a mount namespace %v, and want it made there alone, as unshare makes the other", root, own)
		}
	}
	if h.past >= h.grace || h.past >= runSpare {
		t.Errorf("the run is killed %v past its limit, and want that before this process ends its wait, %v, and before the test's deadline, %v", h.past, h.grace, runSpare)
	}
}

// What it costs when this fails: a TestMain that hangs before or after its tests, where -test.timeout
// ends nothing, leaves a process of root's on the machine that no one but root can end.
func TestARunThatDoesNotEndItselfIsKilled(t *testing.T) {
	t.Parallel()
	for _, r := range []struct {
		name, says string
		root       bool
	}{{"by sudo", "given 1s, recorded no result", false}, {"root already", "had not ended 1s later, and was killed", true}} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			h, _, _ := standIn(t, true, r.root, false)
			h.script = `echo $$ >"$0/pid" && exec /bin/sleep 60` // it hangs with no test running
			h.limit, h.past = time.Second, time.Second
			got := ran(t, h, "", func(string) { t.Error("the body ran here") })
			if !got.failed || !strings.Contains(got.said.String(), r.says) {
				t.Errorf("failed %v, saying %q; want a failure that says %q", got.failed, &got.said, r.says)
			}
			pid, err := os.ReadFile(filepath.Join(h.own, "pid"))
			if err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile("/proc/" + strings.TrimSpace(string(pid)) + "/cmdline"); err == nil && strings.Contains(string(b), "sleep") {
				t.Errorf("the run, process %s, is still there", pid)
			}
		})
	}
}

// What it costs when this fails: a test in a checkout below /mnt, or one whose binary's path holds a =,
// fails with words that blame sudo or the mount.
func TestARunThatCouldNotReachItsBinaryOrFolderSaysSoAndStartsNothing(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	h := here()
	for _, r := range []struct{ name, own, exe, says string }{
		{"the binary", "/mnt", "/mnt/b/x.test", "/mnt/b/x.test is in /mnt"},
		{"the working folder", filepath.Dir(wd), "/t/x.test", wd + " is in "},
		{"a = in the binary's path", "/mnt", "/t/a=b/x.test", "holds a ="},
		{"a name that only starts as the folder's", "/mnt", "/mnt2/x.test", ""},
	} {
		h.own = r.own
		if err := h.reaches(r.exe); (err == nil) != (r.says == "") || err != nil && !strings.Contains(err.Error(), r.says) {
			t.Errorf("%s: %v, and want %q", r.name, err, r.says)
		}
	}
	h, calls, _ := standIn(t, true, false, false)
	h.own = filepath.Dir(wd)
	if got := ran(t, h, "", func(string) {}); !got.failed || calls() != "" || !strings.Contains(got.said.String(), " is in ") {
		t.Errorf("failed %v, sudo asked %q, saying %q; want a failure before sudo is asked", got.failed, calls(), &got.said)
	}
}

// due is a testing.TB with a deadline.
type due struct {
	testing.TB
	at time.Time
}

func (d due) Deadline() (time.Time, bool) { return d.at, true }

// What it costs when this fails: a test with a short -timeout ends before the run as root does, and
// leaves it running with its reason unsaid.
func TestTheRunAsRootEndsBeforeTheTestsOwnDeadline(t *testing.T) {
	t.Parallel()
	for _, r := range []struct{ left, least, most time.Duration }{
		{time.Hour, runLimit, runLimit},
		{time.Minute, 40 * time.Second, 50 * time.Second},
		{5 * time.Second, time.Second, time.Second},
	} {
		if got := limitOf(due{t, time.Now().Add(r.left)}, runLimit); got < r.least || got > r.most {
			t.Errorf("with %v left the run has %v, and want %v to %v", r.left, got, r.least, r.most)
		}
	}
}

// ciAtInit is CI as the binary started, read beside started, for the test below.
var ciAtInit = os.Getenv("CI") //nolint:gochecknoglobals // cli.config.3: read once, at init, before TestMain drops it

// What it costs when this fails: a TestMain that drops CI, as testkit's does, has a mount that failed on a
// runner skip, and the skip is taken for a pass. On a machine without CI the test shows only that a
// variable set later is not read.
func TestCIIsReadAsTheBinaryStarted(t *testing.T) { //nolint:paralleltest // serial: it sets CI in the environment
	for _, now := range []string{"", "true"} {
		t.Setenv("CI", now)
		if got, want := here().started.CI, started.Child || underCI(ciAtInit); got != want {
			t.Errorf("with CI %q now, and %q as the binary started, the helper is under CI %v, and want %v", now, ciAtInit, got, want)
		}
	}
}

// What it costs when this fails: root writes a profile, a coverage file or a log over a file of the
// caller's, by a flag this run was given, one a later Go adds included.
func TestNoFlagThatNamesAFileIsHandedToTheRunAsRoot(t *testing.T) {
	t.Parallel()
	flag.VisitAll(func(f *flag.Flag) {
		switch f.Name {
		case "test.v", "test.short", "test.fullpath", "test.paniconexit0":
			return
		}
		if slices.Contains(handedOn(), f.Name) {
			t.Errorf("-%s (%s) is handed on", f.Name, f.Usage)
		}
	})
	for _, name := range handedOn() {
		if flag.Lookup(name) == nil {
			t.Errorf("-%s is handed on, and this Go has no such flag", name)
		}
	}
}

// What it costs when this fails: a mount stands on after its body, in the way of the next one.
func TestTheMountEndsHoweverItsBodyEnds(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]func(){
		"return": func() {}, "Goexit": runtime.Goexit, "panic": func() { panic("the row's") },
	} {
		ends := 0
		h := here()
		h.started = rerun.Start{Child: true, Name: "another test"}
		h.mount = func(host, testing.TB, []string) (string, func()) { return "", func() { ends++ } }
		ran(t, h, "", func(string) { body() })
		if ends != 1 {
			t.Errorf("a body that ends by %s: its mount was ended %d times, and want once", name, ends)
		}
	}
}

// What it costs when this fails: root mounts over the system's own /mnt, where the marker was set by
// hand, and every process of the machine sees it.
func TestNoMountIsMadeInTheMountNamespaceOfTheProcessThatStartedTheRun(t *testing.T) {
	t.Parallel()
	if err := ownMounts(os.Getpid()); err == nil {
		t.Error("ownMounts passes a run whose mount namespace is its parent process's")
	}
	h := here()
	h.own = t.TempDir() // it holds no folder to mount on, so a mount that is tried fails
	if got := outcome(t, func(tb testing.TB) {
		tb.Helper()
		h.mountFUSE(tb, nil)
	}); !got.failed || !strings.Contains(got.said.String(), "no mount namespace of its own") {
		t.Errorf("a mount in the namespace of this process's parent: failed %v, saying %q; want it refused for that", got.failed, &got.said)
	}
}

// What it costs when this fails: a machine that can't mount skips under CI, and a skip is taken for a
// pass, or it fails a person's run.
func TestWhereItCannotMountItSkipsAndUnderCIFails(t *testing.T) {
	t.Parallel()
	for _, ci := range []bool{false, true} {
		h := here()
		h.started = rerun.Start{CI: ci}
		if got := outcome(t, func(tb testing.TB) {
			tb.Helper()
			h.unable(tb, "no /dev/fuse")
		}); got.failed != ci || got.skipped == ci || !strings.Contains(got.said.String(), "no /dev/fuse") {
			t.Errorf("CI %v: failed %v, skipped %v, saying %q", ci, got.failed, got.skipped, &got.said)
		}
	}
}

// A mount past its limit is ended while its body still runs, a call on it then fails, and the test is
// failed for it; nothing of it is left in the run's mount namespace, nor of the run's tmpfs in this one.
//
// What it costs when this fails: a body that hangs on its mount holds the run until its timeout, or a mount or a
// folder of root's stays on the machine.
func TestAMountPastItsLimitIsEnded(t *testing.T) {
	t.Parallel()
	if !Able() {
		// A skip fails the run (tests.admission.5), so the test logs and shows nothing here.
		t.Log("a FUSE mount wants root, which CI's Linux account alone is sure to have by sudo -n, so the row shows nothing")
		return
	}
	h := here()
	h.mount = func(_ host, tb testing.TB, options []string) (string, func()) {
		tb.Helper()
		h.stand = time.Second
		got := outcome(t, func(late testing.TB) {
			late.Helper()
			dir, end := h.mountFUSE(late, options)
			defer end()
			<-time.After(2 * h.stand)
			if _, err := os.Stat(filepath.Join(dir, "f")); err == nil {
				tb.Error("the mount answers past its limit")
			}
		})
		if !got.failed || !strings.Contains(got.said.String(), "did not end within") {
			tb.Errorf("failed %v, saying %q; want a failure that names the limit", got.failed, &got.said)
		}
		if b, err := os.ReadFile("/proc/self/mountinfo"); err != nil || strings.Contains(string(b), "fuse.trust") {
			tb.Errorf("the mount is left in mountinfo, or it can't be read: %v", err)
		}
		return "", func() {}
	}
	h.run(t, "", func(string) {})
	if b, err := os.ReadFile("/proc/self/mountinfo"); !started.Child && (err != nil || strings.Contains(string(b), "go-files-fuserun") || strings.Contains(string(b), "fuse.trust")) {
		t.Errorf("a mount of the run's is in this process's mount namespace, or mountinfo can't be read: %v", err)
	}
}
