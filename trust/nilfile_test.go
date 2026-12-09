//go:build unix || windows

package trust

import (
	"errors"
	"os"
	"testing"
)

// OwnerOf of a nil file answers an error matching os.ErrInvalid, and an empty owner, on every
// system, and GroupOf of one an error matching os.ErrInvalid with ok false on Unix, with nothing
// read and no panic. On Windows GroupOf reads nothing for any file, and answers 0, false and no
// error for a nil one as for any other.
//
// What it costs when this fails: a program that hands OwnerOf or GroupOf a file whose open it did
// not check panics where it would refuse the file.
func TestOwnerOfAndGroupOfOfANilFileAnswerAnError(t *testing.T) {
	t.Parallel()
	if owner, err := OwnerOf(nil); owner != "" || !errors.Is(err, os.ErrInvalid) {
		t.Errorf("OwnerOf(nil) = %q, %v, and want \"\" and os.ErrInvalid", owner, err)
	}
	gid, ok, err := GroupOf(nil)
	if gid != 0 || ok || errors.Is(err, os.ErrInvalid) != groupOfNilFails || (err == nil) == groupOfNilFails {
		t.Errorf("GroupOf(nil) = %d, %t, %v, and want 0, false and an error matching os.ErrInvalid: %t", gid, ok, err, groupOfNilFails)
	}
}
