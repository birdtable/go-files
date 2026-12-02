//go:build unix && !linux && !darwin && !freebsd

package confine

// searchOnly is 0, O_RDONLY: this system has no flag x/sys names to open a folder for search alone,
// so a folder the walk holds is opened to read, and one the caller may not read is refused with
// the system's error.
const searchOnly = 0
