package fileid_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/birdtable/go-files/fileid"
	ifileid "github.com/birdtable/go-files/internal/fileid"
	"github.com/birdtable/go-files/write"
)

// On Windows a file's ID is the volume serial number and the 64-bit file index that
// GetFileInformationByHandle gives for it.
//
// What it costs when this fails: an ID kept by one program and read by another, or by a test
// against the system's own answer, names another file, or none.
func TestOnWindowsTheIDIsTheVolumeSerialAndTheFileIndex(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var d syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &d); err != nil {
		t.Fatal(err)
	}
	want := fileid.ID{Dev: uint64(d.VolumeSerialNumber), Ino: uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)}
	if got, err := fileid.Of(f); got != want || err != nil {
		t.Errorf("Of gives %+v, %v, want %+v", got, err, want)
	}
}

// On a file whose index is read as zero, as internal/fileid's seam makes every index read, Of
// refuses with an error that names the file and matches fileid.ErrNoFileIndex,
// write.ErrNoFileIndex and errors.ErrUnsupported, with the zero ID.
//
// What it costs when this fails: on a WebDAV drive or an SMB share that gives no index, every file
// answers one ID, and a program takes any file for the one it kept, or tells the refusal from
// write's and lock's by its text alone.
func TestOfRefusesAFileWithNoUsableIndex(t *testing.T) { //nolint:paralleltest // serial: SeamNoIndex moves shared state in internal/fileid
	// serial: SeamNoIndex moves shared state in internal/fileid
	path := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	defer ifileid.SeamNoIndex()()
	id, err := fileid.Of(f)
	if id != (fileid.ID{}) || !errors.Is(err, fileid.ErrNoFileIndex) || !errors.Is(err, write.ErrNoFileIndex) ||
		!errors.Is(err, errors.ErrUnsupported) || err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Of on a file with no usable index gives %+v, %v, want ErrNoFileIndex naming %s", id, err, path)
	}
}
