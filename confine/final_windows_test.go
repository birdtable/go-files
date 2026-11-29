package confine

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// finalFoldersOnly is whether Final answers only a folder here, and refuses a file: Windows answers a file, one with a second name by the name it was opened by.
const finalFoldersOnly = false

// finalLinkRaceCalls is how many times the link, look and unlink race test calls Final. Each call
// and each turn of the race costs more here than on Linux or macOS, most under -race, and at
// finalRaceCalls the test ran confine past its 600 s package timeout on windows-latest
// (https://github.com/birdtable/go-files/actions/runs/46212353209). A quarter of it fits with
// room: on windows-latest under -race, "50000 calls under a race that ran 17822 times, in 1m27s"
// (https://github.com/birdtable/go-files/actions/runs/46223901817).
const finalLinkRaceCalls = finalRaceCalls / 4

// finalShortName is path's 8.3 short name, or path itself where the volume makes none.
func finalShortName(t *testing.T, path string) string {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetShortPathName(p, &buf[0], uint32(len(buf)))
	if err != nil {
		t.Fatal(err)
	}
	return windows.UTF16ToString(buf[:n])
}

func TestOnWindowsFinalAnswersTheLongStoredNameForAShortNameAndACase(t *testing.T) {
	t.Parallel()
	raw := t.TempDir()
	tmp := finalOK(t, raw)
	if strings.HasPrefix(tmp, `\\?\`) {
		t.Errorf("Final of the temp folder kept the \\\\?\\ prefix: %q", tmp)
	}
	want := filepath.Join(tmp, "A Long Mixed Case Folder")
	if err := os.Mkdir(want, 0o700); err != nil {
		t.Fatal(err)
	}
	short := finalShortName(t, want)
	if short == want {
		t.Fatalf("the temp folder's volume makes no 8.3 short name for %s, so no short name is tried", want)
	}
	for _, path := range []string{short, strings.ToUpper(want), strings.ToLower(short), filepath.Join(raw, "a long mixed case folder"), filepath.Join(finalShortName(t, raw), filepath.Base(short))} {
		if got := finalOK(t, path); got != want {
			t.Errorf("Final(%q) = %q, and want the long stored name %q", path, got, want)
		}
	}
}

func TestOnWindowsFinalKeepsThePrefixWhereTheNameReadsOtherwiseWithout(t *testing.T) {
	t.Parallel()
	tmp := finalTemp(t)
	dotted := `\\?\` + filepath.Join(tmp, "dotted.")
	if err := os.Mkdir(dotted, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := finalOK(t, dotted); got != dotted {
		t.Errorf("Final of a folder whose name ends in a dot = %q, and want %q, with the prefix", got, dotted)
	}
	long := tmp
	for len(long) < maxPath {
		long = filepath.Join(long, strings.Repeat("x", 40))
	}
	if err := os.MkdirAll(long, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, want := finalOK(t, `\\?\`+long), `\\?\`+long; got != want {
		t.Errorf("Final of a folder %d long = %q, and want %q, with the prefix", len(long), got, want)
	}
}

// What it costs when this fails: one folder reached by its drive, C:\a, and by a share that
// reaches it, \\localhost\C$\a, answers two names, so a journal, a cache or a lock name keyed by
// Final's answer is two keys for one folder, and two holders each hold the one lock.
func TestOnWindowsFinalRefusesAFolderReachedByAShare(t *testing.T) {
	t.Parallel()
	tmp := finalTemp(t)
	file := filepath.Join(tmp, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	vol := filepath.VolumeName(tmp)
	if len(vol) != 2 {
		t.Fatalf("the control: the temp folder %s is on no drive letter, so no administrative share reaches it and this test shows nothing", tmp)
	}
	share := `\\localhost\` + vol[:1] + `$` + tmp[2:]
	if _, err := os.Stat(share); err != nil {
		t.Fatalf("the control: the temp folder by the share %s: %v, so this test shows nothing", share, err)
	}
	for _, p := range []string{share, filepath.Join(share, "file"), `\\127.0.0.1\` + share[len(`\\localhost\`):]} {
		got, err := Final(p)
		if pe, ok := errors.AsType[*fs.PathError](err); !ok || pe.Path != p || !errors.Is(err, errors.ErrUnsupported) || got != "" {
			t.Errorf("Final of %s, on a share = %q, %v, and want an *fs.PathError naming it, matching errors.ErrUnsupported", p, got, err)
		}
	}
	if got := finalOK(t, file); got != file {
		t.Errorf("the control: Final of %s by its drive = %q, and want its own name", file, got)
	}
}
