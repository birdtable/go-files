//go:build windows

package trust

import (
	"context"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test makes its own volume with diskpart, which Windows has no other built-in command for; the module has no runner
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// freeLetter is a drive letter nothing uses, from Z down, as Q:.
func freeLetter(t *testing.T) string {
	t.Helper()
	used, err := windows.GetLogicalDrives()
	if err != nil {
		t.Fatal(err)
	}
	for i := 25; i > 3; i-- {
		if used&(1<<i) == 0 {
			return string(rune('A'+i)) + ":"
		}
	}
	t.Fatal("no drive letter is free, so no volume of the test's own can be judged")
	return ""
}

// newVolume is the top of a new NTFS volume on a virtual disk of 64 MB, which the test makes,
// attaches and takes away again.
func newVolume(t *testing.T) string {
	t.Helper()
	file, letter, scripts := filepath.Join(nativeDir(t), "volume.vhd"), freeLetter(t), t.TempDir()
	diskpart := func(ctx context.Context, name, lines string) {
		p := filepath.Join(scripts, name)
		if err := os.WriteFile(p, []byte("select vdisk file=\""+file+"\"\r\n"+lines), 0o600); err != nil {
			t.Error(err)
			return
		}
		if out, err := exec.CommandContext(ctx, "diskpart", "/s", p).CombinedOutput(); err != nil { //nolint:gosec // the script is the test's own
			t.Errorf("diskpart: %v: %s\nof the script\n%s", err, out, lines)
		}
	}
	t.Cleanup(func() { diskpart(context.Background(), "detach.txt", "detach vdisk\r\n") })
	diskpart(t.Context(), "attach.txt", "create vdisk file=\""+file+"\" maximum=64 type=expandable\r\nattach vdisk\r\n"+
		"create partition primary\r\nformat fs=ntfs quick\r\nassign letter="+letter[:1]+"\r\n")
	if t.Failed() {
		t.FailNow()
	}
	return letter + `\`
}

// What it costs when this fails: a folder on a second drive passes while Authenticated Users hold
// Modify at the drive's top, and any of them may make the top a reparse point; or the refusal gives a
// fix that rewrites the whole drive. The test sets the list itself, the one Windows 11 gives a new
// volume, since Windows Server gives another.
func TestModifyAtARealVolumesTopIsRefusedWithNoFix(t *testing.T) {
	t.Parallel()
	if !elevated(t, "only an elevated process may attach a volume") {
		return
	}
	vol := newVolume(t)
	setOwnList(t, vol, "D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1301bf;;;AU)(A;OICI;0x1200a9;;;BU)")
	owned := vol + "owned"
	if err := os.Mkdir(owned, 0o700); err != nil {
		t.Fatal(err)
	}
	var es []entry
	for _, sid := range []string{me(t), system, administrators} {
		es = append(es, entry{mode: windows.GRANT_ACCESS, sid: sid, mask: full})
	}
	setList(t, owned, es...)
	want := refusal{want: ErrOthersWrite, says: vol + " lets " + authed + " change it, with the rights 0x1301bf; it is the top of a volume, so no fix is given"}
	for _, p := range []string{vol, owned} {
		_, err := Path(p, Folder, Who{})
		wantRefused(t, p, err, want)
	}
}
