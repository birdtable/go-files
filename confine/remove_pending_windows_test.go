package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// pending makes the file or empty folder at path delete-pending, as another process's removal
// leaves it while that process holds it open: opened sharing all, and marked for deletion by
// FileDispositionInfo, without POSIX semantics, so its name stays until the handle closes. It
// fails the test unless a look at path is then refused with ERROR_ACCESS_DENIED, as every open of
// a delete-pending name is, and answers let, which closes the handle once; the test's end does too.
func pending(t *testing.T, path string) (let func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	must(t, err)
	h, err := windows.CreateFile(name, windows.DELETE|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	must(t, err)
	var once sync.Once
	var closed error
	let = func() { once.Do(func() { closed = windows.CloseHandle(h) }) }
	t.Cleanup(func() {
		let()
		if closed != nil {
			t.Errorf("the handle holding %s delete-pending did not close: %v", path, closed)
		}
	})
	del := byte(1) // FILE_DISPOSITION_INFO's DeleteFile
	must(t, windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &del, 1))
	if _, err := os.Lstat(path); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("%s marked for deletion and held open looks %v, and want it delete-pending, refused with ERROR_ACCESS_DENIED", path, err)
	}
	return let
}

// A name another process removed and still holds open is delete-pending, and counts as removed,
// as a name gone does: where RemoveAll's look finds it, where its remove does, and where the open
// of a folder to empty it does. Each answers nil, and the name is gone once the handle is let go.
//
// What it costs when this fails: two sweeps of one tree at once on Windows, as two cleanups of a
// run's home are, fail at random with "Access is denied." where os.RemoveAll answers nil
// (go-files PR 69's Windows job, run 46260258689).
func TestOnWindowsRemoveAllCountsADeletePendingNameAsRemoved(t *testing.T) {
	t.Parallel()
	for what, remove := range map[string]func(*os.Root, string) error{"RemoveAll": RemoveAll, "RemoveAllOwned": RemoveAllOwned} {
		dir := t.TempDir()
		must(t, os.WriteFile(filepath.Join(dir, "f.txt"), []byte("f"), 0o644))
		let := pending(t, filepath.Join(dir, "f.txt"))
		if err := remove(rootAt(t, dir), "f.txt"); err != nil {
			t.Errorf("%s of a name delete-pending at its look: %v, and want nil", what, err)
		}
		let()
		gone(t, dir, "f.txt")
	}
	for _, c := range []struct {
		name, step string
		makeIt     func(string) error
		tries      int // removes refused: the one the look ends the wait at, or none
	}{
		{"a file delete-pending at its remove", stepRemoving, func(p string) error { return os.WriteFile(p, []byte("i"), 0o644) }, 1},
		{"a folder delete-pending at its open, to empty it", stepLooked, func(p string) error { return os.Mkdir(p, 0o755) }, 0},
	} {
		dir := t.TempDir()
		must(t, os.Mkdir(filepath.Join(dir, "tree"), 0o755))
		inner := filepath.Join(dir, "tree", "inner")
		must(t, c.makeIt(inner))
		var let func()
		tries := 0
		err := removeAll(rootAt(t, dir), filepath.Join("tree", "inner"), func(step string) {
			if step == c.step && let == nil {
				let = pending(t, inner)
			}
			if step == stepTried {
				tries++
			}
		}, noOwner)
		if let == nil || err != nil {
			t.Errorf("RemoveAll of %s (reached %v): %v, and want nil", c.name, let != nil, err)
			continue
		}
		if tries != c.tries {
			t.Errorf("RemoveAll of %s had its remove refused %d times, and want %d: no wait", c.name, tries, c.tries)
		}
		let()
		gone(t, dir, filepath.Join("tree", "inner"))
	}
}

// A name delete-pending at RemoveAll's look, and gone by the time the denial is looked into,
// as the other sweep's handle closes between the two, counts as removed: the look again finds
// nothing at the name. RemoveAll and RemoveAllOwned each answer nil, for a file and for a folder.
//
// What it costs when this fails: two sweeps of one tree at once on Windows still fail at random
// with "statat <name>: Access is denied." on a name that is not there, where os.RemoveAll answers
// nil, whenever the other sweep lets its name go in that gap.
func TestOnWindowsRemoveAllCountsANameGoneSinceItsDenialAsRemoved(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		makeIt func(string) error
	}{
		{"a file", func(p string) error { return os.WriteFile(p, []byte("f"), 0o644) }},
		{"a folder", func(p string) error { return os.Mkdir(p, 0o755) }},
	} {
		for what, owner := range map[string]int{"RemoveAll": noOwner, "RemoveAllOwned": os.Geteuid()} {
			dir := t.TempDir()
			must(t, c.makeIt(filepath.Join(dir, "x")))
			let := pending(t, filepath.Join(dir, "x"))
			reached := false
			err := removeAll(rootAt(t, dir), "x", func(step string) {
				if step == stepRefused {
					reached = true
					let()
				}
			}, owner)
			if !reached || err != nil {
				t.Errorf("%s of %s delete-pending at its look and gone before its denial is looked into (reached %v): %v, and want nil", what, c.name, reached, err)
			}
			gone(t, dir, "x")
		}
	}
}

