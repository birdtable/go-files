//go:build !linux && !darwin && !windows

package childtest

import "errors"

// enclose does nothing: this system's processes are not read.
func enclose() error { return nil }

// runLeft is leftover, which is errNoScan here, without its error: the run is not checked.
func runLeft(match func(string) bool) (left, spare []string, err error) {
	left, spare, err = leftover(match)
	if errors.Is(err, errNoScan) {
		return nil, nil, nil
	}
	return left, spare, err
}

// kill is errNoScan: no process is found to kill.
func kill(int) error { return errNoScan }
