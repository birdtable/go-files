// Package winapi holds the Windows calls write, confine, lock and appdirs share, one copy each, and
// the make of a file or folder with the owner-only access list each of them gives what it makes
// private. It imports the standard library and golang.org/x/sys alone.
package winapi

import (
	"errors"
	"fmt"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// How is what OpenAt asks of NtCreateFile; Attributes is OBJECT_ATTRIBUTES', as OBJ_CASE_INSENSITIVE.
// security, MakePrivate's alone, is the descriptor a file made is made with, and extra,
// MakeFolderGrouped's alone, one entry more for it, as SDDL.
type How struct {
	Access, Share, Disposition, Options, Attributes uint32
	security                                        *windows.SECURITY_DESCRIPTOR
	extra                                           string
}

// OpenAt opens name in the folder open at dir as how says, with SYNCHRONIZE, following no reparse
// point, with a quality of service of identification and static tracking, so where it lands on a
// named pipe its server may act as the caller in nothing. The error is NtCreateFile's NTSTATUS.
func OpenAt(dir windows.Handle, name string, how How) (h windows.Handle, err error) {
	u, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	attrs := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: dir, ObjectName: u, Attributes: how.Attributes, SecurityDescriptor: how.security, SecurityQoS: identifyOnly()}
	err = windows.NtCreateFile(&h, how.Access|windows.SYNCHRONIZE, &attrs, &windows.IO_STATUS_BLOCK{}, nil, 0,
		how.Share, how.Disposition, how.Options|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	return h, err
}

// renameInfo is FILE_RENAME_INFORMATION and FILE_RENAME_INFORMATION_EX, which share one layout.
type renameInfo struct {
	flags          uint32
	rootDirectory  windows.Handle
	fileNameLength uint32
	fileName       [windows.MAX_PATH]uint16
}

const fileRenameInformationEx = 65 // a FILE_INFORMATION_CLASS x/sys does not name

// Rename renames the file open at h to name in the folder open at dir. With replace it goes over a
// file there, by FileRenameInformationEx with POSIX semantics or, where a volume refuses that
// (FAT), ReplaceIfExists, as os.Root does. The error is a Win32 one (Dos).
func Rename(h, dir windows.Handle, name string, replace bool) error {
	info, err := renameTo(dir, name)
	if err != nil {
		return err
	}
	if replace {
		if posixOver(h, info) == nil {
			return nil
		}
		info.flags = 1 // ReplaceIfExists
	}
	return Dos(windows.NtSetInformationFile(h, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(info)), uint32(unsafe.Sizeof(*info)), windows.FileRenameInformation)) //nolint:gosec // G103: the pointer is to info, a FILE_RENAME_INFORMATION, for the one call
}

// ErrNoPOSIXRename is RenamePOSIX's answer on a volume that renames by no POSIX semantics (FAT).
var ErrNoPOSIXRename = errors.New("winapi: this volume does not rename by POSIX semantics")

// RenamePOSIX renames the file open at h over name in the folder open at dir by POSIX semantics alone, which replace a file that
// other handles hold open as long as each of them shares delete. A volume that refuses those semantics is ErrNoPOSIXRename; any
// other error is Win32's (Dos), a sharing violation or an access denial among them.
func RenamePOSIX(h, dir windows.Handle, name string) error {
	info, err := renameTo(dir, name)
	if err != nil {
		return err
	}
	err = posixOver(h, info)
	for _, no := range []windows.NTStatus{windows.STATUS_INVALID_PARAMETER, windows.STATUS_NOT_SUPPORTED, windows.STATUS_INVALID_INFO_CLASS, windows.STATUS_NOT_IMPLEMENTED} {
		if errors.Is(err, no) {
			return fmt.Errorf("%w: %w", ErrNoPOSIXRename, Dos(err))
		}
	}
	return Dos(err)
}

// renameTo is the FILE_RENAME_INFORMATION of name in the folder open at dir.
func renameTo(dir windows.Handle, name string) (*renameInfo, error) {
	n, err := windows.UTF16FromString(name)
	if err != nil {
		return nil, err
	}
	info := &renameInfo{rootDirectory: dir}
	if len(n) > len(info.fileName) {
		return nil, windows.ERROR_FILENAME_EXCED_RANGE
	}
	copy(info.fileName[:], n)
	info.fileNameLength = uint32(2 * (len(n) - 1)) //nolint:gosec // G115: n fits fileName, MAX_PATH long, as checked above
	return info, nil
}

// posixOver is the rename of h by info over a file there, by FileRenameInformationEx with POSIX semantics; the NTSTATUS as it is.
func posixOver(h windows.Handle, info *renameInfo) error {
	info.flags = windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS
	return windows.NtSetInformationFile(h, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(info)), uint32(unsafe.Sizeof(*info)), fileRenameInformationEx) //nolint:gosec // G103: the pointer is to info, a FILE_RENAME_INFORMATION_EX, for the one call
}

