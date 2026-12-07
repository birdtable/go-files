package nowait

import (
	"os"

	"github.com/birdtable/go-files/internal/winapi"
)

// openRead opens name for Read by winapi.OpenFolder, not by Open: CreateFile asking for
// identification alone, SECURITY_SQOS_PRESENT with SECURITY_IDENTIFICATION, read-only, sharing
// read, write and delete, a link at any component followed, so a pipe's server it reaches may learn
// who the caller is and act as it in nothing. A name Open refuses is refused as Open refuses it.
func openRead(name string) (*os.File, error) {
	if err := clean(name); err != nil {
		return nil, err
	}
	return winapi.OpenFolder(name)
}
