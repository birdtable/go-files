package confine

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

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
	}{
		{"a file delete-pending at its remove", stepRemoving, func(p string) error { return os.WriteFile(p, []byte("i"), 0o644) }},
		{"a folder delete-pending at its open, to empty it", stepLooked, func(p string) error { return os.Mkdir(p, 0o755) }},
	} {
		dir := t.TempDir()
		must(t, os.Mkdir(filepath.Join(dir, "tree"), 0o755))
		inner := filepath.Join(dir, "tree", "inner")
		must(t, c.makeIt(inner))
		var let func()
		err := removeAll(rootAt(t, dir), filepath.Join("tree", "inner"), func(step string) {
			if step == c.step && let == nil {
				let = pending(t, inner)
			}
		}, noOwner)
		if let == nil || err != nil {
			t.Errorf("RemoveAll of %s (reached %v): %v, and want nil", c.name, let != nil, err)
			continue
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
	for what, remove := range map[string]func(*os.Root, string) error{"RemoveAll": RemoveAll, "RemoveAllOwned": RemoveAllOwned} {
		for _, name := range []string{filepath.Join("held", "denied.txt"), "held"} {
			err := remove(rootAt(t, dir), name)
			if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != "held/denied.txt" || !errors.Is(err, fs.ErrPermission) {
				t.Errorf("%s of %s, whose file is denied its removal: %v, and want an *fs.PathError naming held/denied.txt and matching fs.ErrPermission", what, name, err)
			}
		}
	}
	holds(t, dir, filepath.Join("held", "denied.txt"), "d")
}

// dacl sets the list of path to the one sddl says, protected from the folder above's.
func dacl(t *testing.T, path, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	must(t, err)
	list, _, err := sd.DACL()
	must(t, err)
	must(t, windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, list, nil))
}
