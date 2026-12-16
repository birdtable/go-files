//go:build !windows

package appdirs_test

import (
	"runtime"
	"slices"
	"testing"

	"github.com/birdtable/go-files/appdirs"
)

// HereApplications is Applications on the system it runs on, with this account's home and
// environment: the test points the home and XDG's variables at folders of its own, so a
// HereApplications that read another home or no environment would differ.
func TestHereApplicationsIsApplicationsOnTheSystemItIsBuiltFor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home) // serial: the process environment, which HereApplications reads
	t.Setenv("XDG_DATA_HOME", home+"/data")
	t.Setenv("XDG_DATA_DIRS", home+"/one:"+home+"/two")
	got, err := appdirs.HereApplications()
	want, werr := appdirs.Applications(runtime.GOOS, home, func(k string) string {
		return map[string]string{"XDG_DATA_HOME": home + "/data", "XDG_DATA_DIRS": home + "/one:" + home + "/two"}[k]
	})
	if err != nil || werr != nil || !slices.Equal(got, want) {
		t.Fatalf("HereApplications: %q, %v; Applications: %q, %v", got, err, want, werr)
	}
	if runtime.GOOS == "darwin" && got[0] != home+"/Applications" || runtime.GOOS == "linux" && got[1] != home+"/one/applications" {
		t.Errorf("HereApplications on %s: %q, which is not the test's home or variables", runtime.GOOS, got)
	}
}
