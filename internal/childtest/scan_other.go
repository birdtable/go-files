//go:build !linux && !darwin

package childtest

// scan is errNoScan: this system keeps no environment one process reads of another's.
func scan(func(string) bool) (look, error) {
	return look{}, errNoScan
}
