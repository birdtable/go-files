package winapi

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// A rename refused as held is tried eight times, and any other refusal once. An access list that
// denies the rename gives ERROR_ACCESS_DENIED, as a reader's hold of the old file does, and nothing
// in the error tells the two apart, so that denial is tried the eight times too, and is returned as
// it is after them: it costs about 635 ms, and widens nothing.
//
// What it costs when this fails: a rename refused for another reason waits before it is said, or
// the tries grow past their bound and a refused write hangs its caller.
func TestARenameRefusedAsHeldIsTriedEightTimesAndAnyOtherOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		err   windows.Errno
		tries int
	}{
		{windows.ERROR_ACCESS_DENIED, 8},
		{windows.ERROR_SHARING_VIOLATION, 8},
		{windows.ERROR_FILE_NOT_FOUND, 1},
	} {
		n := 0
		err := Retried(func() error {
			n++
			return &os.LinkError{Op: "rename", Old: "a", New: "b", Err: c.err}
		})
		if n != c.tries || !errors.Is(err, c.err) {
			t.Errorf("a rename refused with %v: %d tries and %v, and want %d tries and the refusal as it is", c.err, n, err, c.tries)
		}
	}
}

// Dos answers an NTSTATUS as its Win32 error, which errors.Is matches to fs's errors, and passes
// any other error through as it is.
//
// What it costs when this fails: a name made at confine's no-replace target since the look is not
// fs.ErrExist, and write's retry no longer sees a held file as held.
func TestAnNTStatusIsAnsweredAsItsWin32Error(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   error
		want error
	}{
		{windows.STATUS_OBJECT_NAME_COLLISION, fs.ErrExist},
		{windows.STATUS_OBJECT_NAME_NOT_FOUND, fs.ErrNotExist},
		{windows.STATUS_SHARING_VIOLATION, windows.ERROR_SHARING_VIOLATION},
		{fs.ErrClosed, fs.ErrClosed},
	} {
		if got := Dos(c.in); !errors.Is(got, c.want) {
			t.Errorf("Dos(%v) = %v, and want it to match %v", c.in, got, c.want)
		}
	}
	if Dos(nil) != nil {
		t.Error("Dos(nil) is not nil")
	}
}

// RenamePOSIX replaces a file another handle holds open as long as that handle shares delete, as
// IfHolds' held look does, and the file's content is the new one's after; a holder that shares no
// delete refuses it, and that refusal is Win32's, never ErrNoPOSIXRename, so it is tried again and
// not taken for a volume with no POSIX rename. The test's volume is NTFS, which has POSIX rename.
//
// What it costs when this fails: a write under IfHolds is refused on every try by its own held look,
// or a holder's denial is taken for FAT and the held look is let go before the rename.
func TestRenamePOSIXGoesOverAFileHeldWithDeleteSharedAndNotOverOneHeldWithout(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		what  string
		share uint32
		ok    bool
	}{
		{"held sharing read and delete", windows.FILE_SHARE_READ | windows.FILE_SHARE_DELETE, true},
		{"held sharing read and write, not delete", windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE, false},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			mustWrite(t, dir+`\old`, "old")
			mustWrite(t, dir+`\new`, "new")
			d, err := os.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			held, err := OpenAt(windows.Handle(d.Fd()), "old", How{Access: windows.FILE_READ_DATA, Share: c.share, Disposition: windows.FILE_OPEN, Options: windows.FILE_NON_DIRECTORY_FILE})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { closeOnce(&held) }()
			src, err := OpenAt(windows.Handle(d.Fd()), "new", How{Access: windows.DELETE | windows.FILE_READ_ATTRIBUTES, Share: windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE, Disposition: windows.FILE_OPEN, Options: windows.FILE_NON_DIRECTORY_FILE})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { closeOnce(&src) }()
			err = RenamePOSIX(src, windows.Handle(d.Fd()), "old")
			t.Logf("RenamePOSIX: %v", err)
			if errors.Is(err, ErrNoPOSIXRename) {
				t.Fatalf("NTFS answered as a volume with no POSIX rename: %v", err)
			}
			if c.ok {
				if err != nil {
					t.Fatalf("the rename over a file held with delete shared: %v", err)
				}
				// The test's own handles let go first: src was opened with DELETE access, which an open
				// that shares no delete, as os.ReadFile's, is refused beside.
				closeOnce(&src)
				closeOnce(&held)
				if b, err := os.ReadFile(dir + `\old`); err != nil || string(b) != "new" {
					t.Errorf("old holds %q (%v), and want new", b, err)
				}
				return
			}
			if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				t.Errorf("the rename over a file held without delete shared: %v, and want a sharing violation or an access denial", err)
			}
		})
	}
}

