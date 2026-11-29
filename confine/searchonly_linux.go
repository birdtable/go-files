package confine

import "golang.org/x/sys/unix"

// searchOnly is O_PATH: a folder the walk holds is opened to look and open beneath it, which needs
// no right to read it.
const searchOnly = unix.O_PATH
