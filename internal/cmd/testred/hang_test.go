//go:build plantedhang

package main

import (
	"testing"
	"time"
)

// A plant, reverted before the pull request lands, built only under the tag plantedhang that CI's
// go test step is given beside it: a test that sleeps past that step's short -timeout, and a test
// that ends while it sleeps, so that the timeout panic is filed under a test that passed.

func TestPlantedHangSleepsPastTheTimeout(t *testing.T) {
	t.Parallel()
	time.Sleep(time.Hour)
}

func TestPlantedQuickEndsWhileTheHangSleeps(t *testing.T) {
	t.Parallel()
	time.Sleep(5 * time.Second)
	t.Log("ended while the hang sleeps")
}
