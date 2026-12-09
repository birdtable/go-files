// Package fileid gives an open file's identity, a value a program can keep and compare: two names
// that reach one file give one ID, and a file made at a name another file left gives another while
// the first is still there. On Unix it is the device and inode of the file's stat, and on Windows
// the volume's serial number and the file's 64-bit index. A Windows file whose index tells it from
// no other, a zero one (every file on a WebDAV drive or some SMB servers) or an all-ones one (some
// files on ReFS, whose real ID is 128-bit), is refused with ErrNoFileIndex, as write, confine and
// lock refuse it, since every such file would read one ID. The package builds on Unix and Windows
// alone, as trust does: plan9, js and wasip1 have no Of. Experimental.
//
// Built on os.File's Stat and syscall's Stat_t on Unix, and syscall's GetFileInformationByHandle on
// Windows. It adds the identity as one comparable value on both, and the refusal of an index that
// tells a file from no other. The program configures nothing: it hands Of an open file.
package fileid

import (
	"fmt"
	"os"

	ifileid "github.com/birdtable/go-files/internal/fileid"
)

// ID is a file's identity on its system: Dev, the device on Unix and the volume's serial number on
// Windows, and Ino, the inode on Unix and the 64-bit file index on Windows. Two files open at once
// with equal IDs are one file, except on Windows across two volumes of one serial number, as a
// cloned disk or a copied VHD has its source's: there two files can give one ID, and os.SameFile
// takes them for one too. A system reuses an ID once its file is gone from every name and every
// handle, so an ID kept past that names whatever file takes it next. Experimental.
type ID struct {
	Dev, Ino uint64
}

// ErrNoFileIndex is Of's refusal of a Windows file whose index, zero or all-ones, tells it from no
// other. It is the one value write.ErrNoFileIndex is, so errors.Is matches either, and
// it matches errors.ErrUnsupported. Experimental.
var ErrNoFileIndex = ifileid.ErrNoFileIndex

// Of is f's ID, read from the open file and not from its name, so a file put at the name since f
// was opened does not answer. A Windows file whose index is zero or all-ones is ErrNoFileIndex,
// with f's name; and a nil f is os.ErrInvalid. Experimental.
func Of(f *os.File) (ID, error) {
	if f == nil {
		return ID{}, os.ErrInvalid
	}
	id, err := of(f)
	if err != nil {
		return ID{}, fmt.Errorf("fileid: %s: %w", f.Name(), err)
	}
	return id, nil
}
