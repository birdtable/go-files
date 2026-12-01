package confine_test

import "testing"

// hardLinkOfLink skips the test on Windows: a link to a folder there is a folder, a junction or a
// directory symbolic link, and a folder takes no hard link.
func hardLinkOfLink(t *testing.T, _, _ string) {
	t.Helper()
	t.Skip("on Windows a link to a folder is a folder, and a folder takes no hard link")
}
