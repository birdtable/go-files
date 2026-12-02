package confine_test

// On Windows the system takes a .. in a relative link target by its spelling, against the link's
// own folder: tree/l -> d\..\x is tree\x whatever d is, tree/updown -> gone\..\x is tree\x, and
// tree/fx -> x\..\sub is tree\sub though x is a file. The system's own look at each path, held
// against the walk's answer, is what proves it here.
const (
	dotDotAfterLink    = "tree/x"
	dotDotAfterMissing = "tree/x"
	dotDotAfterFile    = "tree/sub"
	dotDotBelow        = "x"
)

// dotDotRemakesRemoved is whether a test that removes a folder the walk went up from makes it again
// once its seam is done: not here, where the system takes each .. by its spelling, and may hold a's
// name until the walk lets go of its handle.
const dotDotRemakesRemoved = false
