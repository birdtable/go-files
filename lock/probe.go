package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Probe says whether the lock at path is held, without holding it: true, with the holder as
// Holder reads the note at note (Held{} where note is "" or names nobody), while a process holds
// the lock, and false while none does. A missing lock file is false, and so is one whose folder is
// missing, and nothing is made. A missing folder of the note alone names nobody, and the lock is
// judged all the same. On Windows a host that cannot be reached is an error and not a missing
// folder, as a lock there may be held; a drive letter that stands for no drive is a missing folder;
// and a note's folder that is there and shut is an error, even where the lock's folder is missing.
//
// Probe opens the lock file to read alone, with no link followed, and refuses what Take refuses: a
// link at path, dangling or not, never followed, what is not a plain file, a note that cleans to
// path, and on Windows a path or a note that names a device or a pipe, or is on a host's pipes, and
// a lock path whose last name ends in a dot or a space, matching fs.ErrInvalid, before any open. It
// takes a shared lock where Take takes its own (flock's LOCK_SH, LockFileEx's shared lock on the
// first byte), failing at once, and drops it before it returns: a lock it can share is held by
// nobody. On Windows the open shares read and write, as Take's does, so a Take beside it is never
// refused for sharing.
//
// The answer is the lock's at that instant, and either may change at once. A Take or a TakeIn that
// races a probe may be declined with Held for that instant, while the probe holds its shared lock:
// a caller that must win where nobody holds the lock uses Wait, with a short context, not Take.
func Probe(path, note string) (Held, bool, error) {
	h, _, held, err := probe(in{}, path, note, nil)
	return h, held, err
}

// ProbeIn says whether the lock at name below root is held, as Probe says it of path, with the
// note at note below root, both looked up through root as TakeIn looks them up. A name or a note
// that leaves root is refused as TakeIn refuses it.
func ProbeIn(root *os.Root, name, note string) (Held, bool, error) {
	h, _, held, err := probeIn(root, name, note)
	return h, held, err
}

// probeIn is ProbeIn, with the raw JSON of the holder's Note as Holder reads it.
func probeIn(root *os.Root, name, note string) (Held, []byte, bool, error) {
	if err := rootOnPipes(root, name); err != nil {
		return Held{}, nil, false, err
	}
	for _, n := range []string{name, note} {
		if err := notUp(root, n); err != nil {
			return Held{}, nil, false, err
		}
	}
	return probe(in{root}, name, note, nil)
}

// probe is Probe of the lock at path, looked up as at says, with the raw JSON of the holder's Note
// where it is held. hold runs while the shared lock is held, for the package's tests alone: it is
// read only under testing.Testing(), and every caller but those passes nil.
func probe(at in, path, note string, hold func()) (Held, []byte, bool, error) {
	if err := stripped(path); err != nil { // before any open of the name, by path or below a root, as Take's make refuses it
		return Held{}, nil, false, err
	}
	gone := false // the lock's folder is missing
	if at.root == nil {
		err := pathOnPipes(path)
		if gone = missing(err); err != nil && !gone {
			return Held{}, nil, false, err
		}
		if err := pathOnPipes(note); err != nil && !missing(err) { // holder asks again before it opens the note
			return Held{}, nil, false, err
		}
	}
	if note != "" && filepath.Clean(note) == filepath.Clean(path) {
		return Held{}, nil, false, fmt.Errorf("%s: the note's path %w", path, errNoteIsLock)
	}
	if gone { // no open after it: a folder made since then was never found on a disk
		return Held{}, nil, false, nil
	}
	f, err := at.open(path, os.O_RDONLY|noBlock, 0) // no wait on a pipe, which plain then refuses
	if missing(err) {
		return Held{}, nil, false, nil
	}
	if err != nil {
		return Held{}, nil, false, openErr(err)
	}
	if err := plain(at, path, f); err != nil {
		return Held{}, nil, false, errors.Join(err, f.Close())
	}
	got, err := tryLock(f, true)
	switch {
	case err != nil:
		return Held{}, nil, false, errors.Join(fmt.Errorf("%s: %w", path, err), f.Close())
	case !got && note == "":
		return Held{}, nil, true, f.Close()
	case !got:
		h, raw, _ := holder(at, note) //nolint:errcheck // a note that cannot be read names nobody, and the lock is held all the same
		return h, raw, true, f.Close()
	}
	if hold != nil && testing.Testing() {
		hold() // a Take beside a probe that holds its shared lock, which no test can time otherwise
	}
	err = unlock(f) // let go before the name's check, so a Wait beside probes in a loop meets the lock for an instant
	return Held{}, nil, false, errors.Join(err, atName(at, path, f), f.Close())
}
