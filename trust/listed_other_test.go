//go:build !linux && !darwin

package trust

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// What it costs when this fails: where no access list is read, a file is answered as carrying
// none, and a caller trusts its owner and mode alone.
func TestListedIsUnsupportedWhereNoListIsRead(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, err := Listed(f); got || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Listed is %v, %v, and want false, errors.ErrUnsupported", got, err)
	}
}
