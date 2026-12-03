//go:build !windows

package journal

import "github.com/birdtable/go-files/write"

// putMode is the mode a file is put back with: the permission bits kept.
func putMode(f *file) []write.Option { return []write.Option{write.Mode(f.mode)} }
