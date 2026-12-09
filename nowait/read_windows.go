package nowait

import (
	"os"

	"github.com/birdtable/go-files/internal/winapi"
)

// openRead opens name for Read by winapi.OpenFolder, not by Open: CreateFile asking for
// identification alone, SECURITY_SQOS_PRESENT with SECURITY_IDENTIFICATION, read-only, sharing
// read, write and delete, a link at any component followed, so a pipe's server it reaches may learn
// who the caller is and act as it in nothing. A name Open refuses is refused as Open refuses it.
// Read's flag, read-only with noTerminal, which is nothing here, is the open's own.
func openRead(name string, _ int) (*os.File, error) {
	if err := clean(name); err != nil {
		return nil, err
	}
	return winapi.OpenFolder(name) //nolint:wrapcheck // go.errors.2: OpenFolder's error is os.Open's own *fs.PathError, op "open" and the name, which Read hands on as it hands on Open's on Unix
}
