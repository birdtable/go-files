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
	return treeReached(ctx, src, dst, reached{})
}

// reached holds the points where a test reaches into tree; a nil one does nothing.
type reached struct {
	made   func()            // between dst's Mkdir and its open, where a test swaps dst
	looked func(name string) // between the Lstat of src's folder name and its open, where a test swaps it
}

// treeReached is tree, with r's points run where they say.
func treeReached(ctx context.Context, src, dst string, r reached) error {
	if err := check(src, dst); err != nil {
		return err
	}
	return treeChecked(ctx, src, dst, r)
}

// treeChecked is treeReached once check has passed, which a test calls to reach the walk's own
// refusal of dst as a folder of src.
func treeChecked(ctx context.Context, src, dst string, r reached) (err error) {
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
	if r.made != nil {
		r.made()
	}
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
	made, err := to.Stat(".")
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	w := walk{ctx: ctx, to: to, dst: made, looked: r.looked}
	return w.folder(from, ".")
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

// walk clones one tree into the root to. Each folder of src is walked through a root of its own,
// held to be the folder looked at, so no name of src is looked up through more than one folder;
// to's names are dst's, which only this account may enter until the walk ends.
type walk struct {
	ctx    context.Context
	to     *os.Root
	dst    fs.FileInfo       // the folder Tree made, which the walk refuses to enter as a folder of src
	looked func(name string) // reached.looked
}

// folder clones the contents of the folder from holds into name in to, made already, then sets
// name's mode as the held folder's own, read through from and never by name. Its times are left as
// the walk made them, as clonefile leaves a folder's.
func (w walk) folder(from *os.Root, name string) error {
	dir, err := from.Open(".")
	if err != nil {
		return fmt.Errorf("clone: %s: %w", name, err)
	}
	held, err := dir.Stat()
	var entries []fs.DirEntry
	if err == nil {
		entries, err = dir.ReadDir(-1)
	}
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
		if err := w.entry(from, name, e.Name()); err != nil {
			return err
		}
	}
	if err := w.to.Chmod(name, held.Mode()&keptMode); err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	return nil
}

// entry clones the one entry base of the folder from holds, which is the folder dir, whatever it is.
func (w walk) entry(from *os.Root, dir, base string) error {
	name := path.Join(dir, base)
	info, err := from.Lstat(base)
	if err != nil {
		return fmt.Errorf("clone: %s: %w", name, err)
	}
	switch m := info.Mode(); {
	case m.IsDir():
		sub, err := w.openFolder(from, name, base, info)
		if err != nil {
			return err
		}
		defer sub.Close() //nolint:errcheck // read only; nothing is written through it
		if err := w.to.Mkdir(name, 0o700); err != nil {
			return fmt.Errorf("clone: %w", err)
		}
		return w.folder(sub, name)
	case m&fs.ModeSymlink != 0:
		target, err := from.Readlink(base)
		if err != nil {
			return fmt.Errorf("clone: %s: %w", name, err)
		}
		if err := w.to.Symlink(target, name); err != nil {
			return fmt.Errorf("clone: %w", err)
		}
		return nil
	case m.IsRegular():
		if err := w.file(from, name, base, info); err != nil {
			return err
		}
		return w.finish(name, info)
	default:
		return fmt.Errorf("clone: %s is a %s, which has no clone", name, kind(m))
	}
}

// openFolder opens base, the folder name of src that info is the Lstat of, in from as a root of its
// own, and holds it to be that folder: a folder, the same one, not a link's target or anything
// swapped in since its look. It refuses the folder Tree made, dst, met as a folder of src.
func (w walk) openFolder(from *os.Root, name, base string, info fs.FileInfo) (*os.Root, error) {
	if os.SameFile(info, w.dst) {
		return nil, fmt.Errorf("clone: %s in src is dst itself, which the walk would clone into itself", name)
	}
	if w.looked != nil {
		w.looked(name)
	}
	sub, err := from.OpenRoot(base)
	if err != nil {
		return nil, fmt.Errorf("clone: %s: %w", name, err)
	}
	opened, err := sub.Stat(".")
	if err == nil && (!opened.IsDir() || !os.SameFile(opened, info)) {
		err = fmt.Errorf("%s changed between its look and its open", name)
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("clone: %w", err), sub.Close())
	}
	return sub, nil
}

// file clones the regular file base of the folder from holds, name in dst, which info is the Lstat
// of, with FICLONE. It opens base without blocking, so a FIFO swapped in does not hold it, and holds
// what it opened to be the file info looked at: a regular file, the same one, not a link's target or
// anything swapped in since.
func (w walk) file(from *os.Root, name, base string, info fs.FileInfo) (err error) {
	in, err := from.OpenFile(base, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("clone: %s: %w", name, err)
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
