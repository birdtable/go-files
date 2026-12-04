package confine

import (
	"path/filepath"
	"testing"
)

// ownerOnlyFolders fails t unless each of folders, below dir, has the owner-only list Mkdir makes a
// folder with.
func ownerOnlyFolders(t *testing.T, dir string, folders []string) {
	t.Helper()
	for _, f := range folders {
		ownerOnlyFolder(t, filepath.Join(dir, f))
	}
}
