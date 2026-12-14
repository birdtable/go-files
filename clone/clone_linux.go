package clone

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; a file's access time is in its *syscall.Stat_t, which os.FileInfo.Sys gives
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; FICLONE is unix.IoctlFileClone
)

// keptMode is the part of a mode the walk sets on each file and folder it makes: permission bits
// and sticky. setuid and setgid are off, as clonefile turns them off on a file and a folder alike.
const keptMode = fs.ModePerm | fs.ModeSticky

// tree makes dst with an exclusive Mkdir in a root held on its parent, opens it as a root of its own
// and holds it to be the folder made, then walks src into it. On any failure after that it empties
// dst through that root and removes it, and nothing else.
func tree(ctx context.Context, src, dst string) error {
	return treeReached(ctx, src, dst, func() {})
}

// treeReached is tree, with made run between dst's Mkdir and its open, where a test swaps it.
func treeReached(ctx context.Context, src, dst string, made func()) (err error) {
	if err := check(src, dst); err != nil {
		return err
	}
	from, err := openHeld(src)
	if err != nil {
		return err
	}
	defer from.Close() //nolint:errcheck // read only; nothing is written through it
	parent, err := os.OpenRoot(filepath.Dir(dst))
	if err != nil {
		return fmt.Errorf("clone: dst's parent: %w", err)
	}
	defer parent.Close() //nolint:errcheck // read only; dst is made in it and nothing is written to it after
	base := filepath.Base(dst)
	if err := parent.Mkdir(base, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("clone: %s: %w", dst, fs.ErrExist)
		}
		return fmt.Errorf("clone: %w", err)
	}
	made()
	to, err := parent.OpenRoot(base)
	if err != nil {
		return fmt.Errorf("clone: %s, made and then opened: %w; nothing is cloned into it or removed", dst, err)
	}
	if err := isMade(parent, base, to); err != nil {
		return errors.Join(fmt.Errorf("clone: %s is not the folder Tree made, so nothing is cloned into it or removed: %w", dst, err), to.Close())
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, removeMade(parent, base, to))
		}
		if cerr := to.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("clone: %w", cerr)
		}
	}()
	w := walk{ctx: ctx, from: from, to: to}
	return w.folder(".")
}

// openHeld opens the folder src as a root and holds it to be the folder at src, not one a link put
// there since check looked reaches.
func openHeld(src string) (*os.Root, error) {
	from, err := os.OpenRoot(src)
	if err != nil {
		return nil, fmt.Errorf("clone: %w", err)
	}
	held, err := from.Stat(".")
	if err == nil {
		var at fs.FileInfo
		if at, err = os.Lstat(src); err == nil && (!at.IsDir() || !os.SameFile(held, at)) {
			err = fmt.Errorf("%s is no longer the folder that was looked at", src)
		}
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("clone: %w", err), from.Close())
	}
	return from, nil
}

// isMade holds the root to, opened at base in parent, to be the folder tree made there: still a
// folder at base, not a link, this account's, and empty. One swap passes, as confine.Mkdir says it
// does on Unix: an empty folder of this account's renamed in at base, by an account that may write
// parent, which nothing tells from the folder made.
func isMade(parent *os.Root, base string, to *os.Root) error {
	held, err := to.Stat(".")
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	at, err := parent.Lstat(base)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if !at.IsDir() {
		return fmt.Errorf("a %s is at its name", kind(at.Mode()))
	}
	if !os.SameFile(held, at) {
		return errors.New("the folder opened is not the one at its name")
	}
	if st, ok := held.Sys().(*syscall.Stat_t); !ok || int64(st.Uid) != int64(os.Geteuid()) { //nolint:forbidigo // arch.ports.24: go-files is the platform library; a folder Tree made is this account's, and one that is not was swapped in
		return errors.New("it is not this account's")
	}
	dir, err := to.Open(".")
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	names, err := dir.Readdirnames(1)
	if cerr := dir.Close(); err == nil || errors.Is(err, io.EOF) {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if len(names) != 0 {
		return errors.New("it holds names")
	}
	return nil
}

// walk clones one tree from one root into another.
type walk struct {
	ctx      context.Context
	from, to *os.Root
}

// folder clones the contents of the folder name, which is made in to already, then sets its mode
// as from's. Its times are left as the walk made them, as clonefile leaves a folder's.
func (w walk) folder(name string) error {
	dir, err := w.from.Open(name)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	entries, err := dir.ReadDir(-1)
	if cerr := dir.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("clone: %s: %w", name, err)
	}
	for _, e := range entries {
		if err := w.ctx.Err(); err != nil {
			return fmt.Errorf("clone: %w", err)
		}
		if err := w.entry(path.Join(name, e.Name())); err != nil {
			return err
		}
	}
	info, err := w.from.Lstat(name)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if err := w.to.Chmod(name, info.Mode()&keptMode); err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	return nil
}

