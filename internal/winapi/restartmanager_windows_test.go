package winapi

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: go-files is a platform library and internal/winapi its folder for x/sys (layer-winapi); the preset has no place for a platform library yet
)

// sessionsOpen is how many Restart Manager sessions Windows lets one user session have open.
const sessionsOpen = 64

// plainFile is a new file of the test's, that nobody holds.
func plainFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kiln.txt")
	if err := os.WriteFile(path, []byte("kiln"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// setTag sets a reparse point of tag, holding data, on the file or empty folder at path. guid, which
// data's length does not count, is the owner's of a tag that is not Microsoft's, and nil for one that is.
func setTag(t *testing.T, path string, tag uint32, guid, data []byte) {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	b := binary.LittleEndian.AppendUint32(nil, tag)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(data)))
	b = binary.LittleEndian.AppendUint16(b, 0) // reserved
	b = append(append(b, guid...), data...)
	var n uint32
	err = windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &b[0], uint32(len(b)), nil, 0, &n, nil)
	if err := errors.Join(err, windows.CloseHandle(h)); err != nil {
		t.Fatalf("set the reparse tag %#x on %s: %v", tag, path, err)
	}
}

// RM_PROCESS_INFO is 668 bytes on every Windows: three uint32s, 256 and 64 UTF-16 units, and four
// uint32s, each on a 4-byte boundary, so none is padded.
//
// What it costs when this fails: the system writes past the list Go gave it, or every program after
// the first is read from the middle of another's entry.
func TestRestartManagersEntryIsLaidOutAsTheSystemWritesIt(t *testing.T) {
	t.Parallel()
	if size := unsafe.Sizeof(processInfo{}); size != 668 {
		t.Errorf("processInfo is %d bytes, want RM_PROCESS_INFO's 668", size)
	}
	if at := unsafe.Offsetof(processInfo{}.appName); at != 12 {
		t.Errorf("appName is at %d, want strAppName's 12", at)
	}
}

// A Windows without rstrtmgr.dll is an error, with its cause, before any of the four calls, each of
// which would panic.
//
// What it costs when this fails: a program on a Windows that ships without Restart Manager ends in a
// panic when it only wanted to say who holds a file.
func TestAWindowsWithoutRestartManagerIsAnError(t *testing.T) {
	t.Parallel()
	missing := errors.New("the module could not be found")
	programs, err := askRestartManager(plainFile(t), func() error { return missing })
	if programs != nil || !errors.Is(err, missing) {
		t.Errorf("with no DLL: %v, %v, want none and the error of finding it", programs, err)
	}
	if err := restartManager(); err != nil {
		t.Errorf("this Windows has no Restart Manager: %v", err)
	}
}

// The list is asked for again with the room the system says it needs, and no more than listTries
// times, and only a list the system gave whole is an answer: an error of its own, a list that
// outgrows every ask, and a list of nobody beside a reason to restart are each an error.
//
// What it costs when this fails: a program is told that nobody uses a file when the system did not
// say so, or waits for ever on a list that grows.
func TestOnlyAListTheSystemGaveWholeIsAnAnswer(t *testing.T) {
	t.Parallel()
	const more = uint32(windows.ERROR_MORE_DATA)
	asks, rooms := 0, []int{}
	programs, err := listed(func(list []processInfo) (n, needed, reasons, code uint32) {
		asks++
		rooms = append(rooms, len(list))
		if asks < 3 {
			return 0, uint32(20 * asks), 0, more
		}
		list[0].pid, list[1].pid = 11, 12
		copy(list[1].appName[:], utf16.Encode([]rune("kiln")))
		return 2, 2, 1, 0
	})
	if err != nil || len(programs) != 2 || programs[0] != (Program{PID: 11}) || programs[1] != (Program{PID: 12, Name: "kiln"}) {
		t.Errorf("a list that grew twice: %+v, %v, want 11 and 12, kiln", programs, err)
	}
	if len(rooms) != 3 || rooms[1] < 20 || rooms[2] < 40 {
		t.Errorf("the list was asked for with room for %v, want room for at least 20 and then 40", rooms)
	}

	asks = 0
	programs, err = listed(func([]processInfo) (n, needed, reasons, code uint32) {
		asks++
		return 0, 1 << 31, 0, more
	})
	if programs != nil || err == nil || asks != listTries {
		t.Errorf("a list that always grows: %v, %v after %d asks, want an error after %d", programs, err, asks, listTries)
	}

	programs, err = listed(func([]processInfo) (n, needed, reasons, code uint32) { return 0, 0, 0x10, 0 })
	if programs != nil || err == nil || !strings.Contains(err.Error(), "0x10") {
		t.Errorf("nobody listed, and a reason: %v, %v, want an error that gives the reason", programs, err)
	}

	programs, err = listed(func([]processInfo) (n, needed, reasons, code uint32) {
		return 0, 0, 0, uint32(windows.ERROR_FILE_NOT_FOUND)
	})
	if programs != nil || err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("an error of the call's own: %v, %v, want an error that does not match fs.ErrNotExist", programs, err)
	}

	programs, err = listed(func([]processInfo) (n, needed, reasons, code uint32) { return 0, 0, 0, 0 })
	if programs == nil || len(programs) != 0 || err != nil {
		t.Errorf("nobody listed: %v, %v, want an empty list and no error", programs, err)
	}
}

