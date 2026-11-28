package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/unix"
)

// errFinalNotFolder is Final's refusal on macOS of anything but a folder: F_GETPATH answers
// whichever of a file's names any process looked at last, which may be in another folder than the
// path's, and a second name linked, looked at and unlinked between any two reads is told by no
// count of names, so the answer is no key for a file.
var errFinalNotFolder = fmt.Errorf("it is not a folder, and macOS names a file by whichever of its names was looked at last, which no count of names can rule out: %w", errors.ErrUnsupported)

// finalType is whether t, fstatfs's type name, is a file system Final answers on, on macOS: apfs,
// which gives a folder no second name and answers a name's stored spelling. On any other, HFS+,
// where a folder may have one, as a Time Machine disk's folders do, a network share, a FUSE volume,
// or a type not listed, F_GETPATH may name a folder, and all beneath it, by whichever of its names
// any process looked at last; msdos and exfat answer the spelling a name was first looked up by
// since it entered the cache, not the stored one. APFS keeps its promises as the system writes it;
// a volume whose bytes another account wrote is judged with trust.Path first, as Final's doc says.
func finalType(t string) bool {
	return t == "apfs"
}

// finalVolumes refuses f, the file Final opened, unless its volume and the volume of every folder
// of name, the answer, up to /, are apfs, a finalType: a volume mounted beneath a folder with a second
// name is named through it, so the answer is no key unless every volume on the way is listed. A
// volume that cannot be read is refused too.
func finalVolumes(f *os.File, name string) error {
	conn, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var st unix.Statfs_t
	var callErr error
	if err := conn.Control(func(fd uintptr) { callErr = unix.Fstatfs(int(fd), &st) }); err != nil {
		return err
	}
	for at := "what it opened"; ; {
		if callErr != nil {
			return fmt.Errorf("the volume of %s cannot be read (%v): %w", at, callErr, errors.ErrUnsupported) //nolint:errorlint // the cause is shown, never matched
		}
		if t := unix.ByteSliceToString(st.Fstypename[:]); !finalType(t) {
			return fmt.Errorf("%s is on a volume of type %q, and macOS answers a name only on apfs, which gives a folder no second name and answers its stored spelling: %w", at, t, errors.ErrUnsupported)
		}
		if name == "/" {
			return nil
		}
		name = filepath.Dir(name)
		at = name + ", a folder of the name answered"
		callErr = unix.Statfs(name, &st)
		for errors.Is(callErr, unix.EINTR) {
			callErr = unix.Statfs(name, &st)
		}
	}
}

// finalHeld refuses held, the file Final opened, read after its name, unless it is a folder:
// finalVolumes answers only on apfs, which gives a folder no second name, and a file's names are
// ruled out by no count, read before the name or after it. openFinal's O_DIRECTORY opens a folder
// alone, so nothing reaches this refusal: it is a second fence, kept should the open ever let
// something else through.
func finalHeld(held fs.FileInfo) error {
	if !held.IsDir() {
		return errFinalNotFolder
	}
	return nil
}

// finalFlags opens a folder for its name alone: O_DIRECTORY opens nothing but a folder, so a FIFO,
// a device, a file or a link at the last name is refused by the lookup, ENOTDIR, before anything is
// opened, and a FIFO's writer waiting for a reader is not let through, nor a device's own open run;
// O_EVTONLY asks for neither reading nor writing, though the kernel still wants read access, so a
// folder this account may not read is EACCES; O_SYMLINK keeps a link at the last name from being
// followed, so O_DIRECTORY refuses it as no folder; O_NONBLOCK and O_NOCTTY are kept for what the
// open does not touch.
const finalFlags = unix.O_DIRECTORY | unix.O_EVTONLY | unix.O_SYMLINK | unix.O_NONBLOCK | unix.O_NOCTTY | unix.O_CLOEXEC

// openFinal opens path, a folder, for its name alone, following no link at its last name. A last
// name that is there and no folder, which O_DIRECTORY refused, is errFinalNotFolder, as an lstat of
// path tells; a folder of the path that is none keeps the system's ENOTDIR.
func openFinal(path string) (*os.File, error) {
	fd, err := unix.Open(path, finalFlags, 0)
	for errors.Is(err, unix.EINTR) {
		fd, err = unix.Open(path, finalFlags, 0)
	}
	if errors.Is(err, unix.ENOTDIR) {
		var st unix.Stat_t
		lerr := unix.Lstat(path, &st)
		for errors.Is(lerr, unix.EINTR) {
			lerr = unix.Lstat(path, &st)
		}
		if lerr == nil && st.Mode&unix.S_IFMT != unix.S_IFDIR {
			return nil, errFinalNotFolder
		}
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

// finalOf asks the kernel f's name with fcntl's F_GETPATH, into a buffer of MAXPATHLEN bytes.
//
// golang.org/x/sys exports no fcntl that takes a buffer, and a raw system call is refused here, so
// the call goes through FcntlFstore, libSystem's fcntl with a pointer argument: the buffer is
// handed to it as an *Fstore_t, smaller than the buffer and 8-aligned as it is, and F_GETPATH
// writes the name into the buffer behind it.
func finalOf(f *os.File) (string, error) {
	conn, err := f.SyscallConn()
	if err != nil {
		return "", err
	}
	var buf [unix.PathMax / 8]uint64
	var callErr error
	if err := conn.Control(func(fd uintptr) {
		callErr = unix.FcntlFstore(fd, unix.F_GETPATH, (*unix.Fstore_t)(unsafe.Pointer(&buf))) //nolint:gosec // G103: F_GETPATH writes the name into buf, MAXPATHLEN bytes, for the one call
	}); err != nil {
		return "", err
	}
	if callErr != nil {
		return "", callErr
	}
	return unix.ByteSliceToString(unsafe.Slice((*byte)(unsafe.Pointer(&buf)), unix.PathMax)), nil //nolint:gosec // G103: buf's bytes, MAXPATHLEN of them
}
