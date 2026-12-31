package confine

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"testing"
)

// AbsoluteLinks is absoluteLinks, whether a link CopyTree makes holds an absolute target, for the
// tests of package confine_test. It is built into the test binary only.
const AbsoluteLinks = absoluteLinks

// PlantLink is plantLink, for the tests of package confine_test. It is built into the test binary
// only.
func PlantLink(t *testing.T, target, link string) {
	t.Helper()
	plantLink(t, target, link)
}

// WalkOpen is Open by the walk on every system, for the race tests of package confine_test.
func WalkOpen(root *os.Root, name string, flag int, perm fs.FileMode) (*os.File, error) {
	return walkOpen(root, name, flag, perm, func(string) {})
}

// ResolveWalked is Resolve with walked run between the walk and the system's own look at the path,
// so a test swaps a link there. It is built into the test binary only.
func ResolveWalked(path string, walked func()) (string, error) {
	done, rest, err := resolveChecked(path, walked)
	if err != nil {
		return "", err
	}
	return joinNames(done, rest), nil
}

// ResolveWalk is Resolve's walk alone, with no look of the system's held against it, so a test
// shows a refusal of the walk's own and not the check's. It is built into the test binary only.
func ResolveWalk(path string) (string, error) {
	done, rest, err := resolveFollowing(path, named(), followAny)
	if err != nil {
		return "", err
	}
	return joinNames(done, rest), nil
}

// CollideMade is Collide with made run once the probe a is made, before b is looked at. It is
// built into the test binary only.
func CollideMade(root *os.Root, a, b string, made func()) (bool, error) {
	return collide(root, a, b, made, func(string) {})
}

// CollideLooked is Collide with looked run after each look it makes at a or b, told which: "a"
// and "b" for the first looks, "a again" and "b again" for the second before an answer of apart.
// It is built into the test binary only.
func CollideLooked(root *os.Root, a, b string, looked func(step string)) (bool, error) {
	return collide(root, a, b, func() {}, looked)
}

// NearestLooked is Nearest with look in place of os.Lstat, so a test walks a path no system holds,
// as a share's root with no share served. It is built into the test binary only.
func NearestLooked(start, marker, top string, look func(string) (fs.FileInfo, error)) (string, error) {
	return nearest(start, marker, top, look)
}

// Closing is the close IsRunnable makes after its answer, for a test of a close that fails. It is
// built into the test binary only.
func Closing(c io.Closer, ok bool, err error) (bool, error) {
	return answerClosed(c, ok, err)
}

// IsRunnableBeforeOpen is IsRunnable with before run just before the open, so a test swaps the
// name there. It is built into the test binary only.
func IsRunnableBeforeOpen(root *os.Root, name string, before func()) (bool, error) {
	return isRunnable(root, name, func(step string) {
		if step == stepOpen {
			before()
		}
	})
}

// ClosingCount is the close Names makes after its count, for a test of a close that fails. It is
// built into the test binary only.
func ClosingCount(c io.Closer, n int, err error) (int, error) {
	return answerClosed(c, n, err)
}

// CountOf is the count every system's names are answered by, for a test of a count no volume here
// makes. It is built into the test binary only.
func CountOf(n uint64) int { return countOf(n) }

// NamesBeforeOpen is Names with before run just before the open, so a test swaps the name there.
// It is built into the test binary only.
func NamesBeforeOpen(root *os.Root, name string, before func()) (int, error) {
	return namesAt(root, name, func(step string) {
		if step == stepOpen {
			before()
		}
	})
}

// LinkNameAt is LinkName with step run at its steps: "target" once the target is looked at, "name"
// just before the name is made, the target held and at's folder open, and off Windows "made" once it
// is made and "other" once the look at it did not find the file held. It is built into the test
// binary only.
func LinkNameAt(root *os.Root, target, at string, step func(string)) error {
	return linkName(root, target, at, step)
}

// ReadCappedBeforeOpen is ReadCapped with before run just before the open, so a test swaps the
// name there. It is built into the test binary only.
func ReadCappedBeforeOpen(root *os.Root, name string, limit int64, before func()) ([]byte, error) {
	return readCapped(root, name, limit, func(step string) {
		if step == stepOpen {
			before()
		}
	})
}

// ResolveViaSwapped is ResolveVia with seam run at the steps of its walk: "hand" with a folder's
// name before it is handed out, "look" with a name before the walk looks at it, "read" with a link's
// name once its target is read, before it is followed, and "enter" with a folder's name before the
// walk goes into it, so a test changes a folder there. It is built into the test binary only.
func ResolveViaSwapped(path string, folder func(string, fs.FileInfo) error, seam func(step, name string)) (string, error) {
	w := &heldWalk{path: path, hand: folder, seam: seam}
	defer w.close()
	done, rest, err := resolveCheckedFollowing(path, w, followAny, func() {})
	if err != nil {
		return "", err
	}
	return joinNames(done, rest), nil
}

// BelowEveryHopSwapped is belowEveryHop, CopyTree's Below, with seam run at the steps of its held
// walks, to folder and to path, as ResolveViaSwapped runs it, so a test changes a folder there,
// with folder looked at by its name, as no handle on it is held. It is built into the test binary
// only.
func BelowEveryHopSwapped(folder, path string, seam func(step, name string)) (string, error) {
	return below(folder, nil, path, true, seam)
}

// InHeldAt is inHeld on a walk that holds folder alone, asked where p is, with want folder's look,
// a panic answered as an error, so the tests of the package go on. It is built into the test
// binary only.
func InHeldAt(folder, p string) (rest string, in bool, err error) {
	f, err := os.Open(folder)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	want, err := os.Stat(folder)
	if err != nil {
		return "", false, err
	}
	defer func() {
		if r := recover(); r != nil {
			rest, in, err = "", false, fmt.Errorf("inHeld panicked: %v", r)
		}
	}()
	w := &heldWalk{held: []heldDir{{name: folder, f: f}}}
	return w.inHeld(want, p)
}

// ResolveViaLeftOpen is ResolveVia, answering too how many folders it handed out and how many
// handles of its walk, a handed-out folder's or any other, are still open once it returns, its walk
// closed as ResolveVia closes it. It is built into the test binary only.
func ResolveViaLeftOpen(path string, folder func(string, fs.FileInfo) error) (got string, handed, open int, err error) {
	w := &heldWalk{path: path, hand: folder, seam: func(string, string) {}}
	done, rest, err := resolveCheckedFollowing(path, w, followAny, func() {})
	w.close()
	files := []*os.File{w.seen}
	for _, h := range w.handed {
		files = append(files, h.f)
	}
	for _, d := range w.held {
		files = append(files, d.f)
	}
	// A closed file's Fd is ^0 on every system. Its Stat says os.ErrClosed on Unix alone: on Windows
	// it stats the handle closing left, and fails otherwise.
	for _, f := range files {
		if f != nil && f.Fd() != ^uintptr(0) {
			open++
		}
	}
	if err != nil {
		return "", len(w.handed), open, err
	}
	return joinNames(done, rest), len(w.handed), open, nil
}

// ResolveLooking is Resolve with looking run before each of its walk's looks, with the name it
// looks at. It is built into the test binary only.
func ResolveLooking(path string, looking func(string)) (string, error) {
	done, rest, err := resolveCheckedFollowing(path, byName{looking: looking}, followAny, func() {})
	if err != nil {
		return "", err
	}
	return joinNames(done, rest), nil
}
