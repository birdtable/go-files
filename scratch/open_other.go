//go:build !windows

package scratch

import "os"

// removesOpen says the system removes a file a process has open, as a lock's holder has its file.
const removesOpen = true

// deniedGone is false: a name removed here is gone at once, however it is held.
func deniedGone(*os.Root, string, error) bool { return false }

// pause is nothing: a file another process has open is opened here all the same.
func pause(error, int) {}