// A path whose host was not reached does not match fs.ErrNotExist, which Go's Errno makes of the
// system's error, and a file that is not there still does.
//
// What it costs when this fails: a program is told that the file it could not remove is gone, when
// only the network is.
func TestAHostThatIsNotReachedIsNoMissingFile(t *testing.T) {
	t.Parallel()
	at := func(err error) error { return &fs.PathError{Op: "open", Path: `\\kiln\share`, Err: err} }
	if err := at(windows.ERROR_BAD_NETPATH); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Go no longer matches %v to fs.ErrNotExist, and unreached can go", err)
	}
	if err := unreached(at(windows.ERROR_BAD_NETPATH)); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a host not reached: %v, want an error that does not match fs.ErrNotExist", err)
	}
	for _, code := range []error{windows.ERROR_FILE_NOT_FOUND, windows.ERROR_PATH_NOT_FOUND} {
		if err := unreached(at(code)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("no file there: %v, want fs.ErrNotExist", err)
		}
	}
}

// Each ask ends its session, answered or refused: Windows lets a user session have 64 open, and more
// asks than that in a row, of a file and then of a folder, which Restart Manager refuses, leave the
// next one answered.
//
// What it costs when this fails: a program that asks now and then can no longer ask, nor can any
// installer this account runs, until it logs out.
func TestEveryAskEndsItsSession(t *testing.T) { //nolint:paralleltest // serial: the sessions another test's asks have open would count among the 64
	path := plainFile(t)
	for i := range sessionsOpen + 6 {
		if _, err := askRestartManager(path, restartManager); err != nil {
			t.Fatalf("ask %d of a file: %v", i+1, err)
		}
	}
	for i := range sessionsOpen + 6 {
		_, err := askRestartManager(filepath.Dir(path), restartManager)
		if err == nil {
			t.Fatalf("ask %d of a folder was answered, and this test wants one the system refuses", i+1)
		}
		if i == 0 {
			t.Logf("native: Restart Manager asked about a folder: %v", err)
		}
	}
	if programs, err := askRestartManager(path, restartManager); err != nil {
		t.Errorf("the ask after them: %v, %v, want an answer", programs, err)
	}
}

// Only a reparse point that stands for another name is refused, by its tag's name-surrogate bit: a
// file with any other tag, as a cloud drive or the system's own compression leaves on a file, is
// the file itself.
//
// What it costs when this fails: a file kept in a cloud drive's folder is refused as a link, or the
// programs named are those of the file a link leads to.
func TestOnlyAReparsePointThatStandsForAnotherNameIsRefused(t *testing.T) {
	t.Parallel()
	guid := []byte{0x6f, 0x1b, 0x2c, 0x3d, 0x4e, 0x5f, 0x60, 0x71, 0x82, 0x93, 0xa4, 0xb5, 0xc6, 0xd7, 0xe8, 0xf9}
	itself, another := plainFile(t), plainFile(t)
	setTag(t, itself, 0x00000BAD, guid, []byte("kiln"))
	setTag(t, another, 0x00000BAD|nameSurrogate, guid, []byte("kiln"))
	if _, err := askable(itself); err != nil {
		t.Errorf("a file with a tag that stands for no other name: %v, want it asked about", err)
	}
	if _, err := askable(another); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("a file with a tag that stands for another name: %v, want fs.ErrInvalid", err)
	}
}

