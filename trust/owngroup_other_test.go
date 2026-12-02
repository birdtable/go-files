//go:build !linux

package trust

import (
	"context"
	"testing"
	"time"
)

// What it costs when this fails: on macOS, Windows or a BSD a program is handed staff, which every
// account shares, or a group no name has, as the account's own, and lets it write what it runs.
func TestOwnGroupIsNoneOffLinux(t *testing.T) {
	t.Parallel()
	if gid, ok, err := OwnGroup(); gid != 0 || ok || err != nil {
		t.Errorf("OwnGroup: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
}

// What it costs when this fails: on macOS, Windows or a BSD a program given a deadline is handed
// staff, or a group no name has, as the account's own, and lets it write what it runs.
func TestOwnGroupContextIsNoneOffLinux(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if gid, ok, err := OwnGroupContext(ctx); gid != 0 || ok || err != nil {
		t.Errorf("OwnGroupContext with a deadline: %d, %t, %v, and want 0, false, nil", gid, ok, err)
	}
}
