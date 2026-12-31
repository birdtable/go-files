package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/birdtable/go-files/internal/fileid"
)

const opResolve = "resolve"

// errNotDir is the system's own answer for a name walked through that is not a folder.
var errNotDir error = syscall.ENOTDIR

// maxHops is how many links Resolve follows on one path before it refuses it as a loop: macOS's
// and FreeBSD's own limit, the lowest of the systems' (Linux's is 40, Windows's 63), so no chain
// the system refuses is answered.
const maxHops = 32

// ErrLoop is Resolve's and Below's refusal of a path that passes more than 32 links, as a loop of
// links does. It matches ErrOutside.
var ErrLoop = fmt.Errorf("the path passes more than %d links, as a loop of links does: %w", maxHops, ErrOutside)

// Resolve answers path with every link on it followed, one hop at a time, as the system follows
// them: a symbolic link on every system, and on Windows a junction too, which filepath.EvalSymlinks
// has not followed since Go 1.23. No ownership is judged. path is absolute, clean or not, and is
// taken where the system takes it: on Linux, macOS and the other Unix systems it is walked as
// written, so tree/d/../x, with d a link, is the x beside d's target, and a . or an empty name is
// stepped over; on Windows, which takes a .. by its spelling before it opens anything, it is walked
// as filepath.Clean gives it, so tree\junc\..\x is tree\x, whatever junc is. A device path there
// (\\?\, \??\, \\.\) is taken only clean, as the system takes its names as written, and an unclean
// one is refused, matching fs.ErrInvalid and ErrOutside. A path the system itself refuses, as a
// trailing separator after a file, is refused with the system's own error by the look below.
//
// Each name is looked at with os.Lstat below the part already walked, which has no link left in
// it. A link's target is read with os.Readlink and put in front of the names still to walk, so a
// link among the target's own names is followed too, and a relative target is taken against the
// link's own folder. No path is cleaned before its links are read: on Linux, macOS and the other
// Unix systems a .. in a target goes up from the folder the walk has reached, so d/../x, with d a
// link, is the folder above d's target, then x. On Windows the system takes a .. in a relative
// target by its spelling, against the link's folder, and so does Resolve. A target rooted with no
// drive (\x) is on the link's own volume. On Windows a mount point that names a whole volume
// (\\?\Volume{...}\) is kept as a folder, as the system's path through it is, only where the mount
// manager lists the mount point among that volume's paths; the volume has no other name to answer.
//
// Names below the last one that exists are kept as written, so a link to a missing file answers
// where it leads. A .. among those names is refused with fs.ErrNotExist, as the system cannot walk
// up from a folder that is not there, and a name before the last that is not a folder is an
// *fs.PathError holding syscall.ENOTDIR.
//
// Once the walk ends, the system's own look at path (os.Stat, and on Windows an open of its own that
// asks for identification alone, so a pipe a link leads to learns who the caller is and acts as
// it in nothing) must find the file it finds at the answer, or the path is refused as changed,
// with ErrChanged, which matches ErrOutside: where the answer exists, a link swapped during the
// walk, or a system that follows a link otherwise than the walk, is never answered. Where the
// answer has a missing name, the system's look at path must find nothing too, or it is refused with ErrChanged, a name made there by another process
// while the path was walked among them, and that is all that is checked: the missing tail is
// where the walk leads, not where the system would make a file, and the two differ for a link the walk reads otherwise than the
// system follows it, as a /proc link of a process in another mount namespace.
//
// It refuses, with an *fs.PathError matching ErrOutside: a path that is not absolute (fs.ErrInvalid
// too), on Windows a path that names a device or a pipe, not a path on a drive or a volume (\\.\,
// or \\?\ or \??\ naming neither a drive nor a Volume{GUID}), before anything is opened
// (fs.ErrInvalid too), more than 32 links (ErrLoop), and on Windows a target on a drive with no
// root (C:x), which leads to the drive's working folder, an absolute target with a . or a ..
// among its names, a target with a name that ends in a dot or a space, which the system strips, a
// junction whose target is not absolute, a device path (\\.\), a target on a host's pipes share (an
// NT name under \Device\Mup\ too), and any name there it would look at next, as below a link to the
// host alone, by name before it is opened, and a symbolic link, not relative, whose target is not
// under \??\, which os.Symlink never writes (fs.ErrInvalid too), a target past \\?\ that is not a
// whole volume or names one not mounted at the link, and a reparse point that is neither a link
// nor a junction, never matching fs.ErrNotExist. The answer is a name read now: a link changed
// after the answer is not seen. To act on a file inside a folder, open it with Open.
func Resolve(path string) (string, error) {
	done, rest, err := resolveChecked(path, func() {})
	if err != nil {
		return "", err
	}
	return joinNames(done, rest), nil
}

