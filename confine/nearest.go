package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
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
// without marker, or whose marker's inner name is not a folder, sends the walk up; any other error
// stops it and is returned, so a folder that cannot be read is never taken for one with no marker.
// A folder of the walk that is there and is no folder, a file or a link to one, as when start is
// a file or runs through one (<dir>/a-file/b), stops the walk at the first the walk comes to,
// refused as an *fs.PathError naming it, matching syscall.ENOTDIR as Resolve's answer does, on
// every system alike: Linux and macOS answer a look below a file "not a folder", Windows "not
// there", so where a look fails so, Nearest asks the folder itself. A file above top is not asked.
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
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errNotDir) {
			return "", err
		}
		switch {
		case sure:
		case !throughName(err):
			sure = true // the system came to a missing name through folders alone, so none above is a file
		default:
			if sure, err = aFolder(d, look); err != nil {
				return "", err
			}
		}
	}
	return "", &fs.PathError{Op: "nearest", Path: marker, Err: fs.ErrNotExist}
}

// aFolder is whether d, a folder of the walk whose look failed through a name that may not be a
// folder, is a folder or a link to one (true), or is not there or lies below a name that is not
// a folder (false), so the walk goes up and asks again. When d is there and is no folder, a file
// or a link to one, its error is an *fs.PathError naming d, matching errNotDir, as Resolve's
// answer for a path through a file; any other failed look's error is returned.
func aFolder(d string, look func(string) (fs.FileInfo, error)) (bool, error) {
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
	return false, &fs.PathError{Op: "nearest", Path: d, Err: fmt.Errorf("it is on the way to the start and is not a folder: %w", errNotDir)}
}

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
