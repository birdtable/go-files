package scratch

import (
	"errors"
	"os"
	"syscall" //nolint:depguard // arch.ports.24: go-files is a library that names what a system differs in; for ERROR_SHARING_VIOLATION
	"time"

	"github.com/birdtable/go-files/internal/winapi"
)

// removesOpen says the system removes a file a process has open: Windows refuses it for a lock file
// its holder has open.
const removesOpen = false

// deniedGone is whether err, from a look at name in root, is the denial of a name another process
// removed and still has open, or that is gone since (winapi.DeniedGone).
func deniedGone(root *os.Root, name string, err error) bool {
	return winapi.DeniedGone(root, name, err)
}

// pause waits after the take numbered try, from 0, failed with err: where another process has the
// lock file open and shares it with no lock's open, as one does that is about to remove it, 5 ms
// and twice as long up to 320 ms, 635 in all. Any other failure waits for nothing.
func pause(err error, try int) {
	const errSharing = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	if wait := 5 * time.Millisecond << try; errors.Is(err, errSharing) && wait <= 320*time.Millisecond {
		<-time.After(wait)
	}
}
