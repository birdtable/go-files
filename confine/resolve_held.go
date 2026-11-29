package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

// heldWalk is ResolveVia's walk. It holds a handle on each folder it goes into, from the top of the
// volume down, each opened from the handle of the folder above it, and looks at each name from the
// handle of the folder it is in, so the folder handed out is the folder whose names the walk read:
// a folder renamed, or swapped for a link, between the look and the walk going into it is refused
// with ErrChanged, and one swapped after the walk went in changes nothing it reads. seam runs at
// each step with the folder's or the name's spelling, "hand", "look" and "enter", for a test.
type heldWalk struct {
	path   string
	hand   func(string, fs.FileInfo) error
	seam   func(step, name string)
	handed []fs.FileInfo
	held   []heldDir
	top    string   // the top of the volume to open when held is empty
	seen   *os.File // on Windows, the name the last look opened, which the walk reads or goes into
}

// heldDir is a folder the walk went into, as the walk spells it, and its handle: nil for a host
// alone, \\host\, which is never opened.
type heldDir struct {
	name string
	f    *os.File
}

// dir is the folder the walk is in, its top opened first where nothing is held.
func (w *heldWalk) dir() (heldDir, error) {
	if len(w.held) == 0 {
		f, err := openHeldTop(w.top)
		if err != nil {
			return heldDir{}, err
		}
		w.held = append(w.held, heldDir{w.top, f})
	}
	return w.held[len(w.held)-1], nil
}

// pass hands out the folder the walk is in, once, from its handle, after the walk's own refusals of
// next, so nothing on a host's pipes share is opened or handed out. A next that is not in the
// folder held, below a name that is no folder, is the system's ENOTDIR, as a look by name answers.
func (w *heldWalk) pass(next, name string) error {
	if err := onShare(next); err != nil {
		return err
	}
	d, err := w.dir()
	switch {
	case err != nil:
		return err
	case next != "" && child(d.name, name) != next:
		return &fs.PathError{Op: "lstat", Path: next, Err: errNotDir}
	case d.f == nil:
		return nil
	}
	w.seam("hand", d.name)
	fi, err := d.f.Stat()
	if err != nil {
		return err
	}
	if err := indexHeld(d.f, d.name); err != nil {
		return err
	}
	if slices.ContainsFunc(w.handed, func(o fs.FileInfo) bool { return os.SameFile(o, fi) }) {
		return nil
	}
	w.handed = append(w.handed, fi)
	return w.hand(d.name, fi)
}

func (w *heldWalk) look(next, name string) (fs.FileInfo, error) {
	d, err := w.dir()
	if err != nil {
		return nil, err
	}
	w.seam("look", next)
	w.forget()
	fi, seen, err := lookHeld(d.f, next, name)
	w.seen = seen
	return fi, err
}

func (w *heldWalk) readLink(next, name string, fi fs.FileInfo) (string, bool, error) {
	d, err := w.dir()
	if err != nil {
		return "", false, err
	}
	return readHeld(d.f, w.seen, next, name, fi)
}

// enter holds next where the walk goes into it: a folder, or a mount point kept as one.
func (w *heldWalk) enter(next, name string, fi fs.FileInfo, target string) error {
	if !fi.IsDir() && target == "" {
		return nil
	}
	d, err := w.dir()
	if err != nil {
		return err
	}
	w.seam("enter", next)
	f, err := enterHeld(d.f, w.seen, next, name, fi, target)
	if err != nil {
		return err
	}
	if f == w.seen {
		w.seen = nil
	}
	w.held = append(w.held, heldDir{next, f})
	return nil
}

// moved lets go of every folder below done, and of all of them where done is the top of another
// volume, which is opened at the next look.
func (w *heldWalk) moved(done string) {
	for len(w.held) > 0 && w.held[len(w.held)-1].name != done {
		closeHeld(w.held[len(w.held)-1].f)
		w.held = w.held[:len(w.held)-1]
	}
	if len(w.held) == 0 {
		w.top = done
	}
}

func (w *heldWalk) forget() {
	closeHeld(w.seen)
	w.seen = nil
}

func (w *heldWalk) close() {
	w.forget()
	w.moved("")
}

// closeHeld closes f, a handle held to look and read through, where there is one.
func closeHeld(f *os.File) {
	if f != nil {
		f.Close() //nolint:errcheck,gosec // read only; nothing was written through it
	}
}

// enteredOther is the refusal of next, a folder the walk looked at and went into, where what it
// went into is not what it looked at, or is gone: it matches ErrChanged.
func enteredOther(next string) error {
	return &fs.PathError{Op: opResolve, Path: next, Err: fmt.Errorf("%w: it was another file, or none, when the walk went into it", ErrChanged)}
}

// onShare refuses path, before any open, where it is on a host's pipes share, however the walk came
// to it, with an *fs.PathError matching fs.ErrInvalid and ErrOutside; nil off Windows.
func onShare(path string) error {
	if !pipesShare(path) {
		return nil
	}
	return &fs.PathError{Op: "open", Path: path, Err: fmt.Errorf("it is on a host's pipes share, not a path on a drive or a volume, and is not opened: %w", errors.Join(fs.ErrInvalid, ErrOutside))}
}
