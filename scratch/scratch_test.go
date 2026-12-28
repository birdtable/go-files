package scratch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust/trusttest"
)

// dead is the folder of a run that ended, as leave plants it; other is a second one.
const (
	dead  = "run-00000000000000aa"
	other = "run-00000000000000bb"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// base is an empty folder of this account's own, by its path and as a root.
func base(t *testing.T) (dir string, root *os.Root) {
	t.Helper()
	dir = filestest.Private(t)
	root, err := os.OpenRoot(dir)
	must(t, err)
	t.Cleanup(func() { root.Close() })
	return dir, root
}

// leave plants a folder with a file in it, and its free lock file, as a killed run leaves them.
func leave(t *testing.T, root *os.Root, folder, lockFile string) {
	t.Helper()
	must(t, root.Mkdir(folder, 0o700))
	must(t, root.WriteFile(folder+"/out", []byte("x"), 0o600))
	must(t, root.WriteFile(lockFile, nil, 0o600))
}

// holds fails the test unless root holds these names, and no more.
func holds(t *testing.T, what string, root *os.Root, want ...string) {
	t.Helper()
	entries, err := fs.ReadDir(root.FS(), ".")
	must(t, err)
	got := make([]string, 0, len(entries))
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s: the root holds %q, and want %q", what, got, want)
	}
}

// found fails the test unless a sweep of run- answers want, each as its name and held, or err
// for one left with an error.
func found(t *testing.T, what string, root *os.Root, o Options, want ...string) []Found {
	t.Helper()
	all, err := Sweep(root, "run-", o)
	if err != nil {
		t.Fatalf("%s: Sweep = %v", what, err)
	}
	got := make([]string, 0, len(all))
	for _, f := range all {
		s := f.Name
		if f.Held {
			s += " held"
		}
		if f.Err != nil {
			s += " err"
		}
		got = append(got, s)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: Sweep found %q, and want %q: %+v", what, got, want, all)
	}
	return all
}

// What it costs when this fails: a run's files are readable to other accounts, or its folder or
// lock file stays after a run that ended well, and they pile up.
func TestMakeGivesAPrivateFolderAndRemoveLeavesNothing(t *testing.T) {
	t.Parallel()
	dir, root := base(t)
	closing, err := os.OpenRoot(dir)
	must(t, err)
	f, err := Make(closing, "run-")
	must(t, err)
	must(t, closing.Close())
	if got, ok := madeFor("run-", f.Name()+".lock"); !ok || got != f.Name() {
		t.Errorf("Make named its folder %q, and want run- and 16 hex digits", f.Name())
	}
	holds(t, "made", root, f.Name(), f.Name()+".lock")
	fi, err := root.Lstat(f.Name())
	must(t, err)
	if !fi.IsDir() || modeBits && fi.Mode().Perm() != 0o700 {
		t.Errorf("Make made %v, and want a folder of mode 0700", fi.Mode())
	}
	must(t, root.Mkdir(f.Name()+"/sub", 0o700))
	must(t, root.WriteFile(f.Name()+"/sub/x", []byte("x"), 0o400))
	must(t, root.Chmod(f.Name()+"/sub", 0o500))
	for range 2 {
		if err := f.Remove(); err != nil {
			t.Errorf("Remove = %v", err)
		}
		holds(t, "removed", root)
	}
}

// What it costs when this fails: a run's files are removed under it by another run, or by a sweep
// of its own process.
func TestAFolderARunHoldsStaysAndIsSaidAsHeld(t *testing.T) {
	t.Parallel()
	dir, root := base(t)
	mine, err := Make(root, "run-")
	must(t, err)
	theirs, kill := stopped(t, dir, "filled")
	names := []string{mine.Name(), theirs}
	slices.Sort(names)
	all := []string{mine.Name(), mine.Name() + ".lock", theirs, theirs + ".lock"}
	found(t, "by this process", root, Options{}, names[0]+" held", names[1]+" held")
	holds(t, "after a sweep by this process", root, all...)
	out, err := childCmd(t, "sweep", dir).Output()
	if want := fmt.Sprintf("%s true <nil>\n%s true <nil>\n", names[0], names[1]); err != nil || string(out) != want {
		t.Errorf("another process's sweep answered %q, %v; want %q", out, err, want)
	}
	holds(t, "after a sweep by another process", root, all...)
	kill()
	must(t, mine.Remove())
	found(t, "after both ended", root, Options{}, theirs)
	holds(t, "after both ended", root)
}

