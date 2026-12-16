package trust

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// listedFile is Listed on macOS: the extended list listOf reads by f.Name(), read again while the
// name names another file than f.
func listedFile(f *os.File) (bool, error) {
	for range tries {
		info, err := f.Stat()
		if err != nil {
			return false, fmt.Errorf("trust: reading the list of %s: %w", f.Name(), err)
		}
		n, err := listOf(node{}, f.Name(), info)
		switch {
		case errors.Is(err, errMoved), errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return false, err
		case n.macUnread != "":
			return false, fmt.Errorf("%s may hold an access list that is not read here: %s: %w", f.Name(), n.macUnread, errors.ErrUnsupported)
		}
		return len(n.mac) > 0, nil
	}
	return false, replaced(f.Name())
}