// Remove of a name another process removed and still holds open answers, at the try that finds it
// so, an *fs.PathError that names it, matches fs.ErrNotExist and not fs.ErrPermission, and says
// what became of it: a file and an empty folder at the first try, with no wait taken; one let go
// between that try and the look into its denial, there too; and a file first held open live, at
// the first try after its removal. The tries are counted, never timed.
//
// What it costs when this fails: a caller racing another remover waits 635 ms and is told it may not
// remove a file that is on its way out, or is told it removed one it did not.
func TestOnWindowsRemoveOfADeletePendingNameIsNotExistAtOnce(t *testing.T) {
	t.Parallel()
	file := func(p string) error { return os.WriteFile(p, []byte("f"), 0o644) }
	for _, c := range []struct {
		name   string
		makeIt func(string) error
		before func(path string) (at func(try int)) // run once made; at, at each try refused
		tries  int
	}{
		{"a file delete-pending", file, func(p string) func(int) { pending(t, p); return func(int) {} }, 1},
		{"a folder delete-pending", func(p string) error { return os.Mkdir(p, 0o755) }, func(p string) func(int) { pending(t, p); return func(int) {} }, 1},
		{"a file let go before its denial is looked into", file, func(p string) func(int) { let := pending(t, p); return func(int) { let() } }, 1},
		{"a file held live for two tries, then delete-pending", file, func(p string) func(int) {
			let := heldOpen(t, p)
			return func(try int) {
				if try == 2 {
					let()
					pending(t, p)
				}
			}
		}, 3},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "x")
		must(t, c.makeIt(path))
		at, tries := c.before(path), 0
		err := remove(rootAt(t, dir), "x", func(step string) {
			if step == stepTried {
				tries++
				at(tries)
			}
		})
		if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != "x" || !errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "another process removed it") {
			t.Errorf("Remove of %s: %v, and want an *fs.PathError naming x that says another process removed it, matching fs.ErrNotExist and not fs.ErrPermission", c.name, err)
		}
		if tries != c.tries {
			t.Errorf("Remove of %s was refused %d times, and want %d: no wait once it is delete-pending", c.name, tries, c.tries)
		}
	}
}

// Remove of a file that is there keeps its window and its refusal: one another process holds open,
// and one this account may not remove, are each tried in the window's every try, and past it
// answer fs.ErrPermission and not fs.ErrNotExist, and the file stays. A denial that cannot be
// looked into, as its folder cannot be opened again, stays a denial, though its name is
// delete-pending.
//
// What it costs when this fails: a caller that takes fs.ErrNotExist for done goes on with the file
// still there, or a scanner's moment on a file fails its removal.
func TestOnWindowsRemoveOfALiveFileKeepsItsWindowAndItsRefusal(t *testing.T) {
	t.Parallel()
	const windowTries = 8 // the first, and one after each wait of 5, 10, 20, 40, 80, 160 and 320 ms
	for what, makeIt := range map[string]func(dir string) (name string){
		"a file held open": func(dir string) string {
			must(t, os.WriteFile(filepath.Join(dir, "live.txt"), []byte("d"), 0o644))
			heldOpen(t, filepath.Join(dir, "live.txt"))
			return "live.txt"
		},
		"a file whose list denies its removal": func(dir string) string { return removalDenied(t, dir) },
	} {
		dir := t.TempDir()
		name, tries := makeIt(dir), 0
		err := remove(rootAt(t, dir), name, func(step string) {
			if step == stepTried {
				tries++
			}
		})
		if _, ok := errors.AsType[*fs.PathError](err); !ok || !errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Remove of %s: %v, and want an *fs.PathError matching fs.ErrPermission and not fs.ErrNotExist", what, err)
		}
		if tries != windowTries {
			t.Errorf("Remove of %s was refused %d times, and want %d, the window's every try", what, tries, windowTries)
		}
		holds(t, dir, name, "d")
	}
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o644))
	pending(t, filepath.Join(dir, "x"))
	root := rootAt(t, dir)
	must(t, root.Close())
	if deniedGone(root, "x", windows.ERROR_ACCESS_DENIED) {
		t.Error("a denial in a folder that cannot be opened again counts as its name's going, and want it kept a denial")
	}
}