// Dos is err with an NTSTATUS answered as its Win32 error, which errors.Is matches to fs's errors.
func Dos(err error) error {
	if st, ok := errors.AsType[windows.NTStatus](err); ok {
		return st.Errno()
	}
	return err
}

// Retried is op, tried again for about 635 ms (waits of 5 ms and twice as long up to 320 ms, 635 in
// all, the one figure the module's docs give for this window) while it is a sharing violation or an
// access denial, as a file another process holds answers; a denial by an access list too reaches the caller that late.
func Retried(op func() error) error { return RetriedOn(op, func(error) bool { return false }) }

// AgainLast is the last wait of RetriedOn's window for an error again holds for: waits of 5 ms and
// twice as long up to 5120 ms, about 10.2 s in all, the one figure the module's docs give for it.
// It is longer than Retried's because what it waits on, another process closing a handle it
// already let go, is late only by load, and a loaded runner stretched Retried's 635 ms of waits to
// 6.43 s (go-files PR 100).
const AgainLast = 5120 * time.Millisecond

// RetriedOn is Retried, op also tried again while again holds for its error, in a window of its
// own: waits of 5 ms and twice as long up to AgainLast. again is asked at each refusal that is not
// Retried's, the last one past the window included.
func RetriedOn(op func() error, again func(error) bool) error {
	err := op()
	for wait := 5 * time.Millisecond; triedAgain(err, wait, again); wait *= 2 {
		<-time.After(wait)
		err = op()
	}
	return err
}

// triedAgain is whether RetriedOn tries op again after err, at the wait it has reached.
func triedAgain(err error, wait time.Duration, again func(error) bool) bool {
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return wait <= 320*time.Millisecond
	}
	return err != nil && again(err) && wait <= AgainLast
}

// DeniedGone is whether err, a denial at part in dir, is part's going (Going): delete-pending,
// removed by another process that still holds it open, its name kept until that handle closes, or
// gone since. A delete-pending name answers the one Win32 denial every other refusal of access
// does. A dir that cannot be opened again leaves err the refusal it is.
func DeniedGone(dir *os.Root, part string, err error) bool {
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return false
	}
	d, err := dir.Open(".")
	if err != nil {
		return false
	}
	defer d.Close() //nolint:errcheck // read only; nothing is written through it
	return Going(d, part)
}

// Going is whether name in the folder open at d is delete-pending or gone: opened by d's handle,
// following no reparse point, for its attributes alone and sharing all, only the open's
// STATUS_DELETE_PENDING or STATUS_OBJECT_NAME_NOT_FOUND is that. An open that passes, or is refused
// any other way, is not.
func Going(d *os.File, name string) bool {
	h, err := OpenAt(windows.Handle(d.Fd()), name, How{Access: windows.FILE_READ_ATTRIBUTES,
		Share: windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE, Disposition: windows.FILE_OPEN, Attributes: windows.OBJ_CASE_INSENSITIVE})
	if err == nil {
		windows.CloseHandle(h) //nolint:errcheck,gosec // opened for its status alone
		return false
	}
	return errors.Is(err, windows.STATUS_DELETE_PENDING) || errors.Is(err, windows.STATUS_OBJECT_NAME_NOT_FOUND)
}

const fileLinkInformation = 11 // FILE_INFORMATION_CLASS; FileRenameInformation's layout, flags false

// Link makes name in the folder open at dir a hard link to the file open at h, over nothing: by
// FileLinkInformation on the handle, as os.Root's link does after its own open by name, so only
// the file h is open at can be linked. The error is a Win32 one (Dos).
func Link(h, dir windows.Handle, name string) error {
	n, err := windows.UTF16FromString(name)
	if err != nil {
		return err
	}
	info := renameInfo{rootDirectory: dir}
	if len(n) > len(info.fileName) {
		return windows.ERROR_FILENAME_EXCED_RANGE
	}
	copy(info.fileName[:], n)
	info.fileNameLength = uint32(2 * (len(n) - 1)) //nolint:gosec // G115: n fits fileName, MAX_PATH long, as checked above

	st := windows.NtSetInformationFile(h, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), fileLinkInformation) //nolint:gosec // G103: the pointer is to info, a FILE_LINK_INFORMATION, for the one call
	return Dos(st)
}

// ProgramFolders are the known folders programs are installed in, each asked without checking that
// it is there and each "" where its call fails: the account's own, the native Program Files as a
// 64-bit program asks for it, Program Files as the running program's build sees it, and the 32-bit
// one. appdirs.HereApplications answers them.
func ProgramFolders() (user, x64, files, x86 string) {
	ask := func(id *windows.KNOWNFOLDERID) string {
		p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
		if err != nil {
			return ""
		}
		return p
	}
	return ask(windows.FOLDERID_UserProgramFiles), ask(windows.FOLDERID_ProgramFilesX64), ask(windows.FOLDERID_ProgramFiles), ask(windows.FOLDERID_ProgramFilesX86)
}