// shareDrive is a drive letter nobody uses, made to stand for the share \\localhost\<drive>$ until
// the test ends, as a mapped drive does.
func shareDrive(t *testing.T, drive string) string {
	t.Helper()
	used, err := windows.GetLogicalDrives()
	if err != nil {
		t.Fatal(err)
	}
	letter := 'Z'
	for used&(1<<(letter-'A')) != 0 {
		letter--
	}
	name, err := windows.UTF16PtrFromString(string(letter) + ":")
	if err != nil {
		t.Fatal(err)
	}
	target, err := windows.UTF16PtrFromString(`\??\UNC\localhost\` + drive + `$`)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.DefineDosDevice(windows.DDD_RAW_TARGET_PATH, name, target); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := windows.DefineDosDevice(windows.DDD_RAW_TARGET_PATH|windows.DDD_REMOVE_DEFINITION|windows.DDD_EXACT_MATCH_ON_REMOVE, name, target); err != nil {
			t.Error(err)
		}
	})
	return string(letter) + ":"
}

// Nobody listed for a file on a share is an error, whether the share is in the path or behind a
// drive letter: this process holds the file by its local name, and Restart Manager, asked by the
// share, does not list it.
//
// What it costs when this fails: a file on a mapped drive is said to be used by nobody while a
// program holds it.
func TestNobodyListedOnAShareIsNoAnswer(t *testing.T) {
	t.Parallel()
	path := plainFile(t)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if programs, err := ProgramsUsing(path); err != nil || len(programs) == 0 {
		t.Fatalf("the control: asked by its local name, %v, %v, want this process", programs, err)
	}
	drive, rest := path[:1], path[2:]
	for _, p := range []string{`\\localhost\` + drive + `$` + rest, shareDrive(t, drive) + rest} {
		programs, err := ProgramsUsing(p)
		t.Logf("native: ProgramsUsing(%s) = %v, %v", p, programs, err)
		if programs != nil || err == nil || !strings.Contains(err.Error(), "on a share") {
			t.Errorf("ProgramsUsing(%s) = %v, %v, want none and the error of a file on a share", p, programs, err)
		}
	}
}

// A file in a folder that a junction leads to the pipes' device from is refused before Restart
// Manager, whose own open of the name would reach a pipe's server as this account: the server of a
// pipe there sees no client.
//
// What it costs when this fails: another account that holds a pipe and can plant a junction is
// handed this one's token by an ask that only wanted a name.
func TestAFileInAFolderThatIsThePipesIsNeverAskedAbout(t *testing.T) {
	t.Parallel()
	name, server := loopbackPipe(t)
	junction := filepath.Join(t.TempDir(), "pipes")
	if err := os.Mkdir(junction, 0o700); err != nil {
		t.Fatal(err)
	}
	target := utf16.Encode([]rune(`\Device\NamedPipe\`))
	size := uint16(2 * len(target))
	var data []byte
	for _, v := range []uint16{0, size, size + 2, size} { // where each name starts, and its length
		data = binary.LittleEndian.AppendUint16(data, v)
	}
	for range 2 {
		for _, c := range append(slices.Clip(target), 0) {
			data = binary.LittleEndian.AppendUint16(data, c)
		}
	}
	setTag(t, junction, windows.IO_REPARSE_TAG_MOUNT_POINT, nil, data)
	if _, err := askable(junction); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("the junction itself: %v, want fs.ErrInvalid", err)
	}
	programs, err := ProgramsUsing(filepath.Join(junction, name))
	if programs != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("a pipe through a junction: %v, %v, want fs.ErrInvalid", programs, err)
	}
	if connected(t, server) {
		t.Error("the pipe's server was given a client")
	}
}

// Nobody listed is an answer only on a file system where Restart Manager was seen to name a program
// that holds a file, by the name the file system gives itself: on any other, on one whose name was
// not read, and on a share it is an error. A list with somebody on it is an answer on each.
//
// What it costs when this fails: a file on a disc, or on a drive another program serves, is said to
// be used by nobody where Windows cannot tell.
func TestNobodyListedIsAnAnswerOnlyWhereAHolderWasSeenNamed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		on      volume
		answers bool
	}{
		{volume{fsys: "NTFS"}, true},
		{volume{fsys: "ReFS"}, true},
		{volume{fsys: "FAT"}, true},
		{volume{fsys: "FAT32"}, true},
		{volume{fsys: "exFAT"}, true},
		{volume{fsys: "UDF"}, false},
		{volume{fsys: "CDFS"}, false},
		{volume{fsys: "ntfs"}, false},
		{volume{}, false},
		{volume{share: true}, false},
		{volume{share: true, fsys: "NTFS"}, false},
	} {
		programs, err := c.on.answer([]Program{})
		if c.answers && (programs == nil || len(programs) != 0 || err != nil) {
			t.Errorf("nobody listed on %+v: %#v, %v, want an empty list and no error", c.on, programs, err)
		}
		if !c.answers && (programs != nil || err == nil) {
			t.Errorf("nobody listed on %+v: %#v, %v, want none and an error", c.on, programs, err)
		}
		if programs, err := c.on.answer([]Program{{PID: 11}}); len(programs) != 1 || err != nil {
			t.Errorf("somebody listed on %+v: %#v, %v, want the list", c.on, programs, err)
		}
	}
}
