package trusttest

import (
	"testing"

	"github.com/birdtable/go-files/internal/testtoken"
)

// First is the f of the testkit.Before a test package's TestMain gives testkit.Main, as go-files'
// own tests take it: before the process is isolated and before any test, it disables
// SeBackupPrivilege and SeRestorePrivilege in the process's token where they are enabled, as a
// hosted runner's elevated token has them, and every process a test starts takes the token as it
// is left. On Windows a read-only open asks for backup semantics, so with SeBackupPrivilege
// enabled a name Deny keeps from this account is opened to read still, and Deny's test skips;
// SeRestorePrivilege gives the rights to write it, and to make a name with an owner no token
// holds, as internal/testtoken tells the two apart. On a plain token Deny holds. Elsewhere it changes nothing. When it cannot, it ends the run with code 1 and the
// reason before any test has run; nothing is skipped. It reads nothing of the environment.
func First(start []string) (code int, done bool, err error) {
	return testtoken.First(start)
}

// Held fails t unless First made the token plain in this process, so a package whose TestMain
// leaves First out is told so by its own test. It checks that First ran, not when: a First called
// from inside a test passes it too. It reads no token: First disables the two privileges and does
// not remove them, so code under test that enables either again after First still passes Held.
func Held(t testing.TB) {
	t.Helper()
	testtoken.Held(t)
}
