package winapi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows" //nolint:depguard // arch.ports.24: go-files is a platform library and internal/winapi its folder for x/sys (layer-winapi); the preset has no place for a platform library yet
)

// Restart Manager, the system's own answer to which programs use a file, which golang.org/x/sys
// v0.50.0 wraps no call of. rstrtmgr.dll is loaded from the system's folder alone, at the first
// ask. Of its calls these four are here, which start a session, name a file to it, read who uses
// that file, and end the session: none of them ends, starts or changes a program. The lines that
// load the DLL and acquire the four are excepted from the lint register by their source, in this
// file alone, in .golangci.yml, so RmShutdown and RmRestart, which stop programs and start them
// again, are refused here too. Once go.mod pins an x/sys that has the four calls, these lines and
// their exclusion go.
//
//nolint:gochecknoglobals // the DLL and its procs load once, for every ask, as x/sys' own do
var (
	rstrtmgr                = windows.NewLazySystemDLL("rstrtmgr.dll")
	procRmStartSession      = rstrtmgr.NewProc("RmStartSession")
	procRmRegisterResources = rstrtmgr.NewProc("RmRegisterResources")
	procRmGetList           = rstrtmgr.NewProc("RmGetList")
	procRmEndSession        = rstrtmgr.NewProc("RmEndSession")
)

// sessionKey is the length of RmStartSession's key with its end, CCH_RM_SESSION_KEY + 1, from
// RestartManager.h.
const sessionKey = 33

// listTries is how many times the list is asked for in one session. A program that opens the file
// between two asks makes the list longer than the room the ask before said it needs.
const listTries = 8

// listRoom is the room for programs beyond what the system said it needs, and listMost the most it
// is believed to need.
const listRoom, listMost = 16, 1 << 16

// processInfo is RM_PROCESS_INFO, from RestartManager.h, which x/sys does not name.
type processInfo struct {
	pid     uint32
	_       windows.Filetime // when the process began
	appName [256]uint16      // CCH_RM_MAX_APP_NAME + 1
	_       [64]uint16       // the service's short name, CCH_RM_MAX_SVC_NAME + 1
	_       [4]uint32        // its type, its status, its session, and whether it can be started again
}

// Program is one program ProgramsUsing answers: its process ID, and the name Restart Manager gives
// it, which is the program's own text.
type Program struct {
	PID  uint32
	Name string
}

// ProgramsUsing is the programs Restart Manager lists as using the file at path, a full path that
// is neither a device's nor on a pipes share (fileid.DevicePath, PipesShare), which its caller
// refuses first. None and no error is a list the system gave with nobody on it, for a file where
// Restart Manager was seen to name who holds one (volume.answer): nobody listed anywhere else, as on
// a share, is an error. Any question it could not put, or that the system did not answer whole, is
// an error, and one matches fs.ErrNotExist only where the look at path found no file there, and not
// where its host was not reached. It opens the file's folder, to refuse one that is a host's pipes
// and to read what it is on, and not the file. Restart Manager reads the file by its name, after that
// look, and may read the program file of each program it lists, for its name; an open of its own
// lets a server it reaches act as the caller. A path changed between the two is not seen here, so an
// account with more rights does not ask about a path another account may change, nor about a file
// another account may hold.
func ProgramsUsing(path string) ([]Program, error) {
	on, err := askable(path)
	if err != nil {
		return nil, unreached(err)
	}
	programs, err := askRestartManager(path, restartManager)
	if err != nil {
		return nil, err
	}
	return on.answer(programs)
}

// volume is what a folder is on: share, whether that is a share, and fsys, the name its file system
// gives itself, or "" on a share and where the name cannot be read.
type volume struct {
	share bool
	fsys  string
}

