// Package scratch gives a run a folder of its own that is held by a lock for as long as the run
// uses it, and sweeps away the folders whose runs ended without removing them, a killed run's
// among them, never one a run still holds. The README holds the order of the steps and what is not
// promised.
//
// Built on lock, whose lock the kernel drops when its holder ends, and on confine's make and
// removal, which follow no link. It adds the order of the two, lock first and folder second, the
// names, and the sweep that goes by the lock files. The program configures the folder they are
// all made in, as an os.Root, and the prefix of the names; whether a sweep only looks; and, for
// folders made before it used this package, which folder a lock file is for.
// It imports the standard library, lock and confine, and on Windows internal/winapi.
package scratch

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/lock"
)

const (
	// lockSuffix ends the name of a folder's lock file. A folder's name ends in hex digits, so no
	// folder's name is a lock file's.
	lockSuffix = ".lock"
	// tailDigits is how many lower-case hex digits end a folder's name.
	tailDigits = 16
	// tries is how many names Make tries, and how often a sweep looks at one lock file. A sweep is
	// in a Make's way only between the make of its lock file and the lock, so a second is rare.
	tries = 16
)

// ErrNoLock is matched by Make's error where no lock could be taken in root, as on a volume with no
// file locks, and not where another run held each name tried. A lock file refused for want of
// permission matches too, and fs.ErrPermission tells it apart: errors.Is finds the cause as well.
var ErrNoLock = errors.New("no lock could be taken")

// A noLockError is a lock's failure that matches ErrNoLock too, and says and wraps what it did before.
type noLockError struct{ error }

func (e noLockError) Is(target error) bool { return target == ErrNoLock }

func (e noLockError) Unwrap() error { return e.error }

// errNotPlain is why a lock file that is a link, a pipe or a folder is left as it is.
var errNotPlain = fmt.Errorf("is not a plain file, so it is no lock file and is left: %w", fs.ErrInvalid)

// A Folder is a scratch folder this process holds, from Make until Remove or the process's end. It
// is not for use by several goroutines at once.
type Folder struct {
	root *os.Root // the folder's parent, a root of the Folder's own, which Remove closes
	name string
	held *lock.Lock // nil once Remove has let it go
}

// Make makes a folder in root, new and empty, that only this account reaches (confine.MkdirPrivate),
// and holds it by a lock until Remove, or until this process ends, however it ends. Its name is
// prefix and 16 random hex digits, and its lock file is beside it, the same name and ".lock".
//
// The lock is taken before the folder is made, so no Sweep ever finds the folder with its lock
// free. A Sweep that comes between the make of the lock file and its lock costs a new name, and so
// does anything that is at the folder's name already, which stays as it is: 16 names at most, and
// no error before that. Make sweeps nothing: a program that wants the folders of ended runs gone
// calls Sweep. root may be closed once Make returns. It is to be a folder other accounts cannot
// write in, as trust or appdirs answers one.
//
// A prefix that is empty, or that makes no portable name (confine.Portable), as one with a
// separator, is refused before anything is made, matching fs.ErrInvalid. After any error no folder
// is held; one that could not be taken away again is said, and is the next Sweep's. One for a lock
// that could not be taken, and that nobody held, matches ErrNoLock.
func Make(root *os.Root, prefix string) (*Folder, error) {
	return makeIn(root, prefix, func(string, string) {})
}

