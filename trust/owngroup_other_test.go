//go:build !linux

package trust

import "testing"

// What it costs when this fails: on macOS, Windows or a BSD a program is handed staff, which every
// account shares, or a group no name has, as the account's own, and lets it write what it runs.
func TestOwnGroupIsNoneOffLinux(t *testing.T) {
	t.Parallel()
	if gid, ok, err := OwnGroup(); gid != 0 || ok || err != nil {
		t.Errorf("OwnGroup: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
}