// volumeOf is the volume the folder d is on. It is on a share by its own final path, so a drive
// letter that stands for a share is one too. A folder whose final path cannot be read may be, and is
// told as one.
func volumeOf(d *os.File) volume {
	h := windows.Handle(d.Fd())
	var buf [windows.MAX_LONG_PATH]uint16
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameNT)
	if err != nil || strings.HasPrefix(strings.ToLower(windows.UTF16ToString(buf[:min(int(n), len(buf))])), `\device\mup\`) {
		return volume{share: true}
	}
	var name [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, nil, &name[0], uint32(len(name))); err != nil {
		return volume{}
	}
	return volume{fsys: windows.UTF16ToString(name[:])}
}

// answer is programs, the list Restart Manager gave whole for a file on v, or an error where nobody
// is on it and that says nothing: on a share, and on a file system where Restart Manager was not seen
// to name a program that holds a file. On the five named here it was. The name is the file system's
// own word, so one that calls itself by another's is taken for that one.
func (v volume) answer(programs []Program) ([]Program, error) {
	if len(programs) != 0 {
		return programs, nil
	}
	if v.share {
		return nil, errors.New("the file is on a share, or its folder's own path cannot be read, and Restart Manager names no program: on a share it lists only those that reached the file by it")
	}
	switch v.fsys {
	case "NTFS", "ReFS", "FAT", "FAT32", "exFAT":
		return programs, nil
	case "":
		return nil, errors.New("nobody is listed, and the name of the file's file system cannot be read, so it may be one on which Restart Manager names no program that holds a file")
	}
	return nil, fmt.Errorf("nobody is listed, and on the file system %q Restart Manager was not seen to name a program that holds a file", v.fsys)
}

// unreached is err, by its text alone where it says the path's host was not found, which Go's Errno
// matches to fs.ErrNotExist: a file on a host that cannot be reached is not one that is gone.
func unreached(err error) error {
	if errors.Is(err, windows.ERROR_BAD_NETPATH) {
		return fmt.Errorf("the path's host was not reached: %s", err.Error())
	}
	return err
}

// askable refuses a path Restart Manager would answer about something else, or not at all: a name
// that is no file's own (a wildcard, which the look would match to another file, a device's name,
// a stream's), a folder, a link or a junction, whose answer would be about the file it leads to,
// and a file in a folder that is a host's pipes. A reparse point that is the file itself, as one a
// cloud drive keeps or the system compressed, passes. The look reads the folder's entry, by
// FindFirstFile, and opens no file. on is volumeOf the file's folder.
func askable(path string) (on volume, err error) {
	dir, name := filepath.Split(path)
	if !filepath.IsLocal(name) || name == "." || strings.ContainsAny(name, `*?<>"`) {
		return volume{}, fmt.Errorf("the path's last name, %q, is no file's: %w", name, fs.ErrInvalid)
	}
	d, err := OpenFolder(dir)
	if err != nil {
		return volume{}, err
	}
	defer func() { err = errors.Join(err, d.Close()) }()
	if err := OnPipes(d, path); err != nil {
		return volume{}, err
	}
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return volume{}, &fs.PathError{Op: "FindFirstFile", Path: path, Err: err}
	}
	var found windows.Win32finddata
	h, err := windows.FindFirstFile(p, &found)
	if err != nil {
		return volume{}, &fs.PathError{Op: "FindFirstFile", Path: path, Err: err}
	}
	if err := windows.FindClose(h); err != nil {
		return volume{}, &fs.PathError{Op: "FindClose", Path: path, Err: err}
	}
	switch {
	case found.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && found.Reserved0&nameSurrogate != 0: // Reserved0 is a reparse point's tag
		return volume{}, fmt.Errorf("the path is a link or a junction, and the answer would be about what it leads to: %w", fs.ErrInvalid)
	case found.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0:
		return volume{}, fmt.Errorf("the path is a folder, and only a file is asked about: %w", fs.ErrInvalid)
	}
	return volumeOf(d), nil
}

