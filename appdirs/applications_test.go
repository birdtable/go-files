package appdirs_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/go-files/appdirs"
)

func TestApplicationsGivesEachSystemsFolders(t *testing.T) {
	t.Parallel()
	usr := []string{"/usr/local/share/applications", "/usr/share/applications"}
	cases := []struct {
		what, goos, home string
		env              map[string]string
		want             []string
	}{
		{"linux, nothing set: the spec's defaults", "linux", "/home/u", nil,
			append([]string{"/home/u/.local/share/applications"}, usr...)},
		{"linux, XDG_DATA_HOME and XDG_DATA_DIRS", "linux", "/home/u", map[string]string{"XDG_DATA_HOME": "/d/home", "XDG_DATA_DIRS": "/d/one:/d/two/"},
			[]string{"/d/home/applications", "/d/one/applications", "/d/two/applications"}},
		{"linux, XDG_DATA_DIRS empty: the defaults", "linux", "/home/u", map[string]string{"XDG_DATA_DIRS": ""},
			append([]string{"/home/u/.local/share/applications"}, usr...)},
		{"linux, XDG_DATA_DIRS's relative and empty entries ignored", "linux", "/home/u", map[string]string{"XDG_DATA_DIRS": "share::./x:/opt/share:rel/y"},
			[]string{"/home/u/.local/share/applications", "/opt/share/applications"}},
		{"linux, XDG_DATA_DIRS of relative entries alone: the defaults", "linux", "/home/u", map[string]string{"XDG_DATA_DIRS": "share:rel"},
			append([]string{"/home/u/.local/share/applications"}, usr...)},
		{"linux, a relative XDG_DATA_HOME read as unset", "linux", "/home/u", map[string]string{"XDG_DATA_HOME": "data"},
			append([]string{"/home/u/.local/share/applications"}, usr...)},
		{"linux, a folder named twice given once, at its first place", "linux", "/home/u", map[string]string{"XDG_DATA_HOME": "/usr/share", "XDG_DATA_DIRS": "/usr/share:/opt/s:/opt/s/"},
			[]string{"/usr/share/applications", "/opt/s/applications"}},
		{"freebsd", "freebsd", "/home/u", nil, append([]string{"/home/u/.local/share/applications"}, usr...)},
		{"darwin", "darwin", "/Users/u", nil, []string{"/Users/u/Applications", "/Applications", "/System/Applications"}},
		{"darwin reads no variable", "darwin", "/Users/u", map[string]string{"XDG_DATA_HOME": "/d", "XDG_DATA_DIRS": "/d"},
			[]string{"/Users/u/Applications", "/Applications", "/System/Applications"}},
		{"windows, nothing set", "windows", `C:\Users\u`, nil, []string{`C:\Users\u\AppData\Local\Programs`, `C:\Program Files`}},
		{"windows, each variable", "windows", `C:\Users\u`, map[string]string{"LOCALAPPDATA": `D:\Local`, "ProgramFiles": `D:\PF`, "ProgramW6432": `E:\PF64`, "ProgramFiles(x86)": `D:\PF86`},
			[]string{`D:\Local\Programs`, `E:\PF64`, `D:\PF86`}},
		{"windows, ProgramFiles without ProgramW6432", "windows", `C:\Users\u`, map[string]string{"ProgramFiles": `D:\PF`},
			[]string{`C:\Users\u\AppData\Local\Programs`, `D:\PF`}},
		{"windows, a share or a relative path in Program Files' variables read as unset", "windows", `C:\Users\u`, map[string]string{"ProgramFiles": `\\host\share`, "ProgramW6432": `PF`, "ProgramFiles(x86)": `//host/share`},
			[]string{`C:\Users\u\AppData\Local\Programs`, `C:\Program Files`}},
		{"windows, a folder named twice given once, in any case", "windows", `C:\Users\u`, map[string]string{"ProgramFiles": `C:\program files`, "ProgramFiles(x86)": `C:\PROGRAM FILES`},
			[]string{`C:\Users\u\AppData\Local\Programs`, `C:\program files`}},
	}
	for _, c := range cases {
		got, err := appdirs.Applications(c.goos, c.home, vars(c.env))
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v, want %q", c.what, got, err, c.want)
		}
	}
}

func TestApplicationsRefusesABadHomeAndAnUnknownSystem(t *testing.T) {
	t.Parallel()
	for goos, homes := range map[string][]string{
		"linux":   {"", "home/u", `C:\Users\u`},
		"darwin":  {"", "Users/u"},
		"windows": {"", "/home/u", `Users\u`, `C:Users\u`, `C:\Users\..\u`},
	} {
		for _, h := range homes {
			if got, err := appdirs.Applications(goos, h, nil); !errors.Is(err, appdirs.ErrHome) || got != nil {
				t.Errorf("%s, home %q: %q, %v, want ErrHome and no folders", goos, h, got, err)
			}
		}
	}
	for _, g := range []string{"", "plan9", "js", "Linux", "macos"} {
		if got, err := appdirs.Applications(g, "/home/u", nil); !errors.Is(err, appdirs.ErrSystem) || got != nil {
			t.Errorf("system %q: %q, %v, want ErrSystem and no folders", g, got, err)
		}
	}
}