// removalDenied makes held/denied.txt in dir, holding d, a file whose list denies its removal, in a
// folder that grants no removal of what it holds, and answers its name. The test's end lets both
// be removed.
func removalDenied(t *testing.T, dir string) (name string) {
	t.Helper()
	held := filepath.Join(dir, "held")
	must(t, os.Mkdir(held, 0o755))
	file := filepath.Join(held, "denied.txt")
	must(t, os.WriteFile(file, []byte("d"), 0o644))
	u, err := windows.GetCurrentThreadEffectiveToken().GetTokenUser()
	must(t, err)
	me := u.User.Sid.String()
	t.Cleanup(func() { // so the test's folder can be removed: the owner may always change the list
		dacl(t, file, "D:P(A;;FA;;;"+me+")")
		dacl(t, held, "D:P(A;OICI;FA;;;"+me+")")
	})
	dacl(t, file, "D:P(A;;0x1E01FF;;;"+me+")") // FILE_ALL_ACCESS without DELETE
	dacl(t, held, "D:P(A;;0x1F01BF;;;"+me+")") // FILE_ALL_ACCESS without FILE_DELETE_CHILD
	if err := os.Remove(file); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("os.Remove of a file whose removal its list and its folder's deny: %v, and want a denial", err)
	}
	return filepath.Join("held", "denied.txt")
}

// A denial that is not a name's being delete-pending stays the refusal it is: a file whose list
// denies its removal, in a folder that grants no removal of what it holds, is refused by RemoveAll
// and RemoveAllOwned, of the file and of the folder holding it, with an *fs.PathError naming the
// file and matching fs.ErrPermission, and the file stays.
//
// What it costs when this fails: a tree RemoveAll could not clear answers nil, a denial taken for a
// name another process removed, and a caller that checks the error goes on with the tree still there.
func TestOnWindowsRemoveAllKeepsADenialThatIsNotDeletePendingARefusal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	denied := removalDenied(t, dir)
	for what, remove := range map[string]func(*os.Root, string) error{"RemoveAll": RemoveAll, "RemoveAllOwned": RemoveAllOwned} {
		for _, name := range []string{denied, "held"} {
			err := remove(rootAt(t, dir), name)
			if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != "held/denied.txt" || !errors.Is(err, fs.ErrPermission) {
				t.Errorf("%s of %s, whose file is denied its removal: %v, and want an *fs.PathError naming held/denied.txt and matching fs.ErrPermission", what, name, err)
			}
		}
	}
	holds(t, dir, denied, "d")
}

// nothingLive, asked of a folder whose removal was refused as not empty, is true where waiting
// may let it pass: it holds only delete-pending names, it holds nothing (the last one let go since
// the refusal), or it is gone or delete-pending itself. It is false where waiting cannot: it holds
// a name that is not delete-pending, alone or beside one that is, or another folder now has its
// name.
//
// What it costs when this fails: a folder whose names another sweep let go between the refusal and
// the look, or that the other sweep removed, fails RemoveAll with "The directory is not empty."
// (go-files PR 75's Windows job, run 46297587606); or a folder that will never empty is waited on
// for the whole window, or one put in another's place is taken for it.
func TestOnWindowsNothingLiveIsWhetherAFolderRefusedAsNotEmptyMayYetEmpty(t *testing.T) {
	t.Parallel()
	file := func(path string) { must(t, os.WriteFile(path, []byte("f"), 0o644)) }
	for _, c := range []struct {
		name          string
		before, after func(d string)
		want          bool
	}{
		{"a live name alone", func(d string) { file(filepath.Join(d, "live.txt")) }, nil, false},
		{"a live name beside a delete-pending one", func(d string) {
			file(filepath.Join(d, "live.txt"))
			file(filepath.Join(d, "c.txt"))
			pending(t, filepath.Join(d, "c.txt"))
		}, nil, false},
		{"delete-pending names only", func(d string) {
			for _, n := range []string{"a.txt", "b.txt"} {
				file(filepath.Join(d, n))
				pending(t, filepath.Join(d, n))
			}
		}, nil, true},
		{"no name", nil, nil, true},
		{"a folder gone since its look", nil, func(d string) { must(t, os.Remove(d)) }, true},
		{"a folder delete-pending since its look", nil, func(d string) { pending(t, d) }, true},
		{"another folder at its name since its look", nil, func(d string) {
			must(t, os.Rename(d, d+"-aside"))
			must(t, os.Mkdir(d, 0o755))
		}, false},
	} {
		dir := t.TempDir()
		d := filepath.Join(dir, "d")
		must(t, os.Mkdir(d, 0o755))
		if c.before != nil {
			c.before(d)
		}
		root := rootAt(t, dir)
		look, err := root.Lstat("d")
		must(t, err)
		if c.after != nil {
			c.after(d)
		}
		if got := nothingLive(root, "d", look, "d"); got != c.want {
			t.Errorf("nothingLive of a folder holding %s: %v, and want %v", c.name, got, c.want)
		}
	}
}