// restartManager is the error of finding rstrtmgr.dll and its four procs, as on a Windows that
// ships without it: a Call of a proc not found would panic.
func restartManager() error {
	return errors.Join(procRmStartSession.Find(), procRmRegisterResources.Find(), procRmGetList.Find(), procRmEndSession.Find())
}

// askRestartManager is ProgramsUsing past its look at path, by a session of its own, which it ends
// on every way out. found is restartManager, and a test's own error for a system without it.
//
//nolint:gosec // G103: the system fills the session, its key and the list by address, each for the one call
func askRestartManager(path string, found func() error) (programs []Program, err error) {
	if err := found(); err != nil {
		return nil, fmt.Errorf("this Windows has no Restart Manager: %w", err)
	}
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return nil, &fs.PathError{Op: "RmRegisterResources", Path: path, Err: err}
	}
	var session uint32
	var key [sessionKey]uint16
	r, _, _ := procRmStartSession.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0]))) //nolint:errcheck // each of these four answers its error as r, a DWORD in its low 32 bits alone, and sets no last error
	if uint32(r) != 0 {
		return nil, restartManagerError("RmStartSession", uint32(r))
	}
	defer func() {
		if r, _, _ := procRmEndSession.Call(uintptr(session)); uint32(r) != 0 { //nolint:errcheck // as above
			programs, err = nil, errors.Join(err, restartManagerError("RmEndSession", uint32(r)))
		}
	}()
	// One file, and no process and no service.
	files := [1]*uint16{p}
	r, _, _ = procRmRegisterResources.Call(uintptr(session), uintptr(len(files)), uintptr(unsafe.Pointer(&files[0])), 0, 0, 0, 0) //nolint:errcheck // as above
	if uint32(r) != 0 {
		return nil, restartManagerError("RmRegisterResources", uint32(r))
	}
	return listed(func(list []processInfo) (n, needed, reasons, code uint32) {
		n = uint32(len(list))                                                                                                                                                                //nolint:gosec // G115: listed makes no list longer than listMost and listRoom
		r, _, _ := procRmGetList.Call(uintptr(session), uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&list[0])), uintptr(unsafe.Pointer(&reasons))) //nolint:errcheck // as above
		return n, needed, reasons, uint32(r)
	})
}

// listed is the programs get lists, asked again with the room the system said it needs, and
// listRoom more, while the list outgrows it, listTries times at most. get is one RmGetList: it
// fills list and answers how many it filled, how many there are, why a restart of the system would
// be needed, and its error code. A list with nobody on it and a reason all the same is no answer
// of "nobody": the system knows of a use that it does not name.
func listed(get func(list []processInfo) (n, needed, reasons, code uint32)) ([]Program, error) {
	room := listRoom
	for range listTries {
		list := make([]processInfo, room)
		n, needed, reasons, code := get(list)
		switch {
		case code == uint32(windows.ERROR_MORE_DATA):
			room = int(min(needed, listMost)) + listRoom
			continue
		case code != 0:
			return nil, restartManagerError("RmGetList", code)
		case n == 0 && reasons != 0:
			return nil, fmt.Errorf("RmGetList names no program, and says that one it does not name uses the file (RM_REBOOT_REASON %#x)", reasons)
		}
		programs := make([]Program, 0, n)
		for _, info := range list[:min(int(n), len(list))] {
			programs = append(programs, Program{PID: info.pid, Name: windows.UTF16ToString(info.appName[:])})
		}
		return programs, nil
	}
	return nil, fmt.Errorf("RmGetList: the list outgrew its room at each of %d asks", listTries)
}

// restartManagerError is the error of the call that answered code, the code's text and not its
// value: Restart Manager keeps its sessions in the registry, and a "not found" of its own must not
// match fs.ErrNotExist, which says the file asked about is gone.
func restartManagerError(call string, code uint32) error {
	return fmt.Errorf("%s: error %d: %s", call, code, windows.Errno(code).Error())
}
