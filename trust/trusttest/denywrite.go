package trusttest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"testing"
)

// errShut is a path DenyWrite is given that this account may not write before anything is changed.
var errShut = errors.New("this account may not write it already, as under a Deny or a DenyWrite that holds it, so there is nothing to take away")

// errSince is a restore that finds path changed since DenyWrite shut it, by something that is not
// a Deny: a put back would undo that too, and nothing would say so.
var errSince = errors.New("it was changed since, as by a Loosen, so it stays shut until the test ends")

// errSwapped is a put back that finds another folder at path than the one DenyWrite shut, which is
// shut still, wherever it was moved.
var errSwapped = errors.New("it holds a folder other than the one that was shut, so nothing is put back on it")

// DenyWrite keeps this account from writing path, which it may still read, until restore is called
// or the test ends, when what it changed is put back as it was. It follows a link at path.
//
// Of a folder, this account can list it and read what is in it, and can't make, remove or rename a
// name in it, nor rename one into it. What a file in it holds can still be written, and a folder in
// it is not shut: only path is. Of a file, this account can read it and not write it; removing or
// replacing it is its folder's matter. Each refusal matches fs.ErrPermission.
//
// On Unix it clears the three write bits and no other, as os.Chmod does. On Windows it adds an entry
// to path's access list, before every other, that denies this account the rights to write a file, to
// make a name in a folder and to remove one; so no entry that lets in a group of this account's, or
// its owner, gives them. Windows removes or renames a name where either its folder or the name's own
// list lets it, so each name directly in a folder, a link as itself, is denied DELETE to this
// account too, and nothing else. The read-only attribute, which a folder ignores, is not touched.
// Each list is read before any is changed, and goes back only on the file it was read from, as
// Deny's do. A name in the folder whose list this account cannot read or change fails the test, with
// everything put back.
//
// It is for a program that must fail, or do without, where it may not write. It is not for a test in
// which the program must get past a read-only folder, as confine's RemoveAllOwned does on Unix by
// giving the write bit back: on Windows no call of go-files gets past an access list, so such a test
// would fail there.
//
// Where this account may write path still, as root does on Unix, it is put back at once and the
// test is skipped, saying so; so is a Windows volume that keeps no access lists. On Windows a token
// with SeRestorePrivilege enabled, as a hosted runner's elevated one has, writes under any list
// where an open asks for backup semantics, as os.RemoveAll's does, so every DenyWrite skips there
// unless the test package's TestMain gives testkit.Before(First). Any other failure fails the test.
//
// restore puts everything back now, for a test that writes path again halfway; the test's end does
// it where the test did not. Called again it does nothing, whatever holds path by then. A file that
// was removed while shut, or that another was put in place of, has nothing to put back, and the
// other is left as it is; one that was moved away and not removed stays shut under its new name. A
// folder at path that another was put in place of fails the test. On Unix a path restored and then
// shut again by a change of its mode alone, to the same mode, is opened when the test ends.
//
// A path this account may not write already fails the test, unchanged: one that a Deny or another
// DenyWrite holds, or one with no write bit. A Deny of path, or a Deny, Loosen or DenyWrite of a
// name in it, may come before or after, and all is as it was once the test ends. DenyWrites of a
// folder and of a name in it are restored in any order, each giving back its own part. A restore
// while a later Deny or Loosen holds leaves that one holding: path stays shut under a later Deny of
// it, and on Windows a name in the folder that was changed since keeps its denied DELETE; the test's
// end puts those back. A restore of a path changed since by anything but a Deny, as by a Loosen,
// fails the test, and the test's end puts it back.
func DenyWrite(t testing.TB, path string) (restore func()) {
	t.Helper()
	return denyWriteBy(t, path, tryWrite)
}

// denyWriteBy is DenyWrite, learning by try whether this account may still write path: tryWrite, or
// in trusttest's own tests one that says it may, or that fails for a reason other than the denial.
// try answers no error where it may, and the name it made in path to learn it, if it made one.
func denyWriteBy(t testing.TB, path string, try func(string) (made string, err error)) (restore func()) {
	t.Helper()
	put, err := denyWrite(path)
	if errors.Is(err, errNoLists) {
		t.Skipf("trusttest.DenyWrite %s: %v", path, err)
	}
	if err != nil {
		t.Fatalf("trusttest.DenyWrite %s: %v", path, err)
	}
	made, err := try(path)
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		perr := put(true)
		if made != "" { // removed once path is put back, as path may let a name be made and not removed
			perr = errors.Join(perr, os.Remove(made))
		}
		if perr != nil {
			t.Fatalf("trusttest.DenyWrite %s: putting back what it changed: %v", path, perr)
		}
		if err == nil {
			t.Skipf("trusttest.DenyWrite %s: this account may write it still, %s, so it cannot be kept from it", path, writesStill)
		}
		t.Fatalf("trusttest.DenyWrite %s: a try to write it, shut, failed with %v, not a refusal of this account", path, err)
	}
	t.Cleanup(putBack(t, "DenyWrite", path, func() error { return put(true) }))
	restored := false
	return putBack(t, "DenyWrite", path, func() error {
		if restored { // a later DenyWrite may hold path by now, and nothing in its mode or list says whose it is
			return nil
		}
		if err := put(false); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("restore: %w", err)
		}
		restored = true
		return nil
	})
}