// ResolveVia is Resolve, with folder called at each folder the walk looks in, once each, in the
// order the walk reaches them: the top of the volume and each folder below it, each link's or
// junction's own folder, each folder a target leads to and each a .. returns to, and last the answer
// where it is a folder. It is not called for the answer where it is any other file or is missing.
// name is the folder as the walk spells it, with no link in it, and info is the Stat of a handle the
// walk holds on it, so os.SameFile compares info with a later look by its file ID and opens nothing
// by name. A folder reached a second time, by any spelling, is not handed out again. Each folder
// handed out is held open until ResolveVia returns, so one removed during the walk keeps its file
// ID, and no folder made after it takes that ID and is passed over as the same folder.
//
// Unlike Resolve's, ResolveVia's walk looks at each name from a handle on the folder it is in,
// opened from the handle of the folder above it, from the top of the volume down, and the folder it
// hands out is the one whose names it read: a folder renamed, or swapped for a link, after the walk
// looked at it and before it went in is refused with ErrChanged, and one changed once the walk is in
// it changes nothing the walk reads, and is refused by the system's look at the end. A host alone,
// \\host\, is neither opened nor handed out, and every refusal of a host's pipes share comes before
// the folder above it is handed out. On Windows a name that ends in a dot or a space is refused,
// matching ErrOutside, as a look from a folder's handle keeps it and one by the Win32 rules strips
// it. On Unix each folder the walk goes into, the answer where it is a folder among them, is held
// open, and what that needs of the caller differs by system: on Linux, with O_PATH, no right on the
// folder at all; on macOS and FreeBSD, with O_SEARCH, the right to search it; on NetBSD and the
// other systems, with no flag to open a folder for search alone, the right to read it. A folder the
// caller lacks that right on is refused with the system's error, matching fs.ErrPermission, where
// Resolve, which only looks at each name, may answer the path. On Linux a folder that is an
// automount point with nothing mounted on it yet is refused with ErrChanged: the walk's look at it
// mounts nothing and reads the trigger itself, and going in mounts it and opens what was mounted,
// another folder. A second call, the mount now up, passes while it stays mounted. A non-nil error
// from folder ends the walk, and ResolveVia answers that error as it is; nothing past that folder
// is looked at. Every refusal of Resolve's holds, and the system's
// own look at path still runs after the last folder, so a caller takes only an answer that comes
// back with a nil error. On a Windows volume whose 64-bit file index reads zero or all-ones, a
// folder is refused with ErrNoFileIndex, as Below refuses one, since os.SameFile cannot tell it
// apart from another.
//
// A folder handed out is a name read then: it may be renamed or replaced after the walk is done,
// and nothing here sees that. A caller that holds the folders, to refuse a path that passed through
// a tree another account or a commit can change, opens each name and compares the open folder's
// Stat with info by os.SameFile, or judges each name with trust.Path.
func ResolveVia(path string, folder func(name string, info fs.FileInfo) error) (string, error) {
	w := &heldWalk{path: path, hand: folder, seam: func(string, string) {}}
	defer w.close()
	done, rest, err := resolveCheckedFollowing(path, w, followAny, func() {})
	if err != nil {
		return "", err
	}
	return joinNames(done, rest), nil
}

