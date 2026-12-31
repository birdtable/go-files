package lock

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// A probe of a lock another process holds is true, with the holder its note names, by path and
// below a root, and leaves the lock the holder's; once the holder lets go, a probe is false.
//
// What it costs when this fails: a program that asks whether a run is going says no while one is,
// and starts a second, or cannot say which process to wait for.
func TestAProbeOfALockAnotherProcessHoldsIsTrueWithItsHolder(t *testing.T) {
	t.Parallel()
	path := tempLock(t)
	cmd, in := holding(t, path)
	pid := cmd.Process.Pid
	if h, held, err := Probe(path, path+".holder"); err != nil || !held || h.By != pid {
		t.Fatalf("Probe beside the helper %d: %#v, %v, %v, and want it held by the helper", pid, h, held, err)
	}
	root := openRoot(t, filepath.Dir(path))
	if h, held, err := ProbeIn(root, "app.lock", "app.lock.holder"); err != nil || !held || h.By != pid {
		t.Fatalf("ProbeIn beside the helper %d: %#v, %v, %v, and want it held by the helper", pid, h, held, err)
	}
	if h, held, err := Probe(path, ""); err != nil || !held || h != (Held{}) {
		t.Errorf("Probe with no note: %#v, %v, %v, and want held by Held{}", h, held, err)
	}
	if _, err := Take(path, path+".holder"); !IsHeld(err) {
		t.Fatalf("a Take after the probes: %v, and want the helper's lock still held", err)
	}
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if h, held, err := Probe(path, path+".holder"); err != nil || held || h != (Held{}) {
		t.Errorf("Probe after the helper let go: %#v, %v, %v, and want false", h, held, err)
	}
}

// A holder killed (SIGKILL, TerminateProcess) is not held by a probe, though the note it wrote is
// still there to read: on Unix at once, and on Windows once the system drops the dead process's
// lock, which a Wait with no note to remove waits for.
//
// What it costs when this fails: a crashed run's note is taken as a run still going, and every
// later run is told to wait for a process that is gone.
func TestAProbeOfAKilledHoldersLockIsFalseThoughItsNoteStays(t *testing.T) {
	t.Parallel()
	path := tempLock(t)
	cmd, _ := holding(t, path)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // it was killed, so it fails
	dropped(t, path)
	if h, held, err := Probe(path, path+".holder"); err != nil || held || h != (Held{}) {
		t.Errorf("Probe of the killed holder's lock: %#v, %v, %v, and want false", h, held, err)
	}
	if h, _, err := Holder(path + ".holder"); err != nil || h.By != cmd.Process.Pid {
		t.Errorf("the killed holder's note: %#v, %v, and want it still naming %d", h, err, cmd.Process.Pid)
	}
}

// A probe of a lock file that is not there is false, by path and below a root, and makes nothing:
// neither the file nor its note.
//
// What it costs when this fails: a program that only asks whether a run is going leaves files
// behind, made with whatever mode and owner the asker has.
func TestAProbeOfAMissingLockFileIsFalseAndMakesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "app.lock")
	if h, held, err := Probe(path, path+".holder"); err != nil || held || h != (Held{}) {
		t.Errorf("Probe of a missing file: %#v, %v, %v, and want false", h, held, err)
	}
	if h, held, err := ProbeIn(openRoot(t, dir), "app.lock", "app.lock.holder"); err != nil || held || h != (Held{}) {
		t.Errorf("ProbeIn of a missing file: %#v, %v, %v, and want false", h, held, err)
	}
	if names, err := os.ReadDir(dir); err != nil || len(names) != 0 {
		t.Errorf("the folder after the probes holds %v, %v, and want nothing", names, err)
	}
}

