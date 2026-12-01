package treesum

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// sparse marks f sparse, as NTFS allocates every byte up to a file's length unless it is.
func sparse(t *testing.T, f *os.File) {
	t.Helper()
	var n uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &n, nil); err != nil {
		t.Fatalf("FSCTL_SET_SPARSE: %v", err)
	}
}
