//go:build linux || darwin || freebsd || windows

package confine

import (
	"fmt"
	"io/fs"
)

// The steps of LinkName a test runs something at: the target looked at; the target held and at's
// folder open, just before the name is made; the name made, and not looked at yet; and that look
// done, and not finding the file held. The last two are not reached on Windows.
const (
	stepTarget = "target"
	stepName   = "name"
	stepLinked = "made"
	stepOther  = "other"
)

// plainTarget refuses what is at a target unless it is a regular file.
func plainTarget(info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("the target is not a regular file, and only one is given a second name: %w", fs.ErrInvalid)
	}
	return nil
}