// lastWaitWithATry is the count of refusals in the wait's window that a try follows: winapi.RetriedOn
// asks again after each try, and waits 5 ms and twice as long up to waitLast (5, 10 ...
// 5120 ms, eleven waits), so its 11th ask is the last before a try, and its 12th, past the window,
// has none.
func lastWaitWithATry() int {
	n := 0
	for wait := 5 * time.Millisecond; wait <= waitLast; wait *= 2 {
		n++
	}
	return n
}

// A folder whose one name left is delete-pending, as the other sweep's removal leaves a child it
// still holds open, is not empty to Windows until that handle closes. Inside the walk its removal
// is tried again in the wait's window, and once the handle is let go, at the wait's last refusal
// with a try after it, the folder is removed and RemoveAll and RemoveAllOwned answer nil. So the
// row holds the whole window, every try of it, and not one try more. The handle is let go from the
// wait itself, counted in refusals, never by a timer of its own, which under load can fire past the
// window's last try. A red says how many times the wait was reached, how long the removal took,
// when the handle was let go, and what the folder still holds, each name delete-pending or live,
// so a name some other handle keeps delete-pending past the window is told from a wait cut short.
//
// What it costs when this fails: two sweeps of one tree at once on Windows fail at random with
// "The directory is not empty." where os.RemoveAll answers nil (go-files PR 74's Windows job, run
// 46291655987).
func TestOnWindowsRemoveAllWaitsOnAFolderWhoseNamesAreDeletePending(t *testing.T) {
	t.Parallel()
	for what, owner := range map[string]int{"RemoveAll": noOwner, "RemoveAllOwned": os.Geteuid()} {
		dir := t.TempDir()
		must(t, os.Mkdir(filepath.Join(dir, "d"), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, "d", "c.txt"), []byte("c"), 0o644))
		let := pending(t, filepath.Join(dir, "d", "c.txt"))
		reached, last := 0, lastWaitWithATry()
		var letAt atomic.Int64 // when let ran, in Unix nanoseconds; 0 until it has
		start := time.Now()
		err := removeAll(rootAt(t, dir), "d", func(step string) {
			if step != stepWaiting {
				return
			}
			reached++
			if reached == last {
				let()
				letAt.Store(time.Now().UnixNano())
			}
		}, owner)
		took := time.Since(start)
		if reached < last || err != nil {
			letGo := "not yet"
			if at := letAt.Load(); at != 0 {
				letGo = fmt.Sprintf("%v after the removal began", time.Duration(at-start.UnixNano()))
			}
			t.Errorf("%s of a folder whose one name is delete-pending until its wait's refusal %d, the last with a try after it (reached %d times): %v, and want nil; the removal took %v, its handle was let go %s, and %s",
				what, last, reached, err, took, letGo, leftIn(filepath.Join(dir, "d")))
		}
		gone(t, dir, "d")
	}
}

// leftIn says what the folder d holds, each name as a look at it finds it: delete-pending, as a
// look refused with ERROR_ACCESS_DENIED is, gone since the listing, or live; or that d holds no
// name, or cannot be listed.
func leftIn(d string) string {
	entries, err := os.ReadDir(d)
	if err != nil {
		return fmt.Sprintf("d cannot be listed (%v)", err)
	}
	if len(entries) == 0 {
		return "d holds no name"
	}
	var said []string
	for _, e := range entries {
		_, err := os.Lstat(filepath.Join(d, e.Name()))
		switch {
		case errors.Is(err, windows.ERROR_ACCESS_DENIED):
			said = append(said, e.Name()+", delete-pending")
		case errors.Is(err, fs.ErrNotExist):
			said = append(said, e.Name()+", gone since the listing")
		case err != nil:
			said = append(said, fmt.Sprintf("%s, looked at: %v", e.Name(), err))
		default:
			said = append(said, e.Name()+", live")
		}
	}
	return "d holds " + strings.Join(said, "; ")
}

