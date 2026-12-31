package confine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// LinkName makes at, in root, a second name of the plain file target, a hard link: one file with
// two names, so a write by either is read by both, and its bytes stay until both are removed. It is
// never a symbolic link and never a copy. On Linux, macOS and FreeBSD it is made by linkat from at's
// folder, opened as Open opens. On Windows at's folders are held open by handle as LinkFolder holds
// them, and the name is made on target's own handle. NetBSD and every other system refuse with
// errors.ErrUnsupported.
//
// at is refused as LinkFolder refuses it. A name already there, a link or a folder included, is
// fs.ErrExist, and nothing is replaced or followed. A target that is not a clean absolute path to a
// regular file there now is refused with an *os.LinkError matching fs.ErrInvalid, a link or a
// junction at its last name among them, which is not followed, or with the look's own error when
// nothing is there. On Windows so is one with a component that ends in a dot or a space, or that
// names a file's stream. The folders above target are followed as the system follows them: a caller
// that takes target from another account judges them with trust.Path first. The file is opened to be
// read on Unix, so one this account may not read is the system's error, as is a target on another
// volume than at's folder, and a volume that keeps no hard links. With fs.protected_hardlinks at 1,
// Linux also refuses, with its own error, a target this account does not own and may not write.
//
// The name made is the file that was opened, a regular file with the identity of the one looked at.
// On Windows no other can be named, as that file's handle is what is linked. Elsewhere the system
// takes target by its path, so the name is looked at once it is made, and where another file was put
// at target in between, it is removed and the error matches ErrChanged. From the link to that
// removal, at may name whatever was put at target, a symbolic link among them, and a process killed
// there leaves it. A third file put at at between that look and a second one is left there; one put
// there just before the name is removed goes with it, as no call removes a name only while it is one
// file's. Where the name made is gone when it is looked at, nothing is removed. A refusal leaves
// nothing of its own at at, or its error says the name is still there.
//
// A call that refuses a file with a second name refuses this one from then on, by either name: Open
// to write, RenameNoReplace and RenameExchange here, and Append of the package write. RenameEntry
// moves either name.
func LinkName(root *os.Root, target, at string) error {
	return linkName(root, target, at, func(string) {})
}

// linkName is LinkName, with step run at its steps.
func linkName(root *os.Root, target, at string, step func(string)) error {
	if err := rootOnPipes(root, at); err != nil {
		return err
	}
	if err := refusedName(opLink, at); err != nil {
		return err
	}
	err := linkPath(target)
	if err == nil && forked(target, string(filepath.Separator)) {
		err = fmt.Errorf("the target names a file's fork, %s, not a file: %w", namedFork, fs.ErrInvalid)
	}
	if err != nil {
		return notLinked(target, at, err)
	}
	return secondName(root, target, at, step)
}

// notLinked is LinkName's refusal of target, or the system's of the link.
func notLinked(target, at string, err error) error {
	return &os.LinkError{Op: opLink, Old: target, New: at, Err: err}
}
