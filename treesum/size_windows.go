package treesum

import (
	"errors"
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

// heldBy reads what a file holds by a handle, opened through confine so a link swapped in is
// refused: its allocation, or for a sparse or compressed file the space it holds, which its
// allocation overstates, its length, its count of names, its volume and its file index. A link or
// another reparse point is not opened, and holds the length its look gives and no space.
func heldBy(dir *os.Root, name, p string, look fs.FileInfo) (held, error) {
	if !look.Mode().IsRegular() {
		return held{length: look.Size()}, nil
	}
	f, err := confine.Open(dir, name, os.O_RDONLY, 0)
	if err != nil {
		return held{}, err
	}
	h, err := heldIn(windows.Handle(f.Fd()), p)
	return h, errors.Join(err, f.Close())
}

func heldIn(h windows.Handle, p string) (held, error) {
	var d windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &d); err != nil {
		return held{}, &fs.PathError{Op: "GetFileInformationByHandle", Path: p, Err: err}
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
