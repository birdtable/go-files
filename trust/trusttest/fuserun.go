package trusttest

import (
	"testing"

	"github.com/birdtable/go-files/internal/fusetest"
)

// FUSERun calls body with dir, a folder on which a real FUSE file system is mounted with options,
// and nowhere else. options is "allow_other", "default_permissions", both with a comma between, or
// "" for neither; any other word fails the test. dir is the mount itself, so it is also the entry to
// name in trust.Who.Mounts. It is root's, 0755, and holds one empty file, f, root's, 0644. Nothing
// there can be written, and dir answers no list. Each folder above dir is root's and no other
// account's to write, so a walk down to dir meets nothing to refuse before the mount. The mount ends
// when body returns, also when the test fails in it, and one mount stands at a time, so body calls
// no FUSERun.
//
// Linux only, and root's: FUSERun runs the test binary again as root, exactly the calling test, in a
// mount namespace of its own, so the system's mounts never change. The test's result is that run's.
// The caller's TestMain runs again as root too, and so does what the test does outside body, which
// runs in both. The run as root has a short environment of its own, never the caller's: PATH, the
// system's folders; HOME and TMPDIR, a temp folder of its own that is gone when it ends; CI=true
// under CI; and the variable that marks it. Of the test binary's flags it gets -test.v, -test.short,
// -test.fullpath and -test.paniconexit0, so it writes no profile, no coverage and no log. It starts in
// this run's working folder, the package's under go test, so what the test or its TestMain writes by a
// relative path root writes there, and it stays.
//
// The temp folder and the mount are on a tmpfs over /mnt, in the run's namespace alone, so the run
// sees nothing the system keeps in /mnt: a test binary or a working folder there fails the test before
// anything starts, and so does a binary whose path holds a =.
//
// Under CI FUSERun gets root by sudo -n. CI is the variable CI, as the binary started, neither empty
// nor, in any case, 0, f, false, n, no or off. Elsewhere it never calls sudo: it runs where the test
// is root already, and skips where not.
//
// Where it can't mount it skips, saying why. On Linux under CI it fails instead, so a skip is never
// taken for a pass; and it fails everywhere where the tmpfs can't be made. body has 20 s; past that
// the mount is ended and the test fails. The run as root has 90 s in all or, where that is less, 10 s
// less than is left to the test's own deadline, and 1 s at least. One that does not end then, as where
// a TestMain hangs, is killed 5 s later; where it had that 1 s, the test's own deadline may come first,
// and a test that is root already then leaves it running.
func FUSERun(t testing.TB, options string, body func(dir string)) {
	t.Helper()
	fusetest.Run(t, options, body)
}
