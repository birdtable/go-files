package treesum

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/confine"
)

// fileStandardInfo is FILE_STANDARD_INFO, which x/sys gives no type for.
type fileStandardInfo struct {
	AllocationSize, EndOfFile int64
	NumberOfLinks             uint32
	DeletePending, Directory  uint8
}

// fileCompressionInfo is FILE_COMPRESSION_INFO, which x/sys gives no type for.
type fileCompressionInfo struct {
	CompressedFileSize                      int64
	CompressionFormat                       uint16
	CompressionUnitShift, ChunkShift, Shift uint8
	Reserved                                [3]uint8
}

// fileAttributeTagInfo is FILE_ATTRIBUTE_TAG_INFO, which x/sys gives no type for.
type fileAttributeTagInfo struct {
	attributes, reparseTag uint32
}

// nameSurrogate is the bit of a reparse tag that marks a name for another file: a link, a junction
// or a mounted folder.
const nameSurrogate = 0x20000000

// heldBy reads what a file holds by a handle: its allocation, or for a sparse or compressed file the
// space it holds, which its allocation overstates, its length, its count of names, its volume and its
// file index. The handle is opened by dir's own, for the file's attributes alone, sharing read, write
// and delete, and following no reparse point, as Go's own Stat opens one: a file whose list denies
// read, and one another process holds with no sharing, are each read as on Linux and macOS, and its
// owner's rename or removal of it does not fail while it is held. A link or a junction found there,
// swapped in since the look, is refused, matching confine.ErrOutside. A reparse point that names no
// other file, which Go's look reports as a regular file, a deduplicated file or a cloud file's
// placeholder among them, is counted by a handle to the point itself, so no cloud file is fetched. A link or another reparse point the look found is not opened, and holds the length its
// look gives and no space.
func heldBy(dir *os.Root, name, p string, look fs.FileInfo) (held, error) {
	if !look.Mode().IsRegular() {
		return held{length: look.Size()}, nil
	}
	d, err := dir.Open(".")
	if err != nil {
		return held{}, err
	}
	f, err := confine.Open(dir, name, os.O_RDONLY, 0) // break: a read open, denied by a list or a holder's sharing
	if err != nil {
		return held{}, errors.Join(err, d.Close())
	}
	h, err := heldIn(windows.Handle(f.Fd()), p)
	return h, errors.Join(err, f.Close(), d.Close())
}

// attributesOf opens name in the folder d, at p, by d's handle, with FILE_READ_ATTRIBUTES alone and
// every share, following no reparse point, with a quality of service of identification, as
// confine's own opens of a name for its index alone are made.
func attributesOf(d *os.File, name, p string) (*os.File, error) {
	u, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, &fs.PathError{Op: opSize, Path: p, Err: err}
	}
	qos := windows.SECURITY_QUALITY_OF_SERVICE{Length: uint32(unsafe.Sizeof(windows.SECURITY_QUALITY_OF_SERVICE{})), ImpersonationLevel: windows.SecurityIdentification, ContextTrackingMode: windows.SECURITY_STATIC_TRACKING}
	attrs := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: windows.Handle(d.Fd()), ObjectName: u, SecurityQoS: &qos}
	var h windows.Handle
	err = windows.NtCreateFile(&h, windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE, &attrs, &windows.IO_STATUS_BLOCK{}, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if st, ok := errors.AsType[windows.NTStatus](err); ok {
		err = st.Errno() // a Win32 error, so a name removed since the listing matches fs.ErrNotExist
	}
	if err != nil {
		return nil, &fs.PathError{Op: "NtCreateFile", Path: p, Err: err}
	}
	return os.NewFile(uintptr(h), p), nil
}

func heldIn(h windows.Handle, p string) (held, error) {
	var d windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &d); err != nil {
		return held{}, &fs.PathError{Op: "GetFileInformationByHandle", Path: p, Err: err}
	}
	if d.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		var tag fileAttributeTagInfo
		if err := windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tag)), uint32(unsafe.Sizeof(tag))); err != nil { //nolint:gosec // G103: the pointer is to tag, a FILE_ATTRIBUTE_TAG_INFO, for the one call
			return held{}, &fs.PathError{Op: "GetFileInformationByHandleEx", Path: p, Err: err}
		}
		if tag.reparseTag&nameSurrogate != 0 {
			return held{}, &fs.PathError{Op: opSize, Path: p, Err: fmt.Errorf("a link was put in its place after its look: %w", confine.ErrOutside)}
		}
	}
	var std fileStandardInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileStandardInfo, (*byte)(unsafe.Pointer(&std)), uint32(unsafe.Sizeof(std))); err != nil { //nolint:gosec // G103: the pointer is to std, a FILE_STANDARD_INFO, for the one call
		return held{}, &fs.PathError{Op: "GetFileInformationByHandleEx", Path: p, Err: err}
	}
	space := std.AllocationSize
	if d.FileAttributes&(windows.FILE_ATTRIBUTE_SPARSE_FILE|windows.FILE_ATTRIBUTE_COMPRESSED) != 0 {
		var c fileCompressionInfo
		if err := windows.GetFileInformationByHandleEx(h, windows.FileCompressionInfo, (*byte)(unsafe.Pointer(&c)), uint32(unsafe.Sizeof(c))); err != nil { //nolint:gosec // G103: the pointer is to c, a FILE_COMPRESSION_INFO, for the one call
			return held{}, &fs.PathError{Op: "GetFileInformationByHandleEx", Path: p, Err: err}
		}
		space = c.CompressedFileSize
	}
	id := uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)
	return held{bytes: space, length: std.EndOfFile, names: uint64(std.NumberOfLinks), key: fileKey{dev: d.VolumeSerialNumber, ino: id}}, nil
}

// deviceOf answers nil for every entry: a volume mounted in a folder on Windows is a reparse point,
// which the walk counts and never enters.
func deviceOf(fs.FileInfo) any { return nil }
