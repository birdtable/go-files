package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
)

// Nearest answers the nearest folder, at start or above it, that holds marker, as an absolute path.
// marker is taken as Local takes it and may be several names (".app/pin.yaml"); an empty one is
// refused too, matching ErrOutside. start is made absolute and clean and walked up by its own names,
// resolving no link: pass Resolve(start) for the walk of the real folders. Each folder is asked with
// os.Lstat, on Windows by an open of its own that asks for identification alone, the system
// following each link in start, one to a host's pipes share too; a marker that is a link counts, a
// dangling one too. A marker that is a pipe, a device or a socket is no file or folder: it stops the
// walk, refused matching fs.ErrInvalid. On Windows a start that names a device or a pipe, not a path
// on a drive or a volume, is refused before any look, matching fs.ErrInvalid and ErrOutside, read as
// given and again once absolute, as Go takes a \??\ path for one on the working drive. A folder
// without marker, or without a folder of the marker's path (.app of .app/pin.yaml), sends the walk
// up; any other error stops it and is returned, so a folder that cannot be read is never taken for
// one with no marker. A name the walk comes to that is there and is no folder, a file or a link to
// one, stops the walk, refused as an *fs.PathError naming it, matching syscall.ENOTDIR and not
// fs.ErrNotExist, on every system alike: a folder of the walk, as when start is a file or
// runs through one (<dir>/a-file/b), and a folder of the marker's path in a folder the walk asks
// (<dir>/.app a file where .app/pin.yaml needs a folder), a broken marker, never walked past to a
// marker above it. Linux and macOS answer a look below a file "not a folder", Windows "not there",
// so where a look fails so, Nearest asks the names on its way itself. A file above top is not asked.
// top is the last folder asked, "" the volume's top (/, C:\, \\host\share\). A top that is not start
// or above it, spelled as the walk spells it once absolute (on Windows in the same case too), is
// refused before any look, matching ErrOutside. With no marker, an *fs.PathError naming marker,
// matching fs.ErrNotExist. The answer is not judged: a marker in a folder another account owns or
// may write is found like any other (git's CVE-2022-24765). A caller that will confine reads and
// writes to it hands it to trust.Path(dir, trust.Folder, who) first, or names a top it trusts.
func Nearest(start, marker, top string) (string, error) { return nearest(start, marker, top, sysLstat) }

func nearest(start, marker, top string, look func(string) (fs.FileInfo, error)) (string, error) {
	name, err := Local(marker)
	if err == nil && marker == "" {
		err = fmt.Errorf("an empty marker names no file: %w", ErrOutside)
	}
	if err != nil {
		return "", err
	}
	if err := notDevice("nearest", start); err != nil {
		return "", err
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	if err := notDevice("nearest", dir); err != nil {
		return "", err
	}
	walk := []string{dir}
	for up := filepath.Dir(dir); up != dir; up = filepath.Dir(dir) {
		dir = up
		walk = append(walk, dir)
	}
	if top != "" {
		if walk, err = upTo(walk, top); err != nil {
			return "", err
		}
	}
	sure := false // every folder left to walk is a folder, as the system walked through each to a look
	for _, d := range walk {
		fi, err := look(filepath.Join(d, name))
		if err == nil && fi.Mode().Type()&(fs.ModeNamedPipe|fs.ModeDevice|fs.ModeCharDevice|fs.ModeSocket) != 0 {
			return "", &fs.PathError{Op: "nearest", Path: filepath.Join(d, name), Err: fmt.Errorf("the marker is a pipe, a device or a socket, no file or folder: %w", fs.ErrInvalid)}
		}
		if err == nil {
			return d, nil
		}
		if sure, err = past(d, name, err, sure, look); err != nil {
			return "", err
		}
	}
	return "", &fs.PathError{Op: "nearest", Path: marker, Err: fs.ErrNotExist}
}

// past is the walk's step up from d, where the look of name failed with miss: miss, when it is
// not "not there" or "not a folder"; a file on d's way or in name's path in d, by aFolder's error;
// and whether every folder left to walk is a folder (sure, as before it, once true).
func past(d, name string, miss error, sure bool, look func(string) (fs.FileInfo, error)) (bool, error) {
	if !errors.Is(miss, fs.ErrNotExist) && !errors.Is(miss, errNotDir) {
		return sure, miss
	}
	if !throughName(miss) {
		// The system came to a missing name through folders alone: none on d's way is a file,
		// nor on its folders' above, and no folder of the marker's path in d is one.
		return true, nil
	}
	if !sure {
		if ok, err := aFolder(d, "on the way to the start", look); err != nil || !ok {
			return false, err
		}
	}
	return true, innerFolders(d, name, look)
}

// innerFolders refuses, in d, a folder, the first folder of name's path, from the top, that is there
// and is no folder, by aFolder's error; it is nil at the first that is not there, or when each is a
// folder.
func innerFolders(d, name string, look func(string) (fs.FileInfo, error)) error {
	var inner []string
	for p := filepath.Dir(name); p != "."; p = filepath.Dir(p) {
		inner = append(inner, p)
	}
	for _, p := range slices.Backward(inner) {
		ok, err := aFolder(filepath.Join(d, p), "in the marker's path", look)
		if err != nil || !ok {
			return err
		}
	}
	return nil
}

// aFolder is whether d, a name whose look below it failed through a name that may not be a folder,
// is a folder or a link to one (true), or is not there or lies below a name that is not a folder
// (false). When d is there and is no folder, a file or a link to one, its error is an
// *fs.PathError naming d, saying it is so where, a noFolderOnTheWay; any other failed look's error is
// returned.
func aFolder(d, where string, look func(string) (fs.FileInfo, error)) (bool, error) {
	fi, err := look(d)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || throughName(err) {
			return false, nil
		}
		return false, err
	}
	if !fi.IsDir() && fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		// A trailing separator has the look follow the link, as the walk through it did.
		if fi, err = look(d + string(filepath.Separator)); errors.Is(err, fs.ErrNotExist) {
			return false, nil
		} else if err != nil && !throughName(err) {
			return false, err
		}
	}
	if err == nil && fi.IsDir() {
		return true, nil
	}
	return false, &fs.PathError{Op: "nearest", Path: d, Err: noFolderOnTheWay(where)}
}

// noFolderOnTheWay is the refusal of a name that is there and is no folder, said where. It matches
// syscall.ENOTDIR and wraps nothing, so it never matches fs.ErrNotExist: on Windows ENOTDIR is
// ERROR_PATH_NOT_FOUND, which does.
type noFolderOnTheWay string

func (w noFolderOnTheWay) Error() string { return "it is " + string(w) + " and is not a folder" }

// Is matches syscall.ENOTDIR alone.
func (noFolderOnTheWay) Is(target error) bool { return target == errNotDir }

// upTo cuts walk, start's folders from it up, after top, or refuses top as not among them.
func upTo(walk []string, top string) ([]string, error) {
	stop, err := filepath.Abs(top)
	if err != nil {
		return nil, err
	}
	for i, d := range walk {
		if d == stop {
			return walk[:i+1], nil
		}
	}
	return nil, &fs.PathError{Op: "nearest", Path: top, Err: fmt.Errorf("it is not %s or a folder above it: %w", walk[0], ErrOutside)}
}
