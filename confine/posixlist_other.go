//go:build unix && !linux

package confine

import "os"

// listed is "": confine reads no NFSv4 or macOS list here, and MkdirGroup's doc says so.
func listed(*os.File, string) (string, error) { return "", nil }