// makeIn is Make, with reached called at each step with the folder's name, for the package's tests.
func makeIn(root *os.Root, prefix string, reached func(step, name string)) (*Folder, error) {
	if err := checkPrefix(prefix); err != nil {
		return nil, err
	}
	var (
		name string
		held *lock.Lock
		err  error
	)
	for range tries {
		name = prefix + tail()
		if held, err = claim(root, name, reached); err == nil {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("scratch: no folder made, under %d names: %w", tries, err)
	}
	own, err := folderIn(root, name)
	if err != nil {
		err = fmt.Errorf("scratch: make the folder %s: %w", name, err)
		if errors.Is(err, confine.ErrOutside) { // what is there came after claim's look, and is not Make's to remove
			return nil, errors.Join(err, dropLock(root, name+lockSuffix, held, root.Remove))
		}
		return nil, errors.Join(err, drop(root, name+lockSuffix, name, held))
	}
	reached("made", name)
	return &Folder{root: own, name: name, held: held}, nil
}

// claim takes the lock for a folder name in root, and answers it where nothing is at name. Where
// anything is, a link too, that is left as it is, and the lock file goes: MkdirPrivate would take a
// folder that is there as its own, and Remove would remove it.
func claim(root *os.Root, name string, reached func(step, name string)) (*lock.Lock, error) {
	reached("before lock", name)
	held, err := lock.TakeIn(root, name+lockSuffix, "")
	if err != nil {
		err = fmt.Errorf("take the lock %s: %w", name+lockSuffix, err)
		if !lock.IsHeld(err) {
			err = noLockError{err}
		}
		return nil, err
	}
	reached("locked", name)
	there, err := present(root, name)
	if there {
		err = fmt.Errorf("the name %s is taken: %w", name, fs.ErrExist)
	}
	if err != nil {
		return nil, errors.Join(err, dropLock(root, name+lockSuffix, held, root.Remove))
	}
	reached("free", name)
	return held, nil
}

// folderIn makes the folder name in root, and answers a second root at root's folder.
func folderIn(root *os.Root, name string) (*os.Root, error) {
	made, err := confine.MkdirPrivate(root, name)
	if err != nil {
		return nil, fmt.Errorf("make it: %w", err)
	}
	if err := made.Close(); err != nil {
		return nil, fmt.Errorf("close it: %w", err)
	}
	own, err := root.OpenRoot(".")
	if err != nil {
		return nil, fmt.Errorf("open the folder it is in: %w", err)
	}
	return own, nil
}

// Name is the folder's name in the root Make was given.
func (f *Folder) Name() string { return f.name }

// Remove removes the folder with all it holds, then its lock file, and lets the lock go. A folder
// in it the run left read-only is removed too, and a link in it as the link, never followed
// (confine.RemoveAllOwned).
//
// A folder that cannot be removed is said, and what is left of it keeps its lock file, with the
// lock let go, so a later Sweep takes it. A lock file that stays once its folder is gone is no
// error: a later Sweep takes that too. A second Remove does nothing and answers nil.
func (f *Folder) Remove() error {
	if f.held == nil {
		return nil
	}
	err := drop(f.root, f.name+lockSuffix, f.name, f.held)
	f.held = nil
	return errors.Join(err, f.root.Close())
}

// Options is what a Sweep may be told. The zero Options removes, by the names Make gives.
type Options struct {
	// Dry has the Sweep look only: it answers what a Sweep would find now, and makes, removes and
	// changes nothing. It asks for each lock and holds none (lock.ProbeIn).
	Dry bool
	// Folder answers the folder a lock file is for, or false for a name that is no lock file of
	// this program's. It is asked of every name in the root, and is for folders a program made by
	// names of its own, before it used Make. Each lock file is to have a folder of its own: one
	// that two lock files name is removed when either lock is free. Nor is it to answer another
	// folder's lock file, which would be removed as if it were a folder. nil is Make's names.
	Folder func(lockFile string) (folder string, ok bool)
}

// A Found is what a Sweep did with one folder: removed it, or in a dry one would remove it, where
// Held is false and Err nil.
type Found struct {
	Name string // the folder's name in the root
	Held bool   // its lock is held, by its run or for an instant by another Sweep, and it stays
	Err  error  // why it, or its lock file, was left where nothing held it
}

// Sweep removes each folder in root, of the names Make gives for prefix, whose lock nobody holds,
// with its lock file, and answers what it found, by the lock files' names in order. A folder a run
// holds stays and is answered as Held, whatever its age, in this process or another.
//
// It goes by the lock files, never by the folders. A folder with no lock file is never touched and
// not answered: nothing says whether a run uses it. A lock file whose folder is gone is removed, and
// answered only where that fails. One that is a link, a pipe or a folder is left as it is, and said
// in Err, matching fs.ErrInvalid. Names of any other prefix, and any name but prefix, 16 lower-case
// hex digits and ".lock", are passed over, so programs and prefixes share a root and each sweeps its own.
//
// On Windows a lock file that another process is just removing counts as gone. Each one that another
// has open, and shares for reading but not for its lock to be taken, is tried again for about 635 ms,
// one after another, then said in Err. One that is not shared even for reading is said at once.
//
// A folder that cannot be removed is said in its Err and keeps its lock file, and stops no other's
// removal. The error Sweep itself answers is for a prefix Make refuses, or a root that cannot be
// listed, and then nothing is removed.
//
// With Options.Folder, a name it answers is refused, in Err and matching fs.ErrInvalid, and nothing
// touched, unless it is one portable name (confine.Portable) that starts with prefix and is not the
// lock file's own.
func Sweep(root *os.Root, prefix string, o Options) ([]Found, error) {
	if err := checkPrefix(prefix); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("scratch: list the folder to sweep: %w", err)
	}
	folderOf := o.Folder
	if folderOf == nil {
		folderOf = func(lockFile string) (string, bool) { return madeFor(prefix, lockFile) }
	}
	var all []Found
	for _, e := range entries {
		folder, ok := folderOf(e.Name())
		if !ok {
			continue
		}
		if err := checkFolder(prefix, e.Name(), folder); err != nil {
			all = append(all, Found{Name: folder, Err: err})
			continue
		}
		if f, ok := sweepOne(root, e.Name(), folder, o.Dry, pause); ok {
			all = append(all, f)
		}
	}
	return all, nil
}

