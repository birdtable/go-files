//go:build windows

package keep

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/fileprint"
)

// What it costs when this fails: a store on Windows, whose stat hands out no owner, no mode bits
// and no file identity, makes a folder or keeps an answer that no check there could trust.
func TestOnWindowsNothingIsKeptAndNothingIsMade(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(t.TempDir(), "not there", "keep")
	s, err := Open(folder)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := os.Lstat(filepath.Dir(folder)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open made %s, or it reads as %v", filepath.Dir(folder), err)
	}
	p := fileprint.Begin(filepath.Join(t.TempDir(), "not there")).Take()
	if !p.Settled() {
		t.Fatal("a print of a path not there is not settled")
	}
	if err := s.Put("key", []byte("value"), p); err != nil {
		t.Errorf("Put is %v, and want no error", err)
	}
	if v, ok := s.Get("key"); ok {
		t.Errorf("Get after Put is %q, a hit", v)
	}
	if _, err := os.Lstat(filepath.Dir(folder)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Put made %s, or it reads as %v", filepath.Dir(folder), err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("Close is %v, and want no error", err)
	}
}
