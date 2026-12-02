package appdirs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/appdirs"
	"golang.org/x/sys/unix"
)

// On macOS a folder on devfs, which carries the local-mount flag and is neither APFS, HFS+, FAT nor
// exFAT, is Unknown, named devfs, with no error.
//
// What it costs when this fails: the local-mount flag alone decides, as it would for a macFUSE
// volume mounted with -o local.
func TestVolumeAnswersUnknownOnDevfs(t *testing.T) {
	t.Parallel()
	if got, err := appdirs.Volume("/dev"); err != nil || got != (appdirs.VolumeInfo{Type: "devfs", Kind: appdirs.Unknown}) {
		t.Errorf("Volume(/dev) = %+v, %v, want Unknown devfs and no error", got, err)
	}
}

// On macOS a folder below one that carries a File Provider attribute is SyncPlaceholder, and a
// folder below an unmarked Library/CloudStorage folder Unknown, both on the temp folder's APFS
// volume, which Volume answers Local beside them.
//
// What it costs when this fails: a folder in a File Provider domain, iCloud Drive or a third-party
// one, is answered by its APFS volume alone, so Local.
func TestVolumeReadsTheFileProvidersMarksOnAnAPFSVolume(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	marked := filepath.Join(dir, "domain", "data")
	unmarked := filepath.Join(dir, "Library", "CloudStorage", "Provider", "data")
	for _, d := range []string{marked, unmarked} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := unix.Setxattr(filepath.Join(dir, "domain"), "com.apple.fileprovider.dir#N", []byte{'1'}, 0); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path string
		want appdirs.VolumeKind
	}{
		{dir, appdirs.Local},
		{marked, appdirs.SyncPlaceholder},
		{unmarked, appdirs.Unknown},
	} {
		if got, err := appdirs.Volume(c.path); err != nil || got.Kind != c.want || got.Type != "apfs" {
			t.Errorf("Volume(%s) = %+v, %v, want %v on apfs", c.path, got, err, c.want)
		}
	}
}

// On macOS a folder below an unmarked Library/CloudStorage or Library/Mobile Documents folder is
// Unknown under every spelling the temp folder's APFS volume takes for those folders, each folder
// made once as the system spells it: as made, all in lower case, CloudStorage with the long s,
// and with the ligatures for st, U+FB05 and U+FB06, which Go's simple case folding does not take
// for st. Each spelling is first proved the same folder as the one made, by os.SameFile.
//
// What it costs when this fails: a path a program was handed in another spelling, from a config
// value, an argument or os.Getwd, misses the one check between an unmarked provider folder and
// Local.
func TestVolumeReadsAProviderFolderUnknownInEachSpelling(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, made := range []string{"Library/CloudStorage/Provider/data", "Library/Mobile Documents/com~apple~CloudDocs/data"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(made)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ rel, made string }{
		{"Library/CloudStorage/Provider/data", ""},
		{"library/cloudstorage/provider/data", "Library/CloudStorage/Provider/data"},
		{"Library/Cloud\u017ftorage/Provider/data", "Library/CloudStorage/Provider/data"},
		{"Library/Cloud\ufb05orage/Provider/data", "Library/CloudStorage/Provider/data"},
		{"Library/Cloud\ufb06orage/Provider/data", "Library/CloudStorage/Provider/data"},
		{"Library/Mobile Documents/com~apple~CloudDocs/data", ""},
		{"library/mobile documents/com~apple~CloudDocs/data", "Library/Mobile Documents/com~apple~CloudDocs/data"},
	} {
		p := filepath.Join(dir, filepath.FromSlash(c.rel))
		if c.made != "" {
			spelled, err := os.Stat(p)
			if err != nil {
				t.Errorf("%q: %v, and want the volume to take it for %s", c.rel, err, c.made)
				continue
			}
			if made, err := os.Stat(filepath.Join(dir, filepath.FromSlash(c.made))); err != nil || !os.SameFile(spelled, made) {
				t.Errorf("%q is not the folder %s made (%v): the volume does not take the one spelling for the other", c.rel, c.made, err)
				continue
			}
		}
		if got, err := appdirs.Volume(p); err != nil || got != (appdirs.VolumeInfo{Type: "apfs", Kind: appdirs.Unknown}) {
			t.Errorf("Volume(%q) = %+v, %v, want Unknown on apfs", c.rel, got, err)
		}
	}
}