// A folder whose delete-pending name is held past the wait's window is refused, once the window is
// spent, with the system's own error, and stays, the wait counted in tries: every try of the
// window (waitLast) and the refusal past it, no more; so is one put in the folder's place
// after the walk emptied it, holding a delete-pending name, which is refused at once and not taken
// for the folder the walk looked at.
//
// What it costs when this fails: a sweep that meets a name another process never lets go answers
// nil with the folder still there, waits on it without end or shorter than the docs say, or waits
// on, or removes, a folder that is not the one it
// emptied.
func TestOnWindowsRemoveAllRefusesAFolderStillNotEmptyPastTheWindow(t *testing.T) {
	t.Parallel()
	for _, swapped := range []bool{false, true} {
		dir := t.TempDir()
		d := filepath.Join(dir, "d")
		must(t, os.Mkdir(d, 0o755))
		hold := func() {
			must(t, os.WriteFile(filepath.Join(d, "c.txt"), []byte("c"), 0o644))
			pending(t, filepath.Join(d, "c.txt"))
		}
		if !swapped {
			hold()
		}
		reached, waits := false, 0
		err := removeAll(rootAt(t, dir), "d", func(step string) {
			if step == stepWaiting {
				waits++
			}
			if step == stepRemoving && !reached {
				reached = true
				if swapped {
					must(t, os.Rename(d, d+"-aside"))
					must(t, os.Mkdir(d, 0o755))
					hold()
				}
			}
		}, noOwner)
		if !reached || !errors.Is(err, windows.ERROR_DIR_NOT_EMPTY) && !errors.Is(err, windows.STATUS_DIRECTORY_NOT_EMPTY) {
			t.Errorf("RemoveAll of a folder whose name is delete-pending past the window (another folder in its place: %v, reached %v): %v, and want ERROR_DIR_NOT_EMPTY", swapped, reached, err)
		}
		if want := map[bool]int{false: lastWaitWithATry() + 1, true: 0}[swapped]; waits != want {
			t.Errorf("RemoveAll of a folder whose name is delete-pending past the window (another folder in its place: %v): waited %d times, and want %d, the window's every try and the refusal past it", swapped, waits, want)
		}
		if _, err := os.Lstat(d); err != nil {
			t.Errorf("the folder refused (another folder in its place: %v): %v, and want it still there", swapped, err)
		}
	}
}

// A folder that holds a name that is not delete-pending, put there after the walk emptied it, is
// refused with the system's own error, beside a delete-pending one or alone, and the name stays.
// That it is not tried again is nothingLive's row: here only the answer is checked, with no clock.
//
// What it costs when this fails: a folder another process fills while it is swept is taken for
// removed, and the caller goes on with the name still there.
func TestOnWindowsRemoveAllRefusesAFolderStillHoldingALiveName(t *testing.T) {
	t.Parallel()
	for _, beside := range []bool{false, true} {
		dir := t.TempDir()
		must(t, os.Mkdir(filepath.Join(dir, "d"), 0o755))
		if beside {
			must(t, os.WriteFile(filepath.Join(dir, "d", "c.txt"), []byte("c"), 0o644))
			pending(t, filepath.Join(dir, "d", "c.txt"))
		}
		live := filepath.Join(dir, "d", "live.txt")
		put := false
		err := removeAll(rootAt(t, dir), "d", func(step string) {
			if step == stepRemoving && !put {
				put = true
				must(t, os.WriteFile(live, []byte("l"), 0o644))
			}
		}, noOwner)
		if !put || !errors.Is(err, windows.ERROR_DIR_NOT_EMPTY) && !errors.Is(err, windows.STATUS_DIRECTORY_NOT_EMPTY) {
			t.Errorf("RemoveAll of a folder holding a live name (beside a delete-pending one: %v, put %v): %v, and want ERROR_DIR_NOT_EMPTY", beside, put, err)
		}
		holds(t, dir, filepath.Join("d", "live.txt"), "l")
	}
}

// dacl sets the list of path to the one sddl says, protected from the folder above's.
func dacl(t *testing.T, path, sddl string) {
	t.Helper()
	sd, err := securityFromString(sddl)
	must(t, err)
	list, _, err := sd.DACL()
	must(t, err)
	must(t, windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, list, nil))
}
