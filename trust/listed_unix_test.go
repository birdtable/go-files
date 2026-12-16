//go:build linux || darwin

package trust

import (
	"os"
	"path/filepath"
	"testing"
)

// listedIs fails the test unless Listed of path, opened to read, is want.
func listedIs(t *testing.T, path string, want bool, what string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, err := Listed(f); err != nil || got != want {
		t.Errorf("%s: Listed is %v, %v, and want %v, nil", what, got, err, want)
	}
}

// What it costs when this fails: a file or folder whose access list lets another account write it,
// though its owner and mode read as this account's alone, is answered as carrying none, and a
// caller that trusts owner and mode reads what that account wrote.
func TestListedAnswersWhetherAFileOrFolderCarriesAnAccessList(t *testing.T) {
	t.Parallel()
	dir := listedDir(t)
	file, sub, above := filepath.Join(dir, "file"), filepath.Join(dir, "sub"), filepath.Join(dir, "above")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{sub, above} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	listedIs(t, file, false, "a file with no list")
	listedIs(t, sub, false, "a folder with no list")
	grant(t, file, false)
	listedIs(t, file, true, "a file given a list")
	grant(t, sub, false)
	listedIs(t, sub, true, "a folder given a list")
	grant(t, above, true)
	made := filepath.Join(above, "made")
	if err := os.Mkdir(made, 0o700); err != nil {
		t.Fatal(err)
	}
	listedIs(t, made, true, "a folder made in one whose list it inherits")
}