// A probe of a lock whose folder is not there, one missing or two, is false, with the note beside the
// lock, in a folder that is there, or none, by path and below a root, and makes nothing.
//
// What it costs when this fails: a program that has never run on a computer asks whether a run is
// going, is told of an error, and cannot start for the first time.
func TestAProbeOfALockWhoseFolderIsMissingIsFalseAndMakesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := openRoot(t, dir)
	for _, name := range []string{filepath.Join("none", "app.lock"), filepath.Join("none", "below", "app.lock")} {
		for _, note := range []string{name + ".holder", "app.lock.holder", ""} {
			byPath := note
			if note != "" {
				byPath = filepath.Join(dir, note)
			}
			if h, held, err := Probe(filepath.Join(dir, name), byPath); err != nil || held || h != (Held{}) {
				t.Errorf("Probe of %s with the note %q: %#v, %v, %v, and want false", name, note, h, held, err)
			}
			if h, held, err := ProbeIn(root, name, note); err != nil || held || h != (Held{}) {
				t.Errorf("ProbeIn of %s with the note %q: %#v, %v, %v, and want false", name, note, h, held, err)
			}
		}
	}
	if names, err := os.ReadDir(dir); err != nil || len(names) != 0 {
		t.Errorf("the folder after the probes holds %v, %v, and want nothing", names, err)
	}
}

// A probe whose note's folder alone is not there answers for the lock: held by nobody it can name
// while the lock is held, and false once it is free, by path and below a root. No folder is made.
//
// What it costs when this fails: a run that is going is not seen, or a free lock is an error, for a
// note nobody has written yet.
func TestAProbeWhoseNotesFolderIsMissingAnswersForTheLock(t *testing.T) {
	t.Parallel()
	path := tempLock(t)
	dir := filepath.Dir(path)
	root := openRoot(t, dir)
	note := filepath.Join("none", "app.lock.holder")
	probes := func(want bool) {
		t.Helper()
		if h, held, err := Probe(path, filepath.Join(dir, note)); err != nil || held != want || h != (Held{}) {
			t.Errorf("Probe: %#v, %v, %v, and want %v and Held{}", h, held, err, want)
		}
		if h, held, err := ProbeIn(root, "app.lock", note); err != nil || held != want || h != (Held{}) {
			t.Errorf("ProbeIn: %#v, %v, %v, and want %v and Held{}", h, held, err, want)
		}
	}
	l := take(t, path)
	probes(true)
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	probes(false)
	if _, err := os.Lstat(filepath.Join(dir, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the note's folder after the probes: %v, and want it missing still", err)
	}
}

// A link at the lock path is refused by a probe, dangling or not, by path and below a root, and
// what it leads to is not opened: a target this process holds would read as held, and a missing
// one stays missing. A note that cleans to the lock's path, and a name or a note that leaves the
// root, are refused as Take and TakeIn refuse them.
//
// What it costs when this fails: whoever can put a link where a program keeps its lock has it
// report a lock of their choosing as the program's, held or free.
func TestAProbeRefusesALinkAtTheLockPathAndNeverOpensItsTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := filepath.Join(dir, "precious")
	take(t, target)
	path := filepath.Join(dir, "app.lock")
	plantLink(t, target, path)
	if h, held, err := Probe(path, ""); err == nil || held || h != (Held{}) {
		t.Errorf("Probe through a link: %#v, %v, %v, and want a refusal", h, held, err)
	}
	root := openRoot(t, dir)
	if h, held, err := ProbeIn(root, "app.lock", ""); err == nil || held || h != (Held{}) {
		t.Errorf("ProbeIn through a link: %#v, %v, %v, and want a refusal", h, held, err)
	}
	missing := filepath.Join(dir, "missing")
	dangling := filepath.Join(dir, "dangling.lock")
	plantLink(t, missing, dangling)
	if _, held, err := Probe(dangling, ""); err == nil || held {
		t.Errorf("Probe through a dangling link: %v, %v, and want a refusal", held, err)
	}
	if _, err := os.Lstat(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Probe through a dangling link made its target: %v", err)
	}
	other := filepath.Join(dir, "other.lock")
	if _, held, err := Probe(other, other); !errors.Is(err, errNoteIsLock) || held {
		t.Errorf("Probe with the lock's own path as the note: %v, %v, and want errNoteIsLock", held, err)
	}
	for _, name := range []string{"../app.lock", "..", "a/../.."} {
		if _, held, err := ProbeIn(root, name, ""); err == nil || held {
			t.Errorf("ProbeIn(%s): %v, %v, and want a refusal", name, held, err)
		}
	}
	for _, note := range []string{"..", "a/../.."} { // a note whose last element is .. is refused before any open
		if _, held, err := ProbeIn(root, "other.lock", note); err == nil || held {
			t.Errorf("ProbeIn with the note %s: %v, %v, and want a refusal", note, held, err)
		}
	}
}

