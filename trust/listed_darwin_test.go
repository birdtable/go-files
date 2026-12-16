package trust

import (
	"os/exec"
	"testing"
)

// listedDir is a folder of the test's: every macOS volume a test's folder is on takes a list.
func listedDir(t *testing.T) string { t.Helper(); return t.TempDir() }

// grant gives path an entry that lets everyone read and write it, by chmod +a, which leaves its
// mode as it was; with inherit, an entry that what is made in it inherits.
func grant(t *testing.T, path string, inherit bool) {
	t.Helper()
	ace := "everyone allow read,write,append"
	if inherit {
		ace = "everyone allow list,add_file,search,add_subdirectory,delete_child,file_inherit,directory_inherit"
	}
	if out, err := exec.CommandContext(t.Context(), "/bin/chmod", "+a", ace, path).CombinedOutput(); err != nil { //nolint:gosec // G204: /bin/chmod with this test's entry and its own path
		t.Fatalf("chmod +a %q %s: %v: %s", ace, path, err, out)
	}
}
