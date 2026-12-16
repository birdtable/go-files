package appdirs_test

import (
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/birdtable/go-files/appdirs"
)

// On Windows HereApplications answers the system's known folders, not the variables: the test
// points every variable it could read at folders that are not them, and the answer is still the
// known folders, the native Program Files and the 32-bit one among them.
//
// What it costs when this fails: a program that looks for an installed program in the folders a
// variable names, where the system moved Program Files, says a program installed there is not.
func TestHereApplicationsAsksTheSystemNotTheVariables(t *testing.T) {
	ask := func(id *windows.KNOWNFOLDERID) string {
		p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
		if err != nil {
			t.Fatalf("KnownFolderPath: %v", err)
		}
		return p
	}
	want := []string{ask(windows.FOLDERID_UserProgramFiles), ask(windows.FOLDERID_ProgramFilesX64), ask(windows.FOLDERID_ProgramFilesX86)}
	t.Setenv("LOCALAPPDATA", `C:\not-LOCALAPPDATA`) // serial: the process environment, which HereApplications may read
	for _, k := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		t.Setenv(k, `C:\not-`+k)
	}
	got, err := appdirs.HereApplications()
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("HereApplications: %q, %v, want the known folders %q", got, err, want)
	}
}