// What it costs when this fails: each killed run leaves its folder for good, and the disk fills.
func TestAKilledRunsFolderIsTakenWhereverItStopped(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"before lock", "locked", "made", "filled"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			dir, root := base(t)
			name, kill := stopped(t, dir, step)
			kill()
			switch step {
			case "before lock":
				holds(t, "killed", root)
				found(t, "killed", root, Options{})
			case "locked": // a lock file with no folder is taken, and no folder is answered
				holds(t, "killed", root, name+".lock")
				found(t, "killed", root, Options{})
			default:
				holds(t, "killed", root, name, name+".lock")
				found(t, "killed", root, Options{}, name)
			}
			holds(t, "swept", root)
		})
	}
}

// What it costs when this fails: a run is refused its folder, or loses it, only because another
// run's sweep came at the same moment.
func TestASweepAtAnyPointOfAMakeCostsAtMostAName(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	var lost []string
	f, err := makeIn(root, "run-", func(step, name string) {
		switch {
		case step == "before lock" && len(lost) == 0: // a sweep has the new lock file's lock
			l, err := lock.TakeIn(root, name+".lock", "")
			must(t, err)
			t.Cleanup(func() { must(t, l.Release()) })
			lost = append(lost, name)
		case step == "before lock" && len(lost) == 1: // the lock file is not the one that was made
			must(t, root.Symlink("elsewhere", name+".lock"))
			lost = append(lost, name)
		case step == "before lock":
			found(t, step, root, Options{}, sorted(lost[0]+" held", lost[1]+" err")...)
		default:
			found(t, step, root, Options{}, sorted(lost[0]+" held", lost[1]+" err", name+" held")...)
		}
	})
	must(t, err)
	if len(lost) != 2 || slices.Contains(lost, f.Name()) {
		t.Errorf("Make answered %s after it lost %q, and want a third name", f.Name(), lost)
	}
	holds(t, "made", root, f.Name(), f.Name()+".lock", lost[0]+".lock", lost[1]+".lock")
	must(t, f.Remove())
}

func sorted(s ...string) []string {
	slices.Sort(s)
	return s
}

// What it costs when this fails: a Make that can take no lock never ends, or answers a folder
// another holds the lock of.
func TestAMakeThatLosesEveryNameEndsWithNoFolder(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	var want []string
	f, err := makeIn(root, "run-", func(_, name string) {
		l, err := lock.TakeIn(root, name+".lock", "")
		must(t, err)
		t.Cleanup(func() { must(t, l.Release()) })
		want = append(want, name+".lock")
	})
	if f != nil || !lock.IsHeld(err) || len(want) != tries {
		t.Errorf("Make with every lock held = %v, %v after %d names; want Held after %d", f, err, len(want), tries)
	}
	holds(t, "refused", root, want...)
}

// What it costs when this fails: a run is handed a folder that was there before it, or what a link
// there leads to, works among another's files, and removes them when it ends.
func TestMakeGivesUpANameThatIsTaken(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	must(t, root.Mkdir("kept", 0o700))
	var taken []string
	f, err := makeIn(root, "run-", func(step, name string) {
		if step != "locked" || len(taken) == 2 {
			return
		}
		if len(taken) == 0 {
			must(t, root.Mkdir(name, 0o700))
			must(t, root.WriteFile(name+"/theirs", []byte("x"), 0o600))
		} else {
			must(t, root.Symlink("kept", name))
		}
		taken = append(taken, name)
	})
	must(t, err)
	if len(taken) != 2 || slices.Contains(taken, f.Name()) {
		t.Fatalf("Make answered %s with %q taken, and want a third name", f.Name(), taken)
	}
	holds(t, "made", root, "kept", taken[0], taken[1], f.Name(), f.Name()+".lock")
	must(t, f.Remove())
	holds(t, "removed", root, "kept", taken[0], taken[1])
	if b, err := root.ReadFile(taken[0] + "/theirs"); err != nil || string(b) != "x" {
		t.Errorf("the file in the folder that was there holds %q, %v; and want it untouched", b, err)
	}

	want := []string{"kept", taken[0], taken[1]}
	f, err = makeIn(root, "run-", func(step, name string) {
		if step == "locked" {
			must(t, root.Mkdir(name, 0o700))
			want = append(want, name)
		}
	})
	if f != nil || !errors.Is(err, fs.ErrExist) || len(want) != 3+tries {
		t.Errorf("Make with every name taken = %v, %v after %d names; want fs.ErrExist after %d", f, err, len(want)-3, tries)
	}
	holds(t, "every name taken", root, want...)
}

