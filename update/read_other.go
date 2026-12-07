//go:build !windows

package update

import (
	"math"

	"github.com/birdtable/go-files/nowait"
)

// readFile is nowait.Read of path, uncapped.
func readFile(path string) ([]byte, error) { return nowait.Read(path, math.MaxInt64) }
