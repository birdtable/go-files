//go:build unix || windows

package appdirs

import (
	"errors"
	"testing"
)

// What it costs when this fails: a program's name with a separator or .. in it makes ShortTemp's
// folder somewhere else in the temp folder.
func TestShortTempRefusesANameThatIsNoPlainFolderName(t *testing.T) {
	t.Parallel()
	for _, app := range []string{"", ".", "..", "a/b"} {
		if got, err := ShortTemp(app, 0); !errors.Is(err, ErrApp) {
			t.Errorf("ShortTemp(%q) = %q, %v, want ErrApp", app, got, err)
		}
	}
}
