package keep

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
)

// grant gives path an access list that lets another account read and write it, by setfacl, with a
// mask of nothing, so its mode reads as before; with inherit, a default list that what is made in it
// takes.
func grant(t *testing.T, path string, inherit bool) {
	t.Helper()
	other := "u:" + strconv.Itoa(os.Geteuid()+1) + ":rwx" //nolint:forbidigo // arch.ports.24: the row names an account other than the one that runs it
	args := []string{"-n", "-m", other + ",m::---", path}
	if inherit {
		args = []string{"-d", "-m", other, path}
	}
	if out, err := exec.CommandContext(t.Context(), "setfacl", args...).CombinedOutput(); err != nil { //nolint:gosec // G204: setfacl with this test's entry and its own path
		t.Fatalf("setfacl %q: %v: %s", args, err, out)
	}
}
