//go:build !darwin

package childtest

// serves is none: only macOS attaches disk images with a diskimages-helper, so no process serves
// a disk, and the check spares none.
func serves(int) ([]string, error) { return nil, nil }
