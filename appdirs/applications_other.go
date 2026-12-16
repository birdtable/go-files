//go:build !windows

package appdirs

import (
	"errors"
	"fmt"
	"os"
)

// hereApplications is HereApplications on each system but Windows: Applications with the home
// os.UserHomeDir gives and os.Getenv.
func hereApplications() ([]string, error) {
	home, herr := os.UserHomeDir()
	dirs, err := applications(thisKind, home, os.Getenv, known{})
	if herr != nil && errors.Is(err, ErrHome) {
		return nil, fmt.Errorf("%w: %w", err, herr)
	}
	return dirs, err
}
