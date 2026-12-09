package winapi_test

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows"          //nolint:depguard // arch.ports.24: go-files is a platform library and internal/winapi its folder for x/sys (layer-winapi); the preset has no place for a platform library yet
	"golang.org/x/sys/windows/registry" //nolint:depguard // arch.ports.24: go-files is a platform library and internal/winapi its folder for x/sys (layer-winapi); the preset has no place for a platform library yet

	"github.com/birdtable/go-files/internal/winapi"
)

// longPath, the name OpenFolder hands CreateFile, gives a path of 248 UTF-16 units or more, full,
// the \\?\ form, as os gives one it opens where long paths are off: a drive's path takes \\?\, its
// full form read as GetFullPathName reads it, slashes and .. resolved; a share's \\host\share\...
// takes \\?\UNC\; and a short path, one already in the \\?\ form and a device's \\.\ are as they
// are. The answers are the same whatever the runner's LongPathsEnabled says, so this row is red
// on a longPath that drops the prefix on any runner; it logs the setting.
// TestOpenFolderOpensALongPathWhereTheProcessIsNotLongPathAware holds that OpenFolder passes
// longPath's form.
//
// What it costs when this fails: nowait.Read, and update.JSON through it, refuse a file at a path
// of 248 or more UTF-16 units that os.Open, Read's open in v0.25.1, opens where long paths are off;
// or a path is opened by a name other than the one it spells.
func TestLongPathGivesALongNameTheExtendedFormAsOsDoes(t *testing.T) {
	t.Parallel()
	enabled := "not read"
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\FileSystem`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("LongPathsEnabled"); err == nil {
			enabled = strconv.FormatUint(v, 10)
		} else {
			enabled = "absent: " + err.Error()
		}
		_ = k.Close()
	}
	t.Logf("this runner's LongPathsEnabled: %s", enabled)
	long := strings.Repeat(`folder\`, 42) + "file.json" // 303 units
	for _, c := range []struct{ what, path, want string }{
		{"a short path from a drive", `C:\Windows\win.ini`, `C:\Windows\win.ini`},
		{"a short path from a share", `\\host\share\file.json`, `\\host\share\file.json`},
		{"a long path from a drive", `C:\` + long, `\\?\C:\` + long},
		{"a long path with slashes and ..", `C:/up/../` + strings.ReplaceAll(long, `\`, `/`), `\\?\C:\` + long},
		{"a long path from a share", `\\host\share\` + long, `\\?\UNC\host\share\` + long},
		{"a long path already in the extended form", `\\?\C:\` + long, `\\?\C:\` + long},
		{"a long device path", `\\.\pipe\` + long, `\\.\pipe\` + long},
	} {
		if got := winapi.LongPath(c.path); got != c.want {
			t.Errorf("%s: longPath(%q) = %q, and want %q", c.what, c.path, got, c.want)
		}
	}
}

// OpenFolder hands CreateFile a long path by longPath's \\?\ form, so the system opens it where the
// process is not long-path aware, as on a system before build 15063, where os.Open, Read's open in
// v0.25.1, passed the same form. From that build Go's runtime marks the process long-path aware by
// the PEB's IsLongPathAwareProcess bit, and the system then takes a long name with no prefix, so
// this row clears the bit for its span and puts it back before it returns, running alone. The
// control, run first with the bit cleared, is a CreateFile of a file's path of 300 characters or
// more with no prefix, which the system must refuse, so the row is seen to hang on the name the open
// passes; OpenFolder of the same path must then read the file. It is red where OpenFolder passes
// the path as it is, whatever the runner's LongPathsEnabled says.
//
// What it costs when this fails: on a system before build 15063, nowait.Read and update.JSON refuse
// a file at a path of 248 or more UTF-16 units that os.Open, Read's open in v0.25.1, opened.
func TestOpenFolderOpensALongPathWhereTheProcessIsNotLongPathAware(t *testing.T) { //nolint:paralleltest // serial: clears the process's long-path bit, by which every open by name a parallel test made would be judged
	const aware = 0x80 // IsLongPathAwareProcess, in the PEB's BitField
	dir := t.TempDir()
	for len(dir) < 290 {
		dir = filepath.Join(dir, "a-folder-of-a-long-path")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte(`{"n":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	peb := windows.RtlGetCurrentPeb()
	was := peb.BitField
	t.Logf("native: the process is marked long-path aware: %t", was&aware != 0)
	peb.BitField = was &^ aware
	defer func() { peb.BitField = was }()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err == nil {
		_ = windows.CloseHandle(h)
		t.Fatalf("the control: CreateFile of a path of %d characters with no prefix opened it with the long-path bit cleared, so this row cannot see the name OpenFolder passes", len(path))
	}
	t.Logf("native: the control's CreateFile with no prefix is refused: %v", err)
	f, err := winapi.OpenFolder(path)
	if err != nil {
		t.Fatalf("OpenFolder of a path of %d characters, the process not long-path aware: %v, and want the file", len(path), err)
	}
	b, err := io.ReadAll(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil || string(b) != `{"n":1}` {
		t.Errorf("OpenFolder's read of a path of %d characters: %q, %v, and want its bytes", len(path), b, err)
	}
}