// sweepOne takes away folder and its lock file unless the lock is held, or with dry only looks,
// and answers false where there was no folder to speak of. A lock file another sweep, or its own
// run, removes between the look and the lock fails the take with nobody holding it, so it is
// looked at again after each take that fails, the last one too, once paused, which is pause but in
// a test, has waited as that failure asks.
func sweepOne(root *os.Root, lockFile, folder string, dry bool, paused func(err error, try int)) (Found, bool) {
	var err error
	for try := 0; ; try++ {
		fi, lerr := root.Lstat(lockFile)
		switch {
		case errors.Is(lerr, fs.ErrNotExist) || deniedGone(root, lockFile, lerr):
			return Found{}, false // whoever removed it took the folder first
		case lerr != nil:
			return Found{Name: folder, Err: lerr}, true
		case !fi.Mode().IsRegular():
			return Found{Name: folder, Err: fmt.Errorf("%s %w", lockFile, errNotPlain)}, true
		case try == tries:
			return Found{Name: folder, Err: fmt.Errorf("take the lock %s: %w", lockFile, err)}, true
		}
		var (
			l    *lock.Lock
			held bool
		)
		if dry {
			_, held, err = lock.ProbeIn(root, lockFile, "") //nolint:errcheck // the first is who holds it, from a note, and Make writes none
		} else {
			l, err = lock.TakeIn(root, lockFile, "")
			held = lock.IsHeld(err)
		}
		switch {
		case held:
			return Found{Name: folder, Held: true}, true
		case err != nil:
			paused(err, try)
			continue
		}
		there, failed := present(root, folder)
		if deniedGone(root, folder, failed) {
			failed = nil // another sweep, or its own run, has removed it
		}
		if !dry {
			failed = errors.Join(failed, drop(root, lockFile, folder, l))
		}
		return Found{Name: folder, Err: failed}, there || failed != nil
	}
}

// present says whether anything is at name in root, a link as itself.
func present(root *os.Root, name string) (bool, error) {
	_, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for the folder %s: %w", name, err)
	}
	return true, nil
}

// drop removes folder, then its lock file, and lets the lock held go. A folder that cannot be
// removed keeps its lock file, for a later sweep to find it by.
func drop(root *os.Root, lockFile, folder string, held *lock.Lock) error {
	if err := confine.RemoveAllOwned(root, folder); err != nil {
		return errors.Join(fmt.Errorf("remove the folder %s: %w", folder, err), held.Release())
	}
	return dropLock(root, lockFile, held, root.Remove)
}

// dropLock removes the lock file by remove, root's own but in a test, and lets the lock held go.
//
// Linux and macOS remove a file that is open, so there the lock file goes while the lock is held,
// or it stays: once the lock is let go another may hold it, and the file is not to go from under
// them. Windows refuses that removal, as the holder has the file open, so there it goes once the
// lock is let go, and is refused again where another has it open by then. A lock file that stays is
// no error: a later sweep takes it, with anything at its folder's name.
func dropLock(root *os.Root, lockFile string, held *lock.Lock, remove func(name string) error) error {
	removed := remove(lockFile)
	if err := held.Release(); err != nil {
		return fmt.Errorf("let go of the lock %s: %w", lockFile, err)
	}
	if removed != nil && !removesOpen {
		_ = confine.Remove(root, lockFile) //nolint:errcheck // a lock file that stays is no error: a later sweep takes it
	}
	return nil
}

// tail is 64 random bits, as tailDigits lower-case hex digits.
func tail() string {
	var b [tailDigits / 2]byte
	_, _ = rand.Read(b[:]) // it never fails: a system with no random bytes ends the program
	return hex.EncodeToString(b[:])
}

// madeFor answers the folder of lockFile where that is a name Make gives for prefix, matched whole.
func madeFor(prefix, lockFile string) (string, bool) {
	folder, isLock := strings.CutSuffix(lockFile, lockSuffix)
	digits, ours := strings.CutPrefix(folder, prefix)
	if !isLock || !ours || len(digits) != tailDigits || strings.Trim(digits, "0123456789abcdef") != "" {
		return "", false
	}
	return folder, true
}

// checkPrefix refuses a prefix that is empty or makes no portable name.
func checkPrefix(prefix string) error {
	if prefix == "" {
		return fmt.Errorf("scratch: the prefix is empty, and would sweep the folders of others: %w", fs.ErrInvalid)
	}
	if _, err := confine.Portable(prefix + strings.Repeat("0", tailDigits) + lockSuffix); err != nil {
		return fmt.Errorf("scratch: the prefix %q: %w", prefix, err)
	}
	return nil
}

// checkFolder refuses what Options.Folder answers for lockFile unless it is one portable name that
// starts with prefix and is not lockFile, in any case.
func checkFolder(prefix, lockFile, folder string) error {
	if _, err := confine.Portable(folder); err != nil {
		return fmt.Errorf("the folder of the lock file %s: %w", lockFile, err)
	}
	if !strings.HasPrefix(folder, prefix) || strings.EqualFold(folder, lockFile) {
		return fmt.Errorf("the folder %q of the lock file %s does not start with %q, or is the lock file: %w", folder, lockFile, prefix, fs.ErrInvalid)
	}
	return nil
}
