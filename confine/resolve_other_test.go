//go:build !windows

package confine_test

// On Linux, macOS and the other Unix systems the kernel takes a .. in a link's target from the
// folder the walk reached: tree/l -> d/../x, d a link to out/sub, is out/x, outside tree; a ..
// after a missing name cannot be walked, and tree/fx -> x/../sub, x a file, is ENOTDIR at x.
const (
	dotDotAfterLink    = "out/x"
	dotDotAfterMissing = ""
	dotDotAfterFile    = ""
	dotDotBelow        = ""
)

// dotDotRemakesRemoved is whether a test that removes a folder the walk went up from makes it again
// once its seam is done: here the system's own look at p/a/x/../../b goes through a and a/x, and
// with none it would refuse the walk's answer as changed.
const dotDotRemakesRemoved = true
