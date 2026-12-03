package fileid

import (
	"os"
	"syscall"

	ifileid "github.com/birdtable/go-files/internal/fileid"
)

// of is f's volume serial number and 64-bit file index, from GetFileInformationByHandle, or
// ErrNoFileIndex where the index is zero or all-ones, as internal/fileid judges it.
func of(f *os.File) (ID, error) {
	ok, err := ifileid.Indexed(f, false)
	if err != nil {
		return ID{}, err
	}
	if !ok {
		return ID{}, ErrNoFileIndex
	}
	var d syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &d); err != nil {
		return ID{}, err
	}
	return ID{Dev: uint64(d.VolumeSerialNumber), Ino: uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)}, nil
}
