package trust

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What it costs when this fails: on macOS a folder whose mode is this account's alone, and whose
// access list lets others write it, is told as one no other can write; or one account of the list
// is told and the other is not; or what is told does not go once its fix is made.
func TestOthersWriteOnMacOSReadsTheListBesideACleanMode(t *testing.T) {
	t.Parallel()
	d := realDir(t)
	if err := os.Chmod(d, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(d)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	setList(t, d, []macACE{allowMac(everyoneID, macWriteData), allowMac(someGUID, macWriteData)})
	got, err := OthersWrite(f)
	wantOthers(t, "a list that lets two write", d, got, err, letIn{Fix{Revoke: everyoneID}, everyoneID}, letIn{Fix{Revoke: someGUID}, someGUID})
	for _, u := range got {
		u.Fix.Path = d
		applyMacFix(t, u.Fix, d)
	}
	got, err = OthersWrite(f)
	wantOthers(t, "the same, each fix made", d, got, err)
}

// What it costs when this fails: on macOS, whose list is read by the name, a file renamed away is
// told as one no other account can write, or by the list of the file now at its name; or the mode
// read of the file held, which already says yes, is lost with the list.
func TestOthersWriteOfAFileMovedAwayOnMacOSAnswersByItsModeOrNotAtAll(t *testing.T) {
	t.Parallel()
	d := realDir(t)
	p := filepath.Join(d, "f")
	mk(t, p, File, 0o600)
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := os.Rename(p, p+"2"); err != nil {
		t.Fatal(err)
	}
	if got, err := OthersWrite(f); got != nil || !errors.Is(err, ErrReplaced) {
		t.Errorf("a file of mode 0600 moved away: %v, %v, and want none and ErrReplaced", got, err)
	}
	if err := f.Chmod(0o666); err != nil {
		t.Fatal(err)
	}
	got, err := OthersWrite(f)
	wantOthers(t, "a file of mode 0666 moved away", p, got, err, letIn{Fix{Clear: 0o022}, "its group and others"})
}

// What it costs when this fails: on macOS the type of a volume is not read, so a share or a FUSE
// mount is judged by the modes it makes up; or each folder on the system's own disk is unread.
func TestOthersWriteOnMacOSJudgesAVolumeByItsType(t *testing.T) {
	t.Parallel()
	f, err := os.Open("/dev/null") // on devfs
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, err := OthersWrite(f); got != nil || !errors.Is(err, ErrMount) || !strings.Contains(err.Error(), `of type "devfs"`) {
		t.Errorf("a name on devfs: %v, %v, and want none and ErrMount for its type", got, err)
	}
}