// walker is how a walk looks at the names of a path. byName looks by each name's spelling, as
// Resolve, Below and every caller but ResolveVia walk; heldWalk looks from a handle on the folder
// the walk is in, and hands out each folder from its own handle, for ResolveVia.
type walker interface {
	// pass runs before the look at next, the name name, and with "" once every name exists.
	pass(next, name string) error
	// look is os.Lstat's look at next, the name name in the folder the walk is in.
	look(next, name string) (fs.FileInfo, error)
	// readLink is readLink's answer for next, looked at as fi.
	readLink(next, name string, fi fs.FileInfo) (string, bool, error)
	// enter goes into next, looked at as fi, where it is a folder, or where target names the whole
	// volume of a mount point the walk keeps as a folder.
	enter(next, name string, fi fs.FileInfo, target string) error
	// moved is the walk at done after a .. or a hop: a folder above it, or a volume's top.
	moved(done string)
	// close lets go of what the walk holds; the walk's maker calls it, once it has judged where the
	// walk ended.
	close()
}

// byName looks at each name by its spelling, os.Lstat and os.Readlink, by winapi on Windows, with
// looking run before each look.
type byName struct{ looking func(string) }

// named is the walk by name with no hook.
func named() byName { return byName{looking: func(string) {}} }

func (byName) pass(string, string) error { return nil }

func (w byName) look(next, _ string) (fs.FileInfo, error) {
	w.looking(next)
	return sysLstat(next)
}

func (byName) readLink(next, _ string, fi fs.FileInfo) (string, bool, error) {
	return readLink(next, fi)
}

func (byName) enter(string, string, fs.FileInfo, string) error { return nil }
func (byName) moved(string)                                    {}
func (byName) close()                                          {}

// Below answers the name of path in folder, in this system's form, as a root takes it, and "." for
// folder itself. path is resolved as Resolve resolves it, then each folder of the answer, from the
// last up to the top of its volume, is compared with folder by file ID, as os.SameFile compares them,
// never by spelling: an 8.3 short name, another case on a volume that folds case, and a link to
// folder all name folder. The name answered is spelled as the resolved path spells it below the
// folder that matched. A path not in folder is refused with an *fs.PathError matching ErrOutside, and
// so is every refusal of Resolve's. A path the walk follows out of folder matches ErrOutside too where
// the system's own look at it then fails, as on Windows a file link to what is now a folder fails, with
// the system's error wrapped beside it; one that ends in folder, or whose end cannot be judged, is
// refused with the system's error as it is. path is absolute, clean or not, as Resolve takes it. folder
// is absolute and clean, a folder now, and walked as Resolve walks a path before any look by name.
func Below(folder, path string) (string, error) {
	return below(folder, nil, path, false, func(string, string) {})
}

// belowEveryHop is Below, and refuses too, matching ErrOutside, a path whose walk follows a link
// outside folder but one the walk to folder itself follows, as /var on macOS, which the caller
// already trusts in naming folder. A path that leaves folder and comes back is refused, though it
// ends in folder: for a/l -> /elsewhere/hop with hop -> a/real, hop, which another may hold, would
// pick the name answered. Each link is judged by the folder that holds it, by file ID, as Below
// judges the answer, and one of folder's own way passes only as the same link in the same folder,
// each by file ID: a hard link of it in another folder, which another may hold, is refused.
//
// Both walks, to folder and to path, are ResolveVia's: each folder is held open from the one above
// it, each link is looked at and read from its folder's handle, and each link's folder, the folders
// above it and the answer's are judged by the looks of those handles, on Windows by each handle's
// own file index, never by their names. A folder of the walk renamed, or swapped for a link, once it
// is held is not the folder judged, and Windows's refusal of a name that ends in a dot or a space
// holds. held is folder's look by a handle the caller holds on it, as CopyTree's root's, and the
// folder judged is that one, never the folder at folder's name: one renamed aside, and another put
// at its name, holds nothing the walk ends in. On Unix a link is looked at and then read by its name
// in the folder held, two calls, and one of folder's own way passes by the look's file ID, so an
// account that may write the folder holding it may swap the link between them and pick where it
// leads; on Windows a link is read from the look's own handle.
func belowEveryHop(folder string, held fs.FileInfo, path string) (string, error) {
	return below(folder, held, path, true, func(string, string) {})
}

