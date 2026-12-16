package winapi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Identify is the flag pair every CreateFile of go-files passes: SECURITY_SQOS_PRESENT with
// SECURITY_IDENTIFICATION, so where an open lands on a named pipe its server may learn who the
// caller is and act as it in nothing. Without it the system lets a pipe's server impersonate the
// client, which a server holding SeImpersonatePrivilege can act with. Static tracking is
// CreateFile's own when the pair is passed. The system reads SECURITY_SQOS_PRESENT as
// FILE_FLAG_OPEN_NO_RECALL too, the two being one bit, so an open with it leaves a file's data in
// remote storage, which no open of go-files' attributes or of a file trust reads asks to recall.
// trust and trust/trusttest, which may not import this package, pass the same pair by hand.
const Identify = windows.SECURITY_SQOS_PRESENT | windows.SECURITY_IDENTIFICATION

// CreateFile is windows.CreateFile with Identify added to flags, no security attributes and no
// template, the one CreateFile confine and appdirs call.
func CreateFile(name *uint16, access, share, disposition, flags uint32) (windows.Handle, error) {
	return windows.CreateFile(name, access, share, nil, disposition, flags|Identify, 0)
}

// identifyOnly is the SECURITY_QUALITY_OF_SERVICE OpenAt gives NtCreateFile: identification,
// with static tracking, the client's token taken once at the open.
func identifyOnly() *windows.SECURITY_QUALITY_OF_SERVICE {
	return &windows.SECURITY_QUALITY_OF_SERVICE{
		Length:              uint32(unsafe.Sizeof(windows.SECURITY_QUALITY_OF_SERVICE{})),
		ImpersonationLevel:  windows.SecurityIdentification,
		ContextTrackingMode: windows.SECURITY_STATIC_TRACKING,
	}
}

// fileAttributeTagInfo is FILE_ATTRIBUTE_TAG_INFO, which x/sys does not name.
type fileAttributeTagInfo struct {
	attributes, reparseTag uint32
}

// nameSurrogate is the bit of a reparse tag that marks a name for another file, a link or a
// junction, as IsReparseTagNameSurrogate reads it.
const nameSurrogate = 0x20000000

// OpenPath opens path for its attributes alone, sharing nothing, and a folder as a file: while its
// handle is open, another program's rename over the file or delete of it is refused with "Access
// is denied" (see OpenPathShared). Its last name is opened where it is a reparse point, then, with
// follow and where that is a name surrogate, a link or a junction, opened again through it, as os.Stat opens a name. Every open
// passes Identify, so none lets a pipe's server act as the caller, where Go's own opens let it. A
// link on the way to the last name is followed. An error is an *fs.PathError, matching
// fs.ErrNotExist for a name not there.
func OpenPath(path string, follow bool) (*os.File, error) { return openPath(path, follow, 0) }

// OpenPathShared is OpenPath sharing read, write and delete, so while its handle is open another
// program may still write the file, delete it, or rename another over it with POSIX semantics. A
// rename over it by MoveFileEx, as os.Rename renames, is still refused while the handle is open,
// whatever it shares: NTFS refuses that legacy rename over any open file.
func OpenPathShared(path string, follow bool) (*os.File, error) {
	return openPath(path, follow, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE)
}

