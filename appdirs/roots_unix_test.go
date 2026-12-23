//go:build unix

package appdirs

import "testing"

// On Unix a file below /tmp or /var/tmp is held whatever TMPDIR says, by the text alone: /tmpfoo is
// not below /tmp, nor /tmp/../etc/hosts, and /TMP is another text, though a macOS volume that ignores
// case has one folder for both.
//
// What it costs when this fails: a file under /tmp, which the system clears, is taken for a kept
// one, or one of the system's own folders for a temp folder.
func TestOnUnixTempRootsHoldsTmpByItsTextAlone(t *testing.T) {
	t.Parallel()
	r := TempRoots()
	for p, want := range map[string]bool{
		"/tmp/x": true, "/var/tmp/x": true, "/tmp//a/./x": true, "/etc/../tmp/x": true,
		"/tmp": false, "/tmp/": false, "/tmpfoo/x": false, "/tmp/../etc/hosts": false, "/etc/hosts": false, "/TMP/x": false, "/": false, "tmp/x": false,
	} {
		if got := r.Holds(p); got != want {
			t.Errorf("Holds(%s) = %v, and want %v, with %q", p, got, want, r.dirs)
		}
	}
}
