package main

import (
	"testing"
	"time"
)

// A plant, reverted before the pull request lands. CI's go test step is given a short -timeout
// beside it, through GOFLAGS, and under that alone, with under 5 minutes left to the test binary's
// deadline, TestPlantedHangOutlivesTheTimeout waits on a signal that never comes, past the
// deadline, and TestPlantedQuickEndsWhileTheHangWaits passes once the hang has begun, so that the
// timeout panic is filed under a test that passed. Under the tiers' longer -timeout both pass at
// once.

// hangBegun is closed when the hang has begun.
var hangBegun = make(chan struct{})

// planted says whether the binary's deadline is under 5 minutes away: CI's short -timeout.
func planted(t *testing.T) bool {
	t.Helper()
	d, ok := t.Deadline()
	return ok && time.Until(d) < 5*time.Minute
}

func TestPlantedHangOutlivesTheTimeout(t *testing.T) {
	t.Parallel()
	if !planted(t) {
		return
	}
	close(hangBegun)
	<-make(chan struct{})
}

func TestPlantedQuickEndsWhileTheHangWaits(t *testing.T) {
	t.Parallel()
	if !planted(t) {
		return
	}
	<-hangBegun
	t.Log("ended while the hang waits")
}
