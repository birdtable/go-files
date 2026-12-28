// Package fusetest mounts a real FUSE file system for a test, on Linux, as root in a mount namespace of
// its own: it is trusttest.FUSERun, and trust's live test, which can't import trusttest, calls Run
// itself. It imports neither, and it is the tests' helpers' alone.
//
// Four things hold it to that. Root is got by sudo -n alone, at a fixed path, and only where the test
// binary started under CI; elsewhere sudo is never started. The run as root is this test binary, the
// calling test alone, with a short fixed environment, never the caller's; its temp folder and its home
// are on a tmpfs of its own, and what the caller's code writes elsewhere, as by a relative path, root
// writes there. It mounts only where its mount namespace is not the one of the process that started it.
// And each mount, and that run, has a limit past which it is ended, by root, since an account can't end
// root's process.
package fusetest

import (
	"fmt"
	"slices"
	"strings"
)

// who is the helper a message names.
const who = "trusttest.FUSERun"

// optionsOf is the mount options options names, or an error for a word that is neither of the two, one
// said twice, or an empty one between commas. No word but these two reaches the mount.
func optionsOf(options string) ([]string, error) {
	if options == "" {
		return nil, nil
	}
	words := strings.Split(options, ",")
	for i, w := range words {
		if w != "allow_other" && w != "default_permissions" || slices.Contains(words[:i], w) {
			return nil, fmt.Errorf("the options %q are not allow_other, default_permissions, both, or none", options)
		}
	}
	return words, nil
}

// underCI is whether ci, the value of the variable CI, says a run is CI's: any value but none and one
// that says no, which FUSERun's doc names, in any case, so a person who turns CI off is never taken for
// a runner whose account may use sudo.
func underCI(ci string) bool {
	return !slices.Contains([]string{"", "0", "f", "false", "n", "no", "off"}, strings.ToLower(ci))
}
