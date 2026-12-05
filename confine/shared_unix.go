//go:build unix

package confine

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// linkCount is the count of names the volume reports for the file of info, its st_nlink.
func linkCount(_ *os.File, info fs.FileInfo) (int, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, errors.New("this system's stat holds no count of names")
	}
	return countOf(uint64(st.Nlink)), nil // uint16 on macOS, uint32 or uint64 elsewhere
}

// noWait opens a pipe at the name with no wait for its other end, so an open never hangs on one
// swapped in.
const noWait = syscall.O_NONBLOCK

// folderOnly opens a folder alone: anything else at the name is refused at the open, never opened,
// so a device there is not touched (ENOTDIR, which openedNotFolder knows).
const folderOnly = syscall.O_DIRECTORY

func openedNotFolder(err error) bool { return errors.Is(err, syscall.ENOTDIR) }

// uidOf is the owner of what fi describes.
func uidOf(fi fs.FileInfo) (int, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return -1, false
	}
	return int(st.Uid), true
}

// listedAs is nothing: a folder here has no list, fresh holds it to its owner by uid, and
// folderMode sets its mode, MkdirShared's 0o755 as Mkdir's perm, after folderGroup its group.
func listedAs(*os.File, string, walk) error { return nil }

// heldPerm is nothing: a folder here holds any nine permission bits.
func heldPerm(fs.FileMode) error { return nil }

// newFolderHeld makes part in cur, w's perm less the umask until folderMode sets it exactly, and
// holds nothing: mkdirat answers no handle to the folder it made. Where w has a group, the folder
// is made with the owner's bits of perm alone, so no group bit is set before folderGroup gives it
// the group. Every volume here keeps a mode, so w's listless is not read, and has no list, so its
// kind is not.
func newFolderHeld(cur *os.Root, part string, w walk) (*os.File, error) {
	perm := w.perm
	if w.group != nil {
		perm &= 0o700
	}
	return nil, cur.Mkdir(part, perm)
}

// folderMode sets perm exactly on the folder f, keeping a setgid bit it took from the one above.
func folderMode(f *os.File, held fs.FileInfo, perm fs.FileMode) error {
	return f.Chmod(perm | held.Mode()&fs.ModeSetgid)
}

// flushRoot flushes the folder r is, so a folder made in it survives a power cut.
func flushRoot(r *os.Root) error {
	d, err := r.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// retried is op, tried once: nothing here refuses the removal of a file another process holds, and
// a folder is empty once the names in it are removed.
func retried(op func() error, _ func() bool) error { return op() }

// nothingLive is false: a name removed here is gone at once, however it is held.
func nothingLive(*os.Root, string, fs.FileInfo, string) bool { return false }

// heldPast is err: a removal here is never refused for a file held open.
func heldPast(err error) error { return err }

// deniedGone is false: a name removed here is gone at once, however it is held, and a denial is
// never a name's going.
func deniedGone(*os.Root, string, error) bool { return false }