// below is Below, refusing too a walk that follows a link outside folder, as belowEveryHop says,
// where everyHop, with seam run at each step of its held walks, as heldWalk runs it. held, where it
// is not nil, is folder's look by a handle the caller holds, judged in place of a look by its name.
func below(folder string, held fs.FileInfo, path string, everyHop bool, seam func(step, name string)) (string, error) {
	if err := absClean(folder); err != nil {
		return "", err
	}
	var onWay []wayLink // the links the walk to folder follows, where everyHop
	var w walker = named()
	way := followAny
	if everyHop {
		hw := &heldWalk{path: folder, seam: seam}
		defer hw.close()
		w, way = hw, gatherWay(hw, &onWay)
	}
	if _, _, err := resolveCheckedFollowing(folder, w, way, func() {}); err != nil { // notDevice first, in absTaken
		return "", err
	}
	if _, err := absTaken(path); err != nil {
		return "", err
	}
	want := held
	if want == nil {
		var err error
		if want, err = sysStat(folder); err != nil {
			return "", err
		}
	}
	if !want.IsDir() {
		return "", &fs.PathError{Op: opResolve, Path: folder, Err: fmt.Errorf("it is not a folder: %w", fs.ErrInvalid)}
	}
	if err := indexAtPath(folder, want, folder, movedResolve(folder)); err != nil {
		return "", err
	}
	w, followed := named(), followAny
	judge := func(done string) (string, bool, error) { return inFolder(want, done, movedResolve(path)) }
	if everyHop {
		hw := &heldWalk{path: path, seam: seam}
		defer hw.close()
		w, followed = hw, inOrOnWay(hw, want, folder, path, onWay)
		judge = func(done string) (string, bool, error) { return hw.inHeld(want, done) }
	}
	done, rest, err := resolveCheckedFollowing(path, w, followed, func() {})
	if err != nil {
		if done == "" || errors.Is(err, ErrOutside) {
			return "", err
		}
		if _, in, unjudged := judge(done); unjudged == nil && !in {
			err = &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("it is not in %s: %w, and the system's own look at it failed: %w", folder, ErrOutside, err)}
		}
		return "", err
	}
	name, in, err := judge(done)
	switch {
	case err != nil:
		return "", err
	case !in:
		return "", &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("it is not in %s: %w", folder, ErrOutside)}
	}
	if name = joinNames(name, rest); name == "" {
		return ".", nil
	}
	return name, nil
}

// gatherWay is the walk to folder's callback, under hw, that adds each link it follows to onWay,
// with the look of the folder that holds it, by the handle hw holds on it. A link in a folder on a
// volume that gives no file index is left out, as its file ID tells it from no other, so it is never
// taken for one on the way.
func gatherWay(hw *heldWalk, onWay *[]wayLink) func(done, next string, fi fs.FileInfo) error {
	return func(done, _ string, fi fs.FileInfo) error {
		held, err := hw.here(done)
		switch {
		case errors.Is(err, fileid.ErrNoFileIndex):
			return nil
		case err != nil:
			return err
		}
		*onWay = append(*onWay, wayLink{link: fi, folder: held})
		return nil
	}
}

// inOrOnWay is the walk of path's callback, under hw, that lets it follow a link held in the folder
// want is, or in a folder in it, or one of onWay, the same link in the same folder, and refuses any
// other, matching ErrOutside. Each folder is judged by the handle hw holds on it.
func inOrOnWay(hw *heldWalk, want fs.FileInfo, folder, path string, onWay []wayLink) func(done, next string, fi fs.FileInfo) error {
	return func(done, next string, fi fs.FileInfo) error {
		if _, in, err := hw.inHeld(want, done); err != nil || in {
			return err
		}
		held, err := hw.here(done)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(onWay, func(w wayLink) bool { return w.is(fi, held) }) {
			return nil
		}
		return &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("its walk follows the link %s, outside %s, which would pick where it ends: %w", next, folder, ErrOutside)}
	}
}

// inFolder answers whether p, a folder walked to with no link left in it, is the folder want is or
// in it, comparing each folder of p, from p up to the top of its volume, with want by file ID, and
// p's name below the folder that matched. A folder whose file index is not the one looked at is
// refused with moved.
func inFolder(want fs.FileInfo, p string, moved error) (string, bool, error) {
	top := topOf(p)
	for q := p; ; q = up(q, top) {
		got, err := folderLook(q, moved)
		if err != nil {
			return "", false, err
		}
		if os.SameFile(want, got) {
			return strings.TrimLeft(p[len(q):], string(filepath.Separator)), true, nil
		}
		if q == top {
			return "", false, nil
		}
	}
}