// What it costs when this fails: a Make that fails removes a file it never made.
func TestAFailedMakeRemovesOnlyWhatItMade(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	var name string
	f, err := makeIn(root, "run-", func(step, n string) {
		if step == "free" {
			must(t, root.WriteFile(n, []byte("x"), 0o600))
			name = n
		}
	})
	if f != nil || err == nil || name == "" {
		t.Errorf("Make with a file put at its folder's name %q = %v, %v; and want an error", name, f, err)
	}
	holds(t, "failed", root, name)
}

// What it costs when this fails: a program tells a person to move its folder to a volume with file
// locks where the locks work, or says nothing of them where they are what failed.
func TestOnlyALockThatCannotBeTakenIsErrNoLock(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		what, step string // what plant does, at each name's step
		plant      func(t *testing.T, dir string, root *os.Root, name string)
		noLock     bool
		cause      func(error) bool
	}{
		{"a link in place of the lock file", "before lock", func(t *testing.T, _ string, root *os.Root, name string) {
			t.Helper()
			must(t, root.Symlink("elsewhere", name+".lock"))
		}, true, func(err error) bool { return strings.Contains(err.Error(), "is a link") }},
		{"a root that is closed", "before lock", func(t *testing.T, _ string, root *os.Root, _ string) {
			t.Helper()
			must(t, root.Close())
		}, true, func(err error) bool { return errors.Is(err, fs.ErrClosed) }},
		{"a lock file this account may not open", "before lock", func(t *testing.T, dir string, root *os.Root, name string) {
			t.Helper()
			must(t, root.WriteFile(name+".lock", nil, 0o600))
			trusttest.Deny(t, filepath.Join(dir, name+".lock")) // skipped, saying so, where this account reads it still
		}, true, func(err error) bool { return errors.Is(err, fs.ErrPermission) }},
		{"a lock another holds", "before lock", func(t *testing.T, _ string, root *os.Root, name string) {
			t.Helper()
			l, err := lock.TakeIn(root, name+".lock", "")
			must(t, err)
			t.Cleanup(func() { must(t, l.Release()) })
		}, false, lock.IsHeld},
		{"a folder's name that is taken", "locked", func(t *testing.T, _ string, root *os.Root, name string) {
			t.Helper()
			must(t, root.Mkdir(name, 0o700))
		}, false, func(err error) bool { return errors.Is(err, fs.ErrExist) }},
		{"a folder that cannot be made", "free", func(t *testing.T, _ string, root *os.Root, name string) {
			t.Helper()
			must(t, root.WriteFile(name, nil, 0o600))
		}, false, func(err error) bool { return strings.Contains(err.Error(), "make the folder run-") }},
	} {
		t.Run(row.what, func(t *testing.T) {
			t.Parallel()
			dir, root := base(t)
			f, err := makeIn(root, "run-", func(step, name string) {
				if step == row.step {
					row.plant(t, dir, root, name)
				}
			})
			if f != nil || err == nil || errors.Is(err, ErrNoLock) != row.noLock || !row.cause(err) {
				t.Errorf("Make with %s = %v, %v; want an error that matches ErrNoLock: %v, and its cause", row.what, f, err, row.noLock)
			}
		})
	}
}

// What it costs when this fails: a run that starts while another run sweeps loses its folder.
func TestARunThatStartsInTheMiddleOfASweepKeepsItsFolder(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	leave(t, root, dead, dead+".lock")
	leave(t, root, other, other+".lock")
	var started []*Folder
	found(t, "with a run started at each name", root, Options{Folder: func(lockFile string) (string, bool) {
		f, err := Make(root, "run-")
		must(t, err)
		started = append(started, f)
		return madeFor("run-", lockFile)
	}}, dead, other)
	want := make([]string, 0, len(started))
	for _, f := range started {
		if _, err := root.Lstat(f.Name() + ".lock"); err != nil {
			t.Errorf("a run started mid-sweep lost its lock file: %v", err)
		}
		want = append(want, f.Name()+" held")
	}
	found(t, "the next sweep", root, Options{}, sorted(want...)...)
	for _, f := range started {
		must(t, f.Remove())
	}
	holds(t, "all ended", root)
}