// ProgramFolders answers each known folder in its own place: the account's, the native, the
// build's own and the 32-bit Program Files, each named here by its FOLDERID and asked on its own.
//
// What it costs when this fails: appdirs.HereApplications, whose own test reads its folders from
// ProgramFolders, gives a folder in another's place, or the wrong folder, and no test of appdirs
// can see it, so a program installed in Program Files is looked for where it is not.
func TestProgramFoldersAnswersEachKnownFolderInItsPlace(t *testing.T) {
	t.Parallel()
	user, x64, files, x86 := ProgramFolders()
	for _, c := range []struct {
		name string
		got  string
		id   *windows.KNOWNFOLDERID
	}{
		{"UserProgramFiles", user, windows.FOLDERID_UserProgramFiles},
		{"ProgramFilesX64", x64, windows.FOLDERID_ProgramFilesX64},
		{"ProgramFiles", files, windows.FOLDERID_ProgramFiles},
		{"ProgramFilesX86", x86, windows.FOLDERID_ProgramFilesX86},
	} {
		want, err := windows.KnownFolderPath(c.id, windows.KF_FLAG_DONT_VERIFY)
		if err != nil || want == "" || c.got != want {
			t.Errorf("ProgramFolders' %s: %q, and the system answers %q, %v", c.name, c.got, want, err)
		}
	}
}

// closeOnce closes *h once, and makes it 0 so a second call does nothing.
func closeOnce(h *windows.Handle) {
	if *h != 0 {
		_ = windows.CloseHandle(*h)
		*h = 0
	}
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A file renamed over a path with POSIX semantics goes over it while OpenPathShared holds its
// handle there, as fileprint's look holds it by StatShared: the handle shares read, write and
// delete. OpenPath's handle, which shares nothing, refuses the same rename, so the row sees a
// refusal where there is one. os.Rename, MoveFileEx's legacy rename, is refused over both, as NTFS
// refuses it over any open file whatever it shares, and the godoc of OpenPathShared says so.
//
// What it costs when this fails: a program that asks fileprint often makes another program's save
// by a POSIX rename over the file meet "Access is denied" now and then, or the godoc promises more
// than a share mode holds.
func TestAPOSIXRenameGoesOverOpenPathSharedsHandleAndOpenPathsRefusesIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		what string
		hold func(path string, follow bool) (*os.File, error)
		ok   bool
	}{
		{"OpenPathShared's handle", OpenPathShared, true},
		{"OpenPath's handle, sharing nothing", OpenPath, false},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			mustWrite(t, dir+`\conf`, "old")
			mustWrite(t, dir+`\next`, "new")
			held, err := c.hold(dir+`\conf`, true)
			if err != nil {
				t.Fatal(err)
			}
			defer held.Close()
			if err := os.Rename(dir+`\next`, dir+`\conf`); err == nil {
				t.Fatalf("os.Rename went over a file %s holds, and want it refused", c.what)
			} else {
				t.Logf("os.Rename: %v", err)
			}
			d, err := os.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			src, err := OpenAt(windows.Handle(d.Fd()), "next", How{Access: windows.DELETE | windows.FILE_READ_ATTRIBUTES, Share: windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE, Disposition: windows.FILE_OPEN, Options: windows.FILE_NON_DIRECTORY_FILE})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { closeOnce(&src) }()
			err = RenamePOSIX(src, windows.Handle(d.Fd()), "conf")
			t.Logf("RenamePOSIX: %v", err)
			if !c.ok {
				if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
					t.Errorf("the POSIX rename over a file OpenPath holds: %v, and want a sharing violation or an access denial", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("the POSIX rename over a file OpenPathShared holds: %v", err)
			}
			closeOnce(&src)
			if err := held.Close(); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(dir + `\conf`); err != nil || string(b) != "new" {
				t.Errorf("conf holds %q (%v), and want new", b, err)
			}
		})
	}
}
