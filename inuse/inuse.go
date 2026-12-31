// Package inuse says which programs Windows lists as using a file, so a program that could not
// remove or replace the file can say who to close. Every other system answers ErrCannotAsk: there
// a file in use is removed and replaced like any other.
//
// Ask once, after your own last try at the file has failed, and never on each try: one call costs
// far more than a try does. The answer is a hint for a person and no proof. A program it names may
// have let the file go since, and nobody named does not say that nobody uses it: a program may
// have let go between your try and the call, or be one the system does not list. Decide nothing on
// it, and end no process by it.
//
// Built on Windows' Restart Manager, which installers ask the same question, and
// golang.org/x/sys. It adds the call Go has no wrapper of, one session ended on every way out, and
// the refusal of a question whose answer would be about something else. It asks and changes
// nothing: it ends and starts no program. This package does not open the file; Restart Manager
// reads it by its name. The program configures nothing: it hands By a path. Experimental.
package inuse

import (
	"errors"
	"fmt"
	"io/fs"
)

// Program is one program that uses a file. Experimental.
type Program struct {
	// PID is its process ID, as it was when the system answered. Windows gives an ID to a new
	// process once its own has ended.
	PID int
	// Name is the name Windows shows for the program, which its author chose, or a service's long
	// name. It is another program's text, given as it is: quote it, by %q, wherever it is shown.
	Name string
}

// ErrCannotAsk is matched by every error of By: the question was not put to the system, or not
// answered, so nothing is known of who uses the file. Experimental.
var ErrCannotAsk = errors.New("the system cannot be asked which programs use the file")

// By is the programs Windows lists as using the file at path, a full path, in the order it lists
// them. One process may be there more than once, as one that runs several services. None and no
// error is a list with nobody on it, which is no proof that nobody uses the file.
//
// Anything else is an *fs.PathError that matches ErrCannotAsk, and no programs. It also matches:
//   - errors.ErrUnsupported on every system but Windows;
//   - fs.ErrNotExist where there is no file at path, and not where the path's host was not reached;
//   - fs.ErrInvalid for a path that is not full, a folder, a link or a junction, whose answer would
//     be about the file it leads to, and the name of a device or a pipe.
//
// It matches ErrCannotAsk alone where the system refused or failed: a Windows without Restart
// Manager, a folder whose entries this account may not read, a host that was not reached, a path
// longer than Restart Manager takes, about 255 characters, or a list that kept growing.
//
// The calling program is named too where it holds the file, and so is one that uses the file by
// another hard link. For a file on a share, by its path or by a drive letter, Windows lists only the
// programs of this computer that reached it by the share: a program that holds it on its own
// computer, or from a third, may not be named, and a list with nobody on it is ErrCannotAsk. So it is
// on every file system but NTFS, ReFS, FAT, FAT32 and exFAT, the five on which Windows was seen to
// name a program that holds a file, and where the file system's name cannot be read. That name is
// the file system's own word: one that calls itself by another's is taken for that one.
//
// By looks at path before it asks, and a path changed between the two is not seen: Restart Manager
// then reads what the name leads to by then, and a pipe's server put there may act as this account.
// So do not ask, from an account with more rights, about a path another account may change. Nor about
// a file another account may hold: Windows gives each program's name, and may read that program's
// own file for it as this account, wherever that file is. Experimental.
func By(path string) ([]Program, error) {
	programs, err := by(path)
	if err != nil {
		return nil, &fs.PathError{Op: "inuse", Path: path, Err: fmt.Errorf("%w: %w", ErrCannotAsk, err)}
	}
	return programs, nil
}
