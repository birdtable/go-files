//go:build windows

package trust

import (
	"context"
	"encoding/binary"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test makes its own volume with diskpart, which Windows has no other built-in command for; the module has no runner
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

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

// diskpart runs the script of lines.
func diskpart(ctx context.Context, t *testing.T, lines string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "script.txt")
	if err := os.WriteFile(p, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(ctx, "diskpart", "/s", p).CombinedOutput(); err != nil { //nolint:gosec // the script is the test's own
		t.Fatalf("diskpart: %v: %s\nof the script\n%s", err, out, lines)
	}
}

// newVolume is the top of a new NTFS volume with the access list Windows gives one, on a virtual
// disk the test makes, attaches and takes away again.
func newVolume(t *testing.T) string {
	t.Helper()
	file, letter := filepath.Join(nativeDir(t), "volume.vhd"), freeLetter(t)
	script := t.TempDir()
	detach := filepath.Join(script, "detach.txt")
	if err := os.WriteFile(detach, []byte("select vdisk file=\""+file+"\"\r\ndetach vdisk\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if out, err := exec.CommandContext(context.Background(), "diskpart", "/s", detach).CombinedOutput(); err != nil { //nolint:gosec // the script is the test's own
			t.Errorf("detach the test's volume: %v: %s", err, out)
		}
	})
	diskpart(t.Context(), t, "create vdisk file=\""+file+"\" maximum=64 type=expandable\r\nattach vdisk\r\ncreate partition primary\r\n"+
		"format fs=ntfs quick\r\nassign letter="+letter[:1]+"\r\n")
	return letter + `\`
}

// lockedFolder makes p, a folder that inherits nothing and that this account, SYSTEM and
// Administrators alone may change.
func lockedFolder(t *testing.T, p string) {
	t.Helper()
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	lock(t, p)
}

func lock(t *testing.T, p string) {
	t.Helper()
	var es []entry
	for _, sid := range []string{me(t), system, administrators} {
		es = append(es, entry{mode: windows.GRANT_ACCESS, sid: sid, mask: full})
	}
	setList(t, p, es...)
}

// setReparse sets the reparse data b on p, opened for access, which must be granted.
func setReparse(t *testing.T, p string, access uint32, b []byte) error {
	t.Helper()
	h, err := openName(p, access)
	if err != nil {
		t.Fatalf("open %s for %#x, which its list grants: %v", p, access, err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var n uint32
	return windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &b[0], uint32(len(b)), nil, 0, &n, nil)
}

// setCaseSensitive turns on case sensitivity for the names in the folder p, as fsutil does.
func setCaseSensitive(t *testing.T, p string) error {
	t.Helper()
	h, err := openName(p, windows.FILE_WRITE_ATTRIBUTES|windows.SYNCHRONIZE)
	if err != nil {
		t.Fatalf("open %s to write its attributes, which its list grants: %v", p, err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	on := uint32(1) // FILE_CS_FLAG_CASE_SENSITIVE_DIR
	var iosb windows.IO_STATUS_BLOCK
	return windows.NtSetInformationFile(h, &iosb, (*byte)(unsafe.Pointer(&on)), uint32(unsafe.Sizeof(on)), windows.FileCaseSensitiveInformation)
}

// asNetworkService runs f as a subtest on a thread that impersonates NetworkService, one of
// Authenticated Users, and ends with it.
func asNetworkService(t *testing.T, name string, f func(t *testing.T)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		runtime.LockOSThread()
		debugPrivilege(t)
		impersonate(t, system)
		impersonate(t, networkService)
		f(t)
	})
}

// What it costs when this fails: a folder right in the top of a second drive passes the walk while
// another account can put its own in its place, by turning the top into a link, by a second name
// that differs in case alone, or by a rename; or a drive letter that is no volume passes as one.
// Each attack has a control, the same call where it must work, so that a refusal is the system's
// answer and not a call made wrong.
func TestAFolderRightInARealVolumesTopIsHeldAgainstAnotherAccount(t *testing.T) {
	t.Parallel()
	if !elevated(t, "only an elevated process may attach a volume and take another account's token") {
		return
	}
	vol := newVolume(t)
	src, plain, file, link := vol+"src", vol+"plain", vol+"file", vol+"link"
	lockedFolder(t, src)
	id, err := ident(src)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("the default list", func(t *testing.T) {
		n, err := look(vol)
		if err != nil || !n.volumeRoot {
			t.Fatalf("%s is read as %+v, %v, and want the top of a volume", vol, n, err)
		}
		t.Logf("the list Windows gives a new volume: %+v", n.dacl.aces)
		_, err = Path(src, Folder, Who{})
		wantRefused(t, "an owned folder, inheritance off", err, refusal{})
		_, err = Path(vol, Folder, Who{})
		wantRefused(t, "the top itself", err, refusal{want: ErrOthersWrite, says: "lets " + authed})
		_, err = Path(src, Folder, Who{RootOnly: true})
		wantRefused(t, "root alone", err, refusal{want: ErrOthersWrite, says: "the top of a volume"})

		if err := os.Mkdir(plain, 0o700); err != nil {
			t.Fatal(err)
		}
		_, err = Path(plain, Folder, Who{})
		wantRefused(t, "a folder that inherits the drive's entries", err, refusal{want: ErrOthersWrite, fix: removeGrant(plain, authed), says: "lets " + authed})
		if runFix(t, removeGrant(plain, authed)) {
			_, err = Path(plain, Folder, Who{})
			wantRefused(t, "the same once its fix is run", err, refusal{})
		}

		const held = "where only a folder passes"
		newFile(t, file)
		lock(t, file)
		_, err = Path(file, File, Who{})
		wantRefused(t, "a file right in the top", err, refusal{want: ErrNotOwners, says: held})
		junction(t, link, src)
		_, err = Path(link, Folder, Who{})
		wantRefused(t, "a link right in the top", err, refusal{want: ErrNotOwners, says: held})
	})

	asNetworkService(t, "the top is made no reparse point", func(t *testing.T) {
		// A tag of no vendor's with the directory bit, which a folder that is not empty may carry.
		vendor := binary.LittleEndian.AppendUint32(nil, 0x10000000|0x1234)
		vendor = append(vendor, 4, 0, 0, 0)                                            // the length of the data, and nothing reserved
		vendor = append(vendor, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16) // the vendor's GUID
		vendor = append(vendor, 'd', 'a', 't', 'a')
		for _, c := range []struct {
			name  string
			b     []byte
			holds bool // whether the control's folder holds a name
		}{{"junction", mountPoint(src), false}, {"directory", vendor, true}} {
			control := vol + "theirs-" + c.name
			if err := os.Mkdir(control, 0o700); err != nil {
				t.Fatal(err)
			}
			if c.holds {
				newFile(t, filepath.Join(control, "f"))
			}
			if err := setReparse(t, control, windows.FILE_WRITE_ATTRIBUTES, c.b); err != nil {
				t.Errorf("the control: the %s tag on a folder of its own: %v, so its refusal at the top proves nothing", c.name, err)
			}
			for _, access := range []uint32{windows.FILE_WRITE_ATTRIBUTES, windows.FILE_WRITE_DATA, windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES | windows.FILE_WRITE_DATA} {
				err := setReparse(t, vol, access, c.b)
				t.Logf("the %s tag at the top, opened for %#x: %v", c.name, access, err)
				if err == nil {
					t.Errorf("another account set the %s tag on the top of the volume, opened for %#x", c.name, access)
				}
			}
			if n, err := look(vol); err != nil || n.typ != fs.ModeDir {
				t.Errorf("the top is of type %v, %v, after the %s tag, and want a folder", n.typ, err, c.name)
			}
		}
	})

	control := vol + "case"
	lockedFolder(t, control)
	if err := setCaseSensitive(t, control); err != nil {
		t.Errorf("the control: case sensitivity on an empty folder of this account's: %v, so its refusal at the top proves nothing", err)
	}
	asNetworkService(t, "the top is not made case-sensitive", func(t *testing.T) {
		err := setCaseSensitive(t, vol)
		t.Logf("case sensitivity at the top: %v", err)
		if err == nil {
			t.Error("another account turned on case sensitivity at the top of the volume")
		}
		if err := os.Mkdir(vol+"SRC", 0o700); err == nil {
			t.Error("another account made SRC beside src")
		}
	})

	asNetworkService(t, "an owned folder is not renamed or removed", func(t *testing.T) {
		theirs := vol + "theirs"
		if err := os.Mkdir(theirs, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(theirs, theirs+"2"); err != nil {
			t.Errorf("the control: a rename of its own folder: %v, so the refusals prove nothing", err)
		}
		if err := os.Rename(src, vol+"gone"); err == nil {
			t.Error("another account renamed this account's folder")
		}
		if err := os.Remove(src); err == nil {
			t.Error("another account removed this account's folder")
		}
		if err := os.Remove(vol); err == nil {
			t.Error("another account removed the top of the volume")
		}
	})
	if now, err := ident(src); err != nil || now != id {
		t.Errorf("%s is %v, %v, after the attacks, and want the folder made first, %v", src, now, err, id)
	}

	t.Run("a letter that stands for a folder", func(t *testing.T) {
		others := vol + "others"
		if err := os.Mkdir(others, 0o700); err != nil {
			t.Fatal(err)
		}
		setList(t, others, entry{mode: windows.GRANT_ACCESS, sid: me(t), mask: full}, grant(authed, 0x1301bf))
		lockedFolder(t, filepath.Join(others, "src"))
		letter := freeLetter(t)
		name, target := windows.StringToUTF16Ptr(letter), windows.StringToUTF16Ptr(others) //nolint:staticcheck // both are the test's own, with no NUL
		if err := windows.DefineDosDevice(0, name, target); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			const remove = 0x2 // DDD_REMOVE_DEFINITION
			if err := windows.DefineDosDevice(remove, name, nil); err != nil {
				t.Errorf("take %s away: %v", letter, err)
			}
		})
		_, err := Path(letter+`\src`, Folder, Who{})
		wantRefused(t, "a folder under a subst letter", err, refusal{want: ErrOthersWrite, says: "lets " + authed})
	})

	const drive = "D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1301bf;;;AU)(A;OICI;0x1200a9;;;BU)"
	for _, right := range []string{"0x40", "0x40000", "0x80000"} {
		t.Run("the default list with "+right, func(t *testing.T) {
			setOwnList(t, vol, drive+"(A;;"+right+";;;NS)")
			_, err := Path(src, Folder, Who{})
			wantRefused(t, right, err, refusal{want: ErrOthersWrite, says: "lets " + networkService + " change it, with the rights " + right})
			setOwnList(t, vol, drive)
			_, err = Path(src, Folder, Who{})
			wantRefused(t, "without "+right, err, refusal{})
		})
	}
}
