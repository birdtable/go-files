//go:build unix

package sockettest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Dir is a folder of the test's own, removed at its end, for a socket whose name is the folder
// and then tail. A socket's name is held to sun_path, 104 bytes with its NUL on macOS and the BSDs
// and 108 on Linux, which a long TMPDIR runs past, so the folder is below os.TempDir() where the
// name fits there. Only where it does not is the system's /tmp resolved, and the folder made below
// it. Where neither fits, the test fails, saying the lengths it measured.
func Dir(t testing.TB, prefix, tail string) string {
	t.Helper()
	return dir(t, prefix, tail, os.TempDir(), func() (string, error) { return filepath.EvalSymlinks("/tmp") })
}

// dir is Dir with the temp folder, temp, and the way to the system's /tmp, tmp, given: tmp is
// called only once a folder below temp is too long.
func dir(t testing.TB, prefix, tail, temp string, tmp func() (string, error)) string {
	t.Helper()
	room := len(syscall.RawSockaddrUnix{}.Path) - 1
	var said []string
	for under, last := temp, false; ; last = true {
		d, err := os.MkdirTemp(under, prefix)
		if err != nil {
			t.Fatal(err)
			return ""
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(d); err != nil {
				t.Errorf("the socket's folder was not removed: %v", err)
			}
		})
		n := len(d) + len(tail)
		if n <= room {
			return d
		}
		said = append(said, fmt.Sprintf("%s%s is %d bytes", d, tail, n))
		if last {
			break
		}
		if under, err = tmp(); err != nil {
			t.Fatalf("%s; and the system's /tmp: %v", strings.Join(said, "; "), err)
			return ""
		}
	}
	t.Fatalf("no folder fits a socket's name in its %d bytes: %s", room, strings.Join(said, "; "))
	return ""
}