// What it costs when this fails: a program that only says what is left removes it, or makes lock
// files, or says what a sweep would not do.
func TestADrySweepChangesNothingAndFindsWhatASweepDoes(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	leave(t, root, dead, dead+".lock")
	must(t, root.WriteFile("run-00000000000000cc.lock", nil, 0o600)) // of no folder
	must(t, root.Mkdir("run-00000000000000dd.lock", 0o700))          // no lock file
	f, err := Make(root, "run-")
	must(t, err)
	look := func() (said []string) {
		must(t, fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
			must(t, err)
			fi, err := d.Info()
			must(t, err)
			said = append(said, fmt.Sprint(name, fi.Mode(), fi.Size(), fi.ModTime().UnixNano()))
			return nil
		}))
		return said
	}
	want := sorted(dead, "run-00000000000000dd err", f.Name()+" held")
	before := look()
	found(t, "dry", root, Options{Dry: true}, want...)
	if after := look(); !slices.Equal(after, before) {
		t.Errorf("a dry sweep changed the root:\n%q\nand before it:\n%q", after, before)
	}
	found(t, "not dry", root, Options{}, want...)
	holds(t, "swept", root, f.Name(), f.Name()+".lock", "run-00000000000000dd.lock")
	must(t, f.Remove())
}

// What it costs when this fails: a folder that could not be removed once is left for good, with
// nothing said, or keeps the folders after it from being removed.
func TestAFolderThatCannotBeRemovedIsSaidAndTakenByALaterSweep(t *testing.T) {
	t.Parallel()
	dir, root := base(t)
	f, err := Make(root, "run-")
	must(t, err)
	leave(t, root, dead, dead+".lock")
	leave(t, root, "run-ffffffffffffffff", "run-ffffffffffffffff.lock")
	for _, name := range []string{f.Name(), dead} {
		must(t, root.Mkdir(name+"/shut", 0o700))
		must(t, root.WriteFile(name+"/shut/x", []byte("x"), 0o600))
	}
	t.Cleanup(func() { // after Deny's own cleanups, so once both can be removed
		if t.Skipped() {
			must(t, f.Remove())
			return
		}
		found(t, "once they can be removed", root, Options{}, sorted(f.Name(), dead)...)
		holds(t, "once they can be removed", root)
	})
	trusttest.Deny(t, filepath.Join(dir, f.Name(), "shut")) // skipped, saying so, where this account reads it still
	trusttest.Deny(t, filepath.Join(dir, dead, "shut"))
	if err := f.Remove(); err == nil || !strings.Contains(err.Error(), f.Name()) {
		t.Errorf("Remove of a folder that cannot be removed = %v, and want its name said", err)
	}
	left := []string{f.Name(), f.Name() + ".lock", dead, dead + ".lock"}
	found(t, "while two cannot be removed", root, Options{}, append(sorted(f.Name()+" err", dead+" err"), "run-ffffffffffffffff")...)
	holds(t, "while two cannot be removed", root, left...)
}

// What it costs when this fails: a lock file this account may not open is taken for one that is
// just going, and what a sweep never could remove is never said.
func TestALockFileThatCannotBeOpenedIsSaid(t *testing.T) {
	t.Parallel()
	dir, root := base(t)
	leave(t, root, dead, dead+".lock")
	trusttest.Deny(t, filepath.Join(dir, dead+".lock")) // skipped, saying so, where this account reads it still
	for _, dry := range []bool{true, false} {
		all := found(t, "with a lock file denied", root, Options{Dry: dry}, dead+" err")
		if len(all) == 1 && !errors.Is(all[0].Err, fs.ErrPermission) {
			t.Errorf("dry %v: a lock file denied is said as %v, and want fs.ErrPermission", dry, all[0].Err)
		}
	}
	holds(t, "with a lock file denied", root, dead, dead+".lock")
}

// What it costs when this fails: a run whose work went well ends in an error about a lock file.
func TestALockFileThatStaysOnceItsFolderIsGoneIsNoError(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	leave(t, root, dead, "taken")
	must(t, root.MkdirAll("stays/x", 0o700)) // no removal takes a folder that holds a name
	l, err := lock.TakeIn(root, "taken", "")
	must(t, err)
	if err := drop(root, "stays", dead, l); err != nil {
		t.Errorf("the removal with a lock file that stays = %v, and want nil", err)
	}
	holds(t, "removed", root, "stays", "taken")
	l, err = lock.TakeIn(root, "taken", "")
	if err != nil {
		t.Fatalf("the lock was not let go: %v", err)
	}
	must(t, l.Release())
}

