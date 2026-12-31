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
// nothing: it ends and starts no program, and never opens the file. The program configures
// nothing: it hands By a path. Experimental.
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
//   - fs.ErrNotExist where there is no file at path, so one you could not remove is gone;
//   - fs.ErrInvalid for a path that is not full, a folder, a link or a junction, whose answer would
//     be about the file it leads to, and the name of a device or a pipe.
//
// It matches ErrCannotAsk alone where the system refused or failed: a Windows without Restart
// Manager, a folder whose entries this account may not read, or a list that kept growing.
// Experimental.
func By(path string) ([]Program, error) {
	programs, err := by(path)
	if err != nil {
		return nil, &fs.PathError{Op: "inuse", Path: path, Err: fmt.Errorf("%w: %w", ErrCannotAsk, err)}
	}
	return programs, nil
}