func openPath(path string, follow bool, share uint32) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := CreateFile(p, windows.FILE_READ_ATTRIBUTES, share, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if err != nil {
		return nil, &fs.PathError{Op: "CreateFile", Path: path, Err: err}
	}
	if !follow {
		return os.NewFile(uintptr(h), path), nil
	}
	// A pipe or a character device keeps no reparse point, and may answer no query of one: as
	// os.Stat does, only a file on a disk is asked.
	ft, err := windows.GetFileType(h)
	switch {
	case err != nil:
		return nil, &fs.PathError{Op: "GetFileType", Path: path, Err: errors.Join(err, windows.CloseHandle(h))}
	case ft != windows.FILE_TYPE_DISK:
		return os.NewFile(uintptr(h), path), nil
	}
	var tag fileAttributeTagInfo
	err = windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tag)), uint32(unsafe.Sizeof(tag))) //nolint:gosec // G103: the pointer is to tag, a FILE_ATTRIBUTE_TAG_INFO, for the one call
	switch {
	case err != nil:
		return nil, &fs.PathError{Op: "GetFileInformationByHandleEx", Path: path, Err: errors.Join(err, windows.CloseHandle(h))}
	case tag.attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 || tag.reparseTag&nameSurrogate == 0:
		return os.NewFile(uintptr(h), path), nil
	}
	if err := windows.CloseHandle(h); err != nil {
		return nil, &fs.PathError{Op: "CloseHandle", Path: path, Err: err}
	}
	h, err = CreateFile(p, windows.FILE_READ_ATTRIBUTES, share, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return nil, &fs.PathError{Op: "CreateFile", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// OpenSame opens path for its file index alone, following its links, with FILE_READ_ATTRIBUTES and
// sharing all, so a file another process holds is opened, and FILE_FLAG_BACKUP_SEMANTICS, so a folder
// opens as a file does. It answers the file once Same finds it the file held; one swapped in at path
// since the caller's look is closed and refused with changed. The caller tests the index of the file
// answered (fileid.Check), which is then of the file compared, and closes it. confine and appdirs
// share this one open.
func OpenSame(path string, held os.FileInfo, changed error) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path) // owns h, and closes it
	if err := Same(f, held, changed); err != nil {
		f.Close() //nolint:errcheck,gosec // G104: read only; a swapped file not kept, nothing read through it
		return nil, err
	}
	return f, nil
}

// Same answers changed where f, by its Stat, is not the file held, as os.SameFile compares them, and
// a Stat that fails with its own error.
func Same(f *os.File, held os.FileInfo, changed error) error {
	got, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(got, held) {
		return changed
	}
	return nil
}

// OpenFolder is os.Open of a folder by CreateFile with Identify, the Open a make by path is given:
// path opened to read, sharing read, write and delete, every link on the way and at its last name
// followed, as os.Open opens a folder, so the open lets no pipe's server reached on the way act
// as the caller. A link to another host's share, \\host\share\..., is the same case as a UNC path
// by name, which is not refused: the open connects to that host and authenticates the caller to
// it, and planting the link needs the right to make links. Through a link to a pipe on this host's
// own pipes share, \\localhost\pipe\<name>, the share's server opens the pipe at the level asked,
// so its server gets identification alone
// (TestALinkToTheLoopbackPipesShareGivesItsServerIdentificationAlone, read natively in CI run
// 46150543409). A file opens the same way, as os.Open opens one, and nowait.Read opens its file
// through it. A long path is opened by its \\?\ form, as longPath gives it, so a path os.Open
// opens where long paths are off this opens too. An error is an *fs.PathError naming path.
func OpenFolder(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// Stat is os.Stat by OpenPath: the answer is read from a handle opened through path's last link, as
// os.Stat reads it, and is one os.SameFile compares, its volume and index read on the handle. It
// never asks GetFileAttributesEx, whose open of the name passes no quality of service.
func Stat(path string) (fs.FileInfo, error) { return stat(path, true, OpenPath) }

// StatShared is Stat by OpenPathShared, whose open refuses no other program's write, delete or
// POSIX rename of the file while it is open, and refuses a MoveFileEx rename over it.
func StatShared(path string) (fs.FileInfo, error) { return stat(path, true, OpenPathShared) }

// Lstat is os.Lstat by OpenPath: the answer is of path's last name itself where it is a reparse point,
// and, as os.Lstat takes a path that ends in a separator, of what it leads to where path ends in
// one.
func Lstat(path string) (fs.FileInfo, error) {
	return stat(path, path != "" && os.IsPathSeparator(path[len(path)-1]), OpenPath)
}

func stat(path string, follow bool, open func(string, bool) (*os.File, error)) (fs.FileInfo, error) {
	f, err := open(path, follow)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if cerr := f.Close(); err == nil && cerr != nil {
		return nil, cerr
	}
	if err != nil {
		return nil, err
	}
	return fi, nil
}

// symlinkRelative is SYMLINK_FLAG_RELATIVE, the flag of a link whose target is stored relative to
// the link's own folder.
const symlinkRelative = 1

// Readlink is os.Readlink by OpenPath: the target of the link or junction at path's last name,
// spelled as os.Readlink spells it (C:\dir, \\host\share\dir, the stored text of a relative link,
// \\?\Volume{...}\ for a volume), read from a handle opened on the name itself, so no open of path
// lets a pipe's server act as the caller. A reparse point of another kind is answered as
// os.Readlink answers it, with an error matching fs.ErrNotExist, and a link that is not relative
// and not under \??\ is refused (ErrNTTarget). An error is an *fs.PathError.
func Readlink(path string) (string, error) {
	f, err := OpenPath(path, false)
	if err != nil {
		return "", err
	}
	target, err := ReadlinkHandle(windows.Handle(f.Fd()), path)
	if cerr := f.Close(); err == nil && cerr != nil {
		return "", &fs.PathError{Op: "readlink", Path: path, Err: cerr}
	}
	return target, err
}

// ReadlinkHandle is Readlink of the name open at h, which the caller opened on the name itself,
// with path its spelling in an error.
func ReadlinkHandle(h windows.Handle, path string) (string, error) {
	var buf [windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE]byte
	var n uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE, &n, nil); err != nil {
		return "", &fs.PathError{Op: "readlink", Path: path, Err: err}
	}
	target, err := linkTarget(buf[:n])
	if err != nil {
		return "", &fs.PathError{Op: "readlink", Path: path, Err: err}
	}
	return target, nil
}