// oneRun is a run in root: it makes a folder, writes to it, has a sweep of the root made beside it,
// and removes it. It answers what went wrong, for a goroutine to say.
func oneRun(root *os.Root, sweep func() []Found) (err error) {
	f, err := Make(root, "run-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Remove()) }()
	file := f.Name() + "/out"
	if err := root.WriteFile(file, []byte(f.Name()), 0o600); err != nil {
		return fmt.Errorf("write in the folder: %w", err)
	}
	all := sweep()
	if !slices.ContainsFunc(all, func(o Found) bool { return o.Name == f.Name() && o.Held && o.Err == nil }) {
		return fmt.Errorf("a sweep beside the run that holds %s answered %v, and want it held", f.Name(), all)
	}
	got, err := root.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read in the folder after a sweep beside its run: %w", err)
	}
	if string(got) != f.Name() {
		return fmt.Errorf("%s after a sweep beside its run holds %q, and want %q", file, got, f.Name())
	}
	return nil
}

// Runs make, use and remove their folders side by side while sweeps of the same root go on, each run
// having at least one made while it holds its folder. One sweeper in three only looks.
//
// What it costs when this fails: under load a sweep takes a folder from under the run that uses it,
// or a run or a sweep where all went well ends in an error.
func TestRunsBesideSweepsKeepTheirFoldersAndLeaveNothing(t *testing.T) {
	t.Parallel()
	const runs, each, sweepers = 8, 25, 3
	_, root := base(t)
	asks := make(chan chan<- []Found)
	var running, sweeping sync.WaitGroup
	for n := range sweepers {
		sweeping.Go(func() {
			for answer := range asks {
				all, err := Sweep(root, "run-", Options{Dry: n == 0})
				if err != nil {
					t.Errorf("a sweep beside runs = %v", err)
				}
				for _, f := range all {
					if f.Err != nil {
						t.Errorf("a sweep beside runs says of %s: %v", f.Name, f.Err)
					}
				}
				answer <- all
			}
		})
	}
	for range runs {
		running.Go(func() {
			answer := make(chan []Found)
			for range each {
				if err := oneRun(root, func() []Found { asks <- answer; return <-answer }); err != nil {
					t.Errorf("a run beside sweeps: %v", err)
				}
			}
		})
	}
	running.Wait()
	close(asks)
	sweeping.Wait()
	found(t, "a sweep after them all", root, Options{}) // no folder is left; a lock file alone may be, and goes now
	holds(t, "after them all", root)
}

// What it costs when this fails: a run whose lock did not end as it should says that all went well.
func TestALockThatCannotBeLetGoIsSaid(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	f, err := Make(root, "run-")
	must(t, err)
	must(t, root.MkdirAll("note/x", 0o700)) // Release removes the lock's note, and no removal takes a folder that holds a name
	must(t, f.held.Release())
	f.held, err = lock.TakeIn(root, f.Name()+".lock", "note")
	must(t, err)
	if err := f.Remove(); err == nil || !strings.Contains(err.Error(), "let go of the lock "+f.Name()+".lock") {
		t.Errorf("Remove with a lock that cannot be let go = %v, and want its lock file said", err)
	}
	found(t, "the next sweep", root, Options{}) // the folder went, so there is none to speak of
	holds(t, "the next sweep", root, "note")
}

// What it costs when this fails: a link planted in the root, or in a run's folder, has a sweep
// remove or lock what it leads to, a project's own folder perhaps.
func TestNoLinkIsFollowed(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	must(t, root.Mkdir("kept", 0o700))
	must(t, root.WriteFile("kept/x", []byte("x"), 0o600))
	leave(t, root, dead, dead+".lock")
	must(t, root.Symlink("../kept", dead+"/link"))
	must(t, root.Symlink("kept", other)) // a link in place of a folder, its lock free
	must(t, root.WriteFile(other+".lock", nil, 0o600))
	must(t, root.Mkdir("run-00000000000000cc", 0o700)) // a link in place of a lock file
	must(t, root.Symlink("kept/x", "run-00000000000000cc.lock"))
	all := found(t, "with links", root, Options{}, dead, other, "run-00000000000000cc err")
	if err := all[len(all)-1].Err; !errors.Is(err, fs.ErrInvalid) || !strings.Contains(err.Error(), "run-00000000000000cc.lock") {
		t.Errorf("a link in place of a lock file is said as %v, and want its name, matching fs.ErrInvalid", err)
	}
	holds(t, "swept", root, "kept", "run-00000000000000cc", "run-00000000000000cc.lock")
	if b, err := root.ReadFile("kept/x"); err != nil || string(b) != "x" {
		t.Errorf("what the links lead to holds %q, %v; and want it untouched", b, err)
	}
}