// entry clones the one entry name, whatever it is.
func (w walk) entry(name string) error {
	info, err := w.from.Lstat(name)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	switch m := info.Mode(); {
	case m.IsDir():
		if err := w.to.Mkdir(name, 0o700); err != nil {
			return fmt.Errorf("clone: %w", err)
		}
		return w.folder(name)
	case m&fs.ModeSymlink != 0:
		target, err := w.from.Readlink(name)
		if err != nil {
			return fmt.Errorf("clone: %w", err)
		}
		if err := w.to.Symlink(target, name); err != nil {
			return fmt.Errorf("clone: %w", err)
		}
		return nil
	case m.IsRegular():
		if err := w.file(name, info); err != nil {
			return err
		}
		return w.finish(name, info)
	default:
		return fmt.Errorf("clone: %s is a %s, which has no clone", name, kind(m))
	}
}

// file clones the regular file name, which info is the Lstat of, with FICLONE. It opens name without
// blocking, so a FIFO swapped in does not hold it, and holds what it opened to be the file info
// looked at: a regular file, the same one, not a link's target or anything swapped in since.
func (w walk) file(name string, info fs.FileInfo) (err error) {
	in, err := w.from.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	defer in.Close() //nolint:errcheck // read only; nothing is written through it
	opened, err := in.Stat()
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(opened, info) {
		return fmt.Errorf("clone: %s changed between its look and its open", name)
	}
	out, err := w.to.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	defer func() {
		if cerr := out.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("clone: %w", cerr)
		}
	}()
	if err := unix.IoctlFileClone(int(out.Fd()), int(in.Fd())); err != nil {
		return fmt.Errorf("clone: FICLONE %s: %w", name, noClone(err))
	}
	return nil
}

// finish sets the kept mode and the times of the regular file name in to as info's.
func (w walk) finish(name string, info fs.FileInfo) error {
	if err := w.to.Chmod(name, info.Mode()&keptMode); err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	atime := info.ModTime()
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		atime = time.Unix(st.Atim.Unix())
	}
	if err := w.to.Chtimes(name, atime, info.ModTime()); err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	return nil
}

// removeMade empties to, the folder tree made at base in parent, through to itself, opening each of
// its folders to its owner first, so a folder whose mode was set without write is emptied too. No
// symlink is followed. It then removes base from parent only if base is still that folder, empty.
func removeMade(parent *os.Root, base string, to *os.Root) error {
	var errs []error
	errs = append(errs, fs.WalkDir(to.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			err = to.Chmod(name, 0o700)
		}
		if err != nil {
			errs = append(errs, err)
		}
		return nil
	}))
	entries, err := fs.ReadDir(to.FS(), ".")
	errs = append(errs, err)
	for _, e := range entries {
		errs = append(errs, to.RemoveAll(e.Name()))
	}
	if err := isMade(parent, base, to); err != nil {
		errs = append(errs, fmt.Errorf("%s left as it is: %w", base, err))
	} else {
		errs = append(errs, parent.Remove(base))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("clone: removing what it made: %w", err)
	}
	return nil
}