// folderLook is the system's look at p, a folder walked to with no link left in it, refused with
// moved where its file index is not the one looked at, and on a Windows volume that gives no file
// index, as an SMB or WebDAV drive, with fileid.ErrNoFileIndex.
func folderLook(p string, moved error) (fs.FileInfo, error) {
	got, err := sysStat(p)
	if err != nil {
		return nil, err
	}
	if err := indexAtPath(p, got, p, moved); err != nil {
		return nil, err
	}
	return got, nil
}

// wayLink is a link the walk to a folder follows, its own look and the look of the folder that
// holds it.
type wayLink struct{ link, folder fs.FileInfo }

// is answers whether link, held in the folder looked at as folder, is w: the same link in the same
// folder, each by file ID, the links' as sameLook compares the held walk's looks. A hard link of w in
// another folder is not w, and another may hold that folder. On Windows a reparse point's file ID is
// read from its handle at the look, not by name here, and each folder's file index is tested by
// heldDir.look, so a link on a volume with none is never w.
func (w wayLink) is(link, folder fs.FileInfo) bool {
	return sameLook(w.link, link) && os.SameFile(w.folder, folder)
}

// resolveChecked is resolveFollowing's walk, which follows every link, then the system's own look at
// path held against the answer. walked runs between the two, so a test of this package swaps a link
// there. Where the walk found nothing at its end, any answer of the system's but fs.ErrNotExist is
// refused as changed.
func resolveChecked(path string, walked func()) (string, []string, error) {
	return resolveCheckedFollowing(path, named(), followAny, walked)
}

// resolveCheckedFollowing is resolveChecked with the walk's looks made by w, so a test of this
// package changes a folder the walk has passed, through byName's looking, and with followed run
// before each link the walk follows, as resolveFollowing runs it. Where the walk reached its end and
// the system's look then failed, the refusal comes with the name of that end, so below judges it; a
// walk refused on its way answers "" for it.
func resolveCheckedFollowing(path string, w walker, followed func(done, next string, fi fs.FileInfo) error, walked func()) (string, []string, error) {
	done, rest, err := resolveFollowing(path, w, followed)
	if err != nil {
		return "", nil, err
	}
	walked()
	changed := &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("%w: the system's own look at it found another file than the walk", ErrChanged)}
	sys, sysErr := sysStat(path)
	if len(rest) > 0 {
		if sysErr == nil {
			return "", nil, changed
		}
		if !errors.Is(sysErr, fs.ErrNotExist) {
			return "", nil, &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("%w: the walk found nothing at its end and the system's own look failed otherwise, as on Windows a file link to what is now a folder fails: %w", ErrChanged, sysErr)}
		}
		return done, rest, nil
	}
	got, err := sysStat(done)
	if errors.Is(sysErr, fs.ErrNotExist) || errors.Is(err, fs.ErrNotExist) {
		return "", nil, changed
	}
	if sysErr != nil || err != nil {
		return done, nil, errors.Join(sysErr, err)
	}
	if !os.SameFile(sys, got) {
		return "", nil, changed
	}
	if err := indexAtPath(path, sys, path, changed); err != nil {
		return done, nil, err
	}
	if err := indexAtPath(done, got, done, changed); err != nil {
		return done, nil, err
	}
	return done, nil, nil
}

// movedResolve is a refusal when a folder on the walk is not the one looked at when its file index is
// read, so a link changed under the walk between the look and the read; it matches ErrChanged.
func movedResolve(path string) error {
	return &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("%w: it was another file when its file index was read", ErrChanged)}
}

// absTaken is path as the system takes it, asTaken's answer, refused unless absolute.
func absTaken(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("it is not an absolute path: %w", errors.Join(fs.ErrInvalid, ErrOutside))}
	}
	if err := notDevice(opResolve, path); err != nil {
		return "", err
	}
	return asTaken(path)
}

// followAny lets the walk follow every link.
func followAny(string, string, fs.FileInfo) error { return nil }

