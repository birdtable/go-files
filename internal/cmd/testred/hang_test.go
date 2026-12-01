package main

import (
	"testing"
	"time"
)

// A plant, reverted before the pull request lands: a test that sleeps past
// the short -timeout the go test step is given beside it, and a test that ends while it sleeps, so
// that the timeout panic is filed under a test that passed.

func TestPlantedHangSleepsPastTheTimeout(t *testing.T) {
	t.Parallel()
	time.Sleep(time.Hour)
}

func TestPlantedQuickEndsWhileTheHangSleeps(t *testing.T) {
	t.Parallel()
	time.Sleep(5 * time.Second)
	t.Log("ended while the hang sleeps")
}
