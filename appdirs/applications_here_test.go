//go:build !windows

package appdirs

import (
	"slices"
	"testing"
)

// HereApplications is Applications on the system its build files give, with this account's home
// and environment: the test points the home and XDG's variables at folders of its own, so a
// HereApplications that read another home or no environment would differ.
func TestHereApplicationsIsApplicationsOnTheSystemItIsBuiltFor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home) // serial: the process environment, which HereApplications reads
	env := map[string]string{"XDG_DATA_HOME": home + "/data", "XDG_DATA_DIRS": home + "/one:" + home + "/two"}
	for k, v := range env {
		t.Setenv(k, v)
	}
	got, err := HereApplications()
	want, werr := applications(thisKind, home, func(k string) string { return env[k] }, known{})
	if err != nil || werr != nil || !slices.Equal(got, want) {
		t.Fatalf("HereApplications: %q, %v; Applications: %q, %v", got, err, want, werr)
	}
	if thisKind == darwinKind && got[0] != home+"/Applications" || thisKind == xdgKind && got[1] != home+"/one/applications" {
		t.Errorf("HereApplications in kind %d: %q, which is not the test's home or variables", thisKind, got)
	}
}
