package winapi_test

import (
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/birdtable/go-files/internal/winapi"
)

// longPath, the name OpenFolder hands CreateFile, gives a path of 248 UTF-16 units or more, full,
// the \\?\ form, as os gives one it opens where long paths are off: a drive's path takes \\?\, its
// full form read as GetFullPathName reads it, slashes and .. resolved; a share's \\host\share\...
// takes \\?\UNC\; and a short path, one already in the \\?\ form and a device's \\.\ are as they
// are. The answers are the same whatever the runner's LongPathsEnabled says, so this row is red
// on an open that drops the prefix on any runner; it logs the setting, under which
// nowait's TestReadReadsAFileAtAPathOf300Characters ran.
//
// What it costs when this fails: nowait.Read, and update.JSON through it, refuse a file at a path
// of 260 or more characters that os.Open, Read's open in v0.25.1, opens where long paths are off;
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
