package nowait_test

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/birdtable/go-files/nowait"
)

// Read on Windows reads a file at a path of 300 characters or more, as os.Open, its open in
// v0.25.1, reads one: its open passes a long path by the \\?\ form. The row logs the runner's
// LongPathsEnabled, as a runner where it is 1 opens a long path with no prefix, and
// TestLongPathGivesALongNameTheExtendedFormAsOsDoes in internal/winapi holds the prefix whatever it
// says.
//
// What it costs when this fails: a program whose state file sits deep in a folder tree, as a
// package cache or a checkout puts one, has it refused by Read and by update.JSON, which read it in
// v0.25.1.
func TestReadReadsAFileAtAPathOf300Characters(t *testing.T) {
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
	dir := t.TempDir()
	for len(dir) < 290 {
		dir = filepath.Join(dir, "a-folder-of-a-long-path")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	if len(path) < 300 {
		t.Fatalf("the path is %d characters, and the row wants 300 or more", len(path))
	}
	if err := os.WriteFile(path, []byte(`{"n":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := nowait.Read(path, 1<<20)
	if err != nil || string(b) != `{"n":1}` {
		t.Errorf("Read of a path of %d characters: %q, %v, and want its bytes", len(path), b, err)
	}
}