// resolveFollowing walks path one name at a time and answers the part that exists, with no link left
// in it, and the names below it that do not exist, in order. Each look is made by w, w.pass runs
// before each look and once at the end where every name exists, and followed runs before each link
// the walk follows, with the folder done that holds it, its name next and its look fi; an error
// from w.pass or a refusal of followed's ends the walk.
func resolveFollowing(path string, w walker, followed func(done, next string, fi fs.FileInfo) error) (string, []string, error) {
	taken, err := absTaken(path)
	if err != nil {
		return "", nil, err
	}
	s := &walkAt{path: path, w: w, followed: followed, done: topOf(taken)}
	s.todo = names(belowTop(taken, s.done))
	w.moved(s.done)
	for len(s.todo) > 0 {
		rest, missing, err := s.step()
		switch {
		case err != nil:
			return "", nil, err
		case missing:
			return s.done, rest, nil
		}
	}
	if err := w.pass("", ""); err != nil {
		return "", nil, err
	}
	return s.done, nil, nil
}

// walkAt is a walk of path under way: in the folder done, with todo the names still to walk and
// hops the links followed, each first let past by followed.
type walkAt struct {
	path     string
	w        walker
	followed func(done, next string, fi fs.FileInfo) error
	done     string
	todo     []string
	hops     int
}

// step walks the next name of todo, and answers missing, with the names from it on, where it is
// not there.
func (s *walkAt) step() ([]string, bool, error) {
	name := s.todo[0]
	s.todo = s.todo[1:]
	if name == "." || name == ".." {
		s.done = dots(s.done, name)
		s.w.moved(s.done)
		return nil, false, nil
	}
	next := child(s.done, name)
	if err := s.w.pass(next, name); err != nil {
		return nil, false, err
	}
	fi, err := s.w.look(next, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		_, rest, err := notThere(s.done, next, append([]string{name}, s.todo...))
		return rest, err == nil, err
	case err != nil:
		return nil, false, err
	case fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0:
		return nil, false, s.through(next, name, fi)
	}
	if err := throughFile(next, fi, s.todo); err != nil {
		return nil, false, err
	}
	s.done = next
	return nil, false, s.w.enter(next, name, fi, "")
}

// through walks past next, the name name, a link, a junction or another reparse point in the
// folder done: to next where it is kept as a folder, as a whole volume's mount point is, and else
// to where its target leads, one more of hops.
func (s *walkAt) through(next, name string, fi fs.FileInfo) error {
	target, follow, err := s.w.readLink(next, name, fi)
	switch {
	case err != nil:
		return err
	case !follow:
		s.done = next
		return s.w.enter(next, name, fi, target)
	}
	s.hops++
	if err := hopOn(s.path, s.hops, s.done, next, fi, s.followed); err != nil {
		return err
	}
	if s.done, s.todo, err = hop(s.done, next, target, s.todo); err != nil {
		return err
	}
	s.w.moved(s.done)
	return nil
}

// hopOn refuses the walk of path at its hops'th link, the link next in the folder done, looked at
// as fi: past maxHops as a loop, with ErrLoop, and else as followed refuses it.
func hopOn(path string, hops int, done, next string, fi fs.FileInfo, followed func(done, next string, fi fs.FileInfo) error) error {
	if hops > maxHops {
		return &fs.PathError{Op: opResolve, Path: path, Err: ErrLoop}
	}
	return followed(done, next, fi)
}

// dots is where the walk is after name, a . or a .., in the folder done.
func dots(done, name string) string {
	if name == ".." {
		return up(done, topOf(done))
	}
	return done
}

// notThere answers done and rest, the names from the first one not at next on, with each . left
// out. A .. among them is refused with fs.ErrNotExist, as the system walks up from no folder that
// is not there.
func notThere(done, next string, rest []string) (string, []string, error) {
	rest = slices.DeleteFunc(rest, func(n string) bool { return n == "." })
	if slices.Contains(rest, "..") {
		return "", nil, &fs.PathError{Op: opResolve, Path: next, Err: fmt.Errorf("a .. follows a name that is not there, and the system walks up from no missing folder: %w", fs.ErrNotExist)}
	}
	return done, rest, nil
}

