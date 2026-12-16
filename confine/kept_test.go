package confine

import (
	"testing"

	"github.com/birdtable/go-files/internal/imagetest"
)

// The TestMain keeps GO_FILES_HELD and GITHUB_ACTIONS: a test binary started with both set runs
// its tests with both, as CI's macOS jobs start it, so a disk image storagekitd alone holds past
// its cleanup is excused on a hosted runner, its line written for the job log, and its helper
// spared by that line.
//
// What it costs when this fails: testkit.Main clears both before the tests, so every such hold
// on a hosted runner fails the job, as go-files' daily run 49787054821 did, though the 14:10Z
// ruling excused it; or its line is written nowhere, and nobody can count the holds.
func TestTheTestMainKeepsTheHeldFileAndTheHostedRunnersVariable(t *testing.T) {
	t.Parallel()
	imagetest.Kept(t)
}