// ErrNTTarget is a link, not relative, whose target is an NT name os.Symlink writes in no link.
var ErrNTTarget = fmt.Errorf("the link is not relative and its target is an NT name not under \\??\\, which no path on a drive spells: %w", fs.ErrInvalid)

// linkTarget is the target b holds, a REPARSE_DATA_BUFFER, or its refusal, as Readlink answers: a
// link's or a junction's substitute name, a relative link's as stored and any other as a DOS path.
func linkTarget(b []byte) (string, error) {
	le := binary.LittleEndian
	if len(b) < 16 {
		return "", fmt.Errorf("the reparse data is %d bytes, too short for a header", len(b))
	}
	var names []byte
	relative := false
	switch tag := le.Uint32(b); tag {
	case windows.IO_REPARSE_TAG_SYMLINK:
		if len(b) < 20 {
			return "", fmt.Errorf("the link's reparse data is %d bytes, too short for its flags", len(b))
		}
		names, relative = b[20:], le.Uint32(b[16:])&symlinkRelative != 0
	case windows.IO_REPARSE_TAG_MOUNT_POINT:
		names = b[16:]
	default:
		return "", fmt.Errorf("a reparse point of tag %#x, neither a link nor a junction: %w", tag, fs.ErrNotExist)
	}
	off, size := int(le.Uint16(b[8:])), int(le.Uint16(b[10:]))
	if off%2 != 0 || size%2 != 0 || off+size > len(names) {
		return "", fmt.Errorf("the substitute name at %d, %d bytes, lies outside the %d bytes of names", off, size, len(names))
	}
	u := make([]uint16, size/2)
	for i := range u {
		u[i] = le.Uint16(names[off+2*i:])
	}
	s := windows.UTF16ToString(u)
	if relative {
		return s, nil
	}
	if le.Uint32(b) == windows.IO_REPARSE_TAG_SYMLINK && !strings.HasPrefix(s, `\??\`) {
		return "", fmt.Errorf("%q: %w", s, ErrNTTarget)
	}
	return dosTarget(s), nil
}

// dosTarget is s, an NT path, as os.Readlink spells it: \??\C:\dir as C:\dir, \??\UNC\host\share
// as \\host\share, any other \??\ name as \\?\ and the name, and anything else as it is.
func dosTarget(s string) string {
	rest, ok := strings.CutPrefix(s, `\??\`)
	switch {
	case !ok:
		return s
	case len(rest) >= 2 && rest[1] == ':':
		return rest
	case strings.HasPrefix(rest, `UNC\`):
		return `\\` + rest[4:]
	}
	return `\\?\` + rest
}
