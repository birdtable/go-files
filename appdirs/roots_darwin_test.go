package appdirs

import "testing"

// On macOS a file below /tmp, /var/tmp or any account's folder of /var/folders is held in each
// spelling, with and without /private, whatever TMPDIR says.
//
// What it costs when this fails: a path a program printed with its links resolved, as
// /private/var/folders/..., is not known for the temp folder's.
func TestOnMacOSTempRootsHoldsEachTempFolderWithAndWithoutPrivate(t *testing.T) {
	t.Parallel()
	r := TempRoots()
	for _, p := range []string{"/tmp/x", "/var/tmp/x", "/var/folders/a/b/T/x"} {
		for _, p := range []string{p, "/private" + p} {
			if !r.Holds(p) {
				t.Errorf("Holds(%s) = false, with %q", p, r.dirs)
			}
		}
	}
	for _, p := range []string{"/private/x", "/private/tmpfoo/x", "/var/x", "/private/var/db/x"} {
		if r.Holds(p) {
			t.Errorf("Holds(%s) = true, with %q", p, r.dirs)
		}
	}
}
