package journal

import "github.com/birdtable/go-files/write"

// putMode is the mode a file is put back with: a file on Windows has a list and no mode, so it is
// write's private list, or Shared where the run's last operation on it was Shared.
func putMode(f *file) []write.Option {
	if f.shared {
		return []write.Option{write.Shared()}
	}
	return nil
}
