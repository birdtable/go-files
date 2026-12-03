//go:build !unix

package journal

import "errors"

// appendPastLimit is a child of the Unix tests alone: a file-size limit is an rlimit.
func appendPastLimit(string, string) error {
	return errors.New("a file-size limit is Unix's")
}
