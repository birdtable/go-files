package main

import (
	"testing"
	"time"
)

// TestPlantedHang is a plant, reverted before the pull request lands. CI's go test step is given a
// short -timeout beside it, through GOFLAGS, and under that alone, with under 5 minutes left to the
// test binary's deadline, its first subtest waits on a signal that never comes, past the deadline,
// and its second passes once the hang has begun, so that the timeout panic is filed under a test
// that passed. Under the tiers' longer -timeout it passes at once.
func TestPlantedHang(t *testing.T) {
	t.Parallel()
	if d, ok := t.Deadline(); !ok || time.Until(d) >= 5*time.Minute {
		return
	}
	begun := make(chan struct{})
	t.Run("outlives the timeout", func(t *testing.T) {
		t.Parallel()
		close(begun)
		<-make(chan struct{})
	})
	t.Run("ends while the hang waits", func(t *testing.T) {
		t.Parallel()
		<-begun
		t.Log("ended while the hang waits")
	})
}