// hop answers where the walk goes on from the link at next, in the folder done, with target read
// from it: the folder the walk starts again from, and the names to walk from there.
func hop(done, next, target string, todo []string) (string, []string, error) {
	if pipesShare(target) {
		return "", nil, &fs.PathError{Op: opResolve, Path: next, Err: fmt.Errorf("its target %q is on a host's pipes share, not a path on a drive or a volume: %w", target, errors.Join(fs.ErrInvalid, ErrOutside))}
	}
	vol := filepath.VolumeName(target)
	switch {
	case vol != "" && !filepath.IsAbs(target):
		return "", nil, &fs.PathError{Op: opResolve, Path: next, Err: fmt.Errorf("its target %q is on a drive with no root, which leads to that drive's working folder: %w", target, ErrOutside)}
	case filepath.IsAbs(target):
		top := topOf(target)
		if err := cleanAbs(next, target); err != nil {
			return "", nil, err
		}
		return top, append(names(belowTop(target, top)), todo...), nil
	case target != "" && os.IsPathSeparator(target[0]): // rooted, with no volume, on Windows
		done = topOf(done)
		target = target[1:]
	}
	if bySpelling {
		full := filepath.Join(done, target)
		top := topOf(full)
		return top, append(names(belowTop(full, top)), todo...), nil
	}
	return done, append(names(target), todo...), nil
}

// absClean refuses path unless it is absolute and clean.
func absClean(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return &fs.PathError{Op: opResolve, Path: path, Err: fmt.Errorf("it is not an absolute, clean path: %w", errors.Join(fs.ErrInvalid, ErrOutside))}
	}
	return nil
}

// notDevice refuses path, under op, before anything opens it, where deviceWhy says why, with an
// *fs.PathError matching fs.ErrInvalid and ErrOutside. Any other UNC path is not refused.
func notDevice(op, path string) error {
	if why := deviceWhy(path); why != "" {
		return &fs.PathError{Op: op, Path: path, Err: fmt.Errorf("it %s, not a path on a drive or a volume: %w", why, errors.Join(fs.ErrInvalid, ErrOutside))}
	}
	return nil
}

// deviceWhy says why Windows reads path as no path on a drive or a volume, on a host's pipes share
// (pipesShare, but the pipes' device, \\.\pipe\ and \\?\pipe\, read as a host . or ?) or as a device
// or a pipe (fileid.DevicePath), or "": always "" elsewhere.
func deviceWhy(path string) string {
	switch dev := fileid.DevicePath(path); {
	case pipesShare(path) && (!dev || !strings.EqualFold(strings.TrimRight(names(path[4:])[0], ". "), "pipe")):
		return "is on a host's pipes share"
	case dev:
		return "names a device or a pipe"
	}
	return ""
}

// topOf is the top of path's volume: its volume name and one separator, "/" on Unix.
func topOf(path string) string {
	return filepath.VolumeName(path) + string(filepath.Separator)
}

// names cuts s into its names at every separator, leaving out empty ones.
func names(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == filepath.Separator })
}

// child is name in the folder done.
func child(done, name string) string {
	if strings.HasSuffix(done, string(filepath.Separator)) {
		return done + name
	}
	return done + string(filepath.Separator) + name
}

// up is the folder above done, or top at the top, as the system goes up from it.
func up(done, top string) string {
	if done == top {
		return top
	}
	i := strings.LastIndexByte(done, filepath.Separator)
	if i < len(top) {
		return top
	}
	return done[:i]
}

// joinNames is done with rest below it.
func joinNames(done string, rest []string) string {
	for _, n := range rest {
		if done == "" {
			done = n
			continue
		}
		done = child(done, n)
	}
	return done
}

// belowTop is what of p lies below top, the top of its volume.
func belowTop(p, top string) string { return p[min(len(top), len(p)):] }

// throughFile refuses next, a name that is not a link, when it is not a folder and names are
// still to walk below it, as the system does with ENOTDIR.
func throughFile(next string, fi fs.FileInfo, todo []string) error {
	if !fi.IsDir() && len(todo) > 0 {
		return &fs.PathError{Op: opResolve, Path: next, Err: errNotDir}
	}
	return nil
}
