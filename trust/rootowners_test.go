package trust

import (
	"errors"
	"runtime"
	"slices"
	"testing"
)

// What it costs when this fails: a caller that judges an owner by RootOwners trusts as root an
// account the walk refuses, or refuses one the walk passes, and its answer and trust's part.
func TestRootOwnersAreTheOwnersTheWalkTrustsAsRoot(t *testing.T) {
	t.Parallel()
	want := []string{rootID}
	if runtime.GOOS == "windows" {
		want = []string{"S-1-5-32-544", "S-1-5-18", installer}
	}
	got := RootOwners()
	if !slices.Equal(got, want) {
		t.Errorf("RootOwners on %s answers %q, and want %q", runtime.GOOS, got, want)
	}
	if h := local(); !slices.Equal(h.root, got) {
		t.Errorf("the walk's host on %s trusts %q as root, and RootOwners answers %q", runtime.GOOS, h.root, got)
	}
	for _, owner := range got {
		d := disk(map[string]node{at("p"): file(owner, 0o644)})
		d.nodes[top()] = dir(owner, 0o755)
		h := d.host(meID)
		h.root = RootOwners()
		_, err := walk(at("p"), File, Who{RootOnly: true}, h)
		wantRefused(t, "a file and its folder of "+owner+"'s, root alone trusted", err, refusal{})
	}
	d := disk(map[string]node{at("p"): file(otherID, 0o644)})
	d.nodes[top()] = dir(got[0], 0o755)
	h := d.host(meID)
	h.root = RootOwners()
	if _, err := walk(at("p"), File, Who{RootOnly: true}, h); !errors.Is(err, ErrNotOwners) {
		t.Errorf("a file of %s's, which RootOwners does not name, in a folder of %s's: %v, and want ErrNotOwners", otherID, got[0], err)
	}
}

// What it costs when this fails: a caller that writes another account over one of the list
// RootOwners gave it has trust trust that account as root in every walk after.
func TestAChangeToRootOwnersAnswerChangesNoneOfTrusts(t *testing.T) {
	t.Parallel()
	want := RootOwners()
	got := RootOwners()
	got[0] = otherID
	if again := RootOwners(); !slices.Equal(again, want) {
		t.Errorf("RootOwners answers %q after a caller changed an answer it gave, and want %q", again, want)
	}
	if h := local(); !slices.Equal(h.root, want) {
		t.Errorf("the walk's host trusts %q as root after a caller changed RootOwners' answer, and want %q", h.root, want)
	}
}
