package fusetest

import (
	"slices"
	"testing"
)

// What it costs when this fails: a word a caller, or a name it was made from, holds reaches the mount
// root makes as an option of its own, as a second fd= or user_id=.
func TestNoWordButTheTwoOptionsReachesTheMount(t *testing.T) {
	t.Parallel()
	for options, want := range map[string][]string{
		"": nil, "allow_other": {"allow_other"}, "default_permissions": {"default_permissions"},
		"allow_other,default_permissions": {"allow_other", "default_permissions"},
	} {
		if got, err := optionsOf(options); err != nil || !slices.Equal(got, want) {
			t.Errorf("optionsOf(%q) = %q, %v, and want %q", options, got, err, want)
		}
	}
	for _, options := range []string{",", "allow_other,", "allow_other,allow_other", "allow_other, default_permissions", "suid", "allow_other,user_id=1000", "ALLOW_OTHER"} {
		if got, err := optionsOf(options); err == nil {
			t.Errorf("optionsOf(%q) = %q, and want it refused", options, got)
		}
	}
}

// What it costs when this fails: sudo is asked on a person's machine, where CI is empty or says no.
func TestCIThatIsEmptyOrSaysNoIsNotCI(t *testing.T) {
	t.Parallel()
	for ci, want := range map[string]bool{
		"": false, "0": false, "f": false, "F": false, "false": false, "False": false, "FALSE": false,
		"n": false, "N": false, "no": false, "No": false, "NO": false, "off": false, "Off": false, "OFF": false,
		"true": true, "1": true, "yes": true, "on": true, "woodpecker": true,
	} {
		if got := underCI(ci); got != want {
			t.Errorf("underCI(%q) = %v, and want %v", ci, got, want)
		}
	}
}
