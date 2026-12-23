//go:build unix || windows

package appdirs

import (
	"os"
	"path/filepath"
	"slices"
)

// Roots is a set of folders, each in every spelling TempRoots found for it. The zero Roots holds
// nothing.
type Roots struct{ dirs []string }

// TempRoots is the temp folders of this system and of this account, as this process is told them:
// os.TempDir everywhere; /tmp and /var/tmp on Unix, with /var/folders on macOS, which holds each
// account's own; and the system's Temp folder on Windows. Each is there as written and with its
// links resolved, as /private/tmp for macOS's /tmp, and on Windows each of those in its long and its
// 8.3 form too. It reads the disk once, at the call. A folder that is not there, or whose links do
// not resolve, is there as written, and no error. An os.TempDir that is not absolute, as a relative
// TMPDIR gives, is left out.
func TempRoots() Roots { return rootsOf(append([]string{os.TempDir()}, systemTemps()...)...) }

// rootsOf is TempRoots of the folders dirs.
func rootsOf(dirs ...string) Roots {
	var r Roots
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, s := range spellings(filepath.Clean(dir)) {
			if !slices.Contains(r.dirs, s) {
				r.dirs = append(r.dirs, s)
			}
		}
	}
	return r
}

// Holds is whether the absolute path p is below one of the folders, by its text alone. The folder
// itself, a relative path and an empty one are not, nor is a name that only starts as a folder's
// does, as /tmpfoo. Each . and .. of p is worked out in the text first, so /tmp/../etc/hosts is not
// below /tmp. On Windows upper and lower case are one, and / is \. It reads no disk, so its answer
// is the same once the folder is gone.
//
// It says where a path is written to be, as for a report or a default, and decides nothing about
// safety: a link below a temp folder may lead anywhere, and any account may write in /tmp. What a
// path leads to, and who can change it, is trust's to judge, and confine's to hold a program to.
func (r Roots) Holds(p string) bool {
	if !filepath.IsAbs(p) {
		return false
	}
	p = filepath.Clean(p)
	for up := filepath.Dir(p); up != p; p, up = up, filepath.Dir(up) {
		if slices.ContainsFunc(r.dirs, func(dir string) bool { return sameText(dir, up) }) {
			return true
		}
	}
	return false
}

// Dirs is every folder Holds answers by, in every spelling TempRoots kept, in the order it found
// them and each spelling once, in a slice of the caller's own at each call. The zero Roots gives
// none. It reads no disk.
//
// It is for showing, as in a report or an error that says which folders count as temporary. One
// folder may be there more than once, as /tmp and /private/tmp on macOS or in its long and its 8.3
// form on Windows, so the count is not a count of folders, and one that is not there is listed as
// written. Whether a path is below one is Holds' to answer, which knows the system's upper and lower
// case, and not a comparison of the caller's. No folder here is this account's alone, so none is one
// to empty or to trust.
func (r Roots) Dirs() []string { return slices.Clone(r.dirs) }