// A Wait wins a lock nobody holds while another goroutine probes it in a tight loop, round after
// round: a probe's shared lock is held for an instant, and Wait tries again past it. Each round's
// Wait is ended after 20 tries, each made once a probe has let go since the try before it, and
// never by a clock: a probe whose thread a loaded system sets aside while it holds its shared lock
// holds it that long, past any deadline the row could set (a 100 ms one ran out on windows-latest,
// go-files run 46707959215). The Wait is Wait's own acquire, with a count of its tries as between.
//
// What it costs when this fails: a program whose status command probes the lock keeps the run it
// reports on from ever starting.
func TestAShortWaitWinsWhileAnotherGoroutineProbesInATightLoop(t *testing.T) {
	t.Parallel()
	path := tempLock(t)
	if err := take(t, path).Release(); err != nil { // the lock file made, so every probe opens and locks it
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	var probes atomic.Int64 // probes done, each one's shared lock let go
	var wg sync.WaitGroup
	wg.Go(func() {
		for ctx.Err() == nil {
			if _, _, err := Probe(path, path+".holder"); err != nil {
				t.Error(err)
				return
			}
			probes.Add(1)
		}
	})
	defer wg.Wait()
	defer stop()
	const tries = 20
	for range 20 {
		round, cancel := context.WithCancel(ctx)
		seen, counted := probes.Load(), 0
		l, err := acquire(in{}, path, path+".holder", waiter(round), func() { // before each try
			if n := probes.Load(); n > seen {
				seen, counted = n, counted+1
			}
			if counted == tries {
				cancel() // this try is the last
			}
		}, false)
		cancel()
		if err != nil {
			t.Fatalf("a Wait beside the probes lost %d tries, each made once a probe had let go since the try before: %v", counted, err)
		}
		if err := l.Release(); err != nil {
			t.Fatal(err)
		}
	}
}

// A Take from a second process while a probe holds its shared lock, held there at a test seam,
// is declined with Held, never refused for sharing on Windows, and a Take after the probe lets go
// wins: the probe's handle shares read and write, as Take's does.
//
// What it costs when this fails: a status command run beside a program's start makes that start
// fail with an error it cannot tell from a broken lock, or keeps the lock after it returns.
func TestATakeBesideAProbeIsHeldAndTheNextTakeWins(t *testing.T) {
	t.Parallel()
	path := tempLock(t)
	if err := take(t, path).Release(); err != nil { // the lock file made, so the probe opens and locks it
		t.Fatal(err)
	}
	var beside string
	_, _, held, err := probe(in{}, path, path+".holder", func() {
		out, err := helperCmd(t, "try", path).Output()
		beside = strings.TrimSpace(string(out))
		if err != nil {
			t.Errorf("the Take beside the probe: %v, %s", err, exitStderr(err))
		}
	})
	if err != nil || held {
		t.Fatalf("the probe: %v, %v, and want false", held, err)
	}
	if beside != "held" {
		t.Errorf("the Take beside the probe said %q, and want held", beside)
	}
	if out, err := helperCmd(t, "try", path).Output(); err != nil || strings.TrimSpace(string(out)) != "won" {
		t.Errorf("the Take after the probe said %q, %v, %s, and want won", out, err, exitStderr(err))
	}
}