// What it costs when this fails: one program, or one part of it, removes the folders of another
// that shares its root, or a folder nothing says is done with.
func TestASweepTakesTheNamesOfItsOwnPrefixAlone(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	leave(t, root, dead, dead+".lock")
	var kept []string
	for _, n := range []string{
		"job-00000000000000aa",     // another prefix
		"my-run-00000000000000aa",  // a longer one that ends as this one
		"run-a00000000000000aa",    // one digit more
		"run-0000000000000aa",      // one less
		"run-00000000000000AA-old", // more than a name of Make's
		"run-0000000000000xyz",     // no hex digits
		"run-00000000000000CC",     // upper-case ones, which Make never gives
	} {
		leave(t, root, n, n+".lock")
		kept = append(kept, n, n+".lock")
	}
	must(t, root.Mkdir(other, 0o700)) // no lock file
	must(t, root.WriteFile("run-00000000000000ee.lock.old", nil, 0o600))
	kept = append(kept, other, "run-00000000000000ee.lock.old")
	found(t, "beside others", root, Options{}, dead)
	holds(t, "beside others", root, kept...)
}

// What it costs when this fails: a program that made its folders by names of its own can never
// sweep the ones its last version left, or a wrong answer of its own has a sweep remove what is no
// scratch folder.
func TestFoldersOfOlderNamesAreSweptByOptionsFolder(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	leave(t, root, "run-old1", "held-old1")
	leave(t, root, "run-old2", "held-old2")
	leave(t, root, dead, dead+".lock") // of Make's names, which this Folder passes over
	l, err := lock.TakeIn(root, "held-old2", "")
	must(t, err)
	older := func(lockFile string) (string, bool) {
		x, ok := strings.CutPrefix(lockFile, "held-")
		return "run-" + x, ok
	}
	found(t, "dry, by the older names", root, Options{Dry: true, Folder: older}, "run-old1", "run-old2 held")
	found(t, "by the older names", root, Options{Folder: older}, "run-old1", "run-old2 held")
	holds(t, "by the older names", root, "run-old2", "held-old2", dead, dead+".lock")
	found(t, "by Make's names", root, Options{}, dead)
	must(t, l.Release())
	found(t, "once the run ended", root, Options{Folder: older}, "run-old2")
	holds(t, "once the run ended", root)

	must(t, root.WriteFile("run-lock", nil, 0o600))
	must(t, root.Mkdir("job-1", 0o700))
	must(t, root.MkdirAll("run-a/b", 0o700))
	for _, wrong := range []string{"", ".", "..", "job-1", "run-a/b", `run-a\b`, "run-a/../job-1", "run-lock", "RUN-LOCK"} {
		all, err := Sweep(root, "run-", Options{Folder: func(lockFile string) (string, bool) { return wrong, lockFile == "run-lock" }})
		if err != nil || len(all) != 1 || all[0].Held || !errors.Is(all[0].Err, fs.ErrInvalid) {
			t.Errorf("Sweep with a Folder that answers %q = %+v, %v; want it refused in Err, matching fs.ErrInvalid", wrong, all, err)
		}
		holds(t, fmt.Sprintf("with a Folder that answers %q", wrong), root, "run-lock", "job-1", "run-a")
	}
	if _, err := root.Lstat("run-a/b"); err != nil {
		t.Errorf("a folder below the root is gone: %v", err)
	}
}

// What it costs when this fails: a program that forgets its prefix sweeps every program's folders.
func TestAPrefixThatNamesNoFolderOfItsOwnIsRefused(t *testing.T) {
	t.Parallel()
	_, root := base(t)
	leave(t, root, dead, dead+".lock")
	for _, prefix := range []string{"", "a/b", `a\b`, "../a", "a:b", "a\x00"} {
		if f, err := Make(root, prefix); f != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Make(%q) = %v, %v; want it refused, matching fs.ErrInvalid", prefix, f, err)
		}
		if all, err := Sweep(root, prefix, Options{}); all != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Sweep(%q) = %v, %v; want it refused, matching fs.ErrInvalid", prefix, all, err)
		}
		holds(t, "refused", root, dead, dead+".lock")
	}
}
