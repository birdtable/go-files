package clone

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; a file's access time is in its *syscall.Stat_t, which os.FileInfo.Sys gives
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; FICLONE is unix.IoctlFileClone
)

// keptMode is the part of a mode the walk sets on each file and folder it makes: permission bits
// and sticky. setuid and setgid are off, as clonefile turns them off on a file and a folder alike.
const keptMode = fs.ModePerm | fs.ModeSticky

// tree makes dst with an exclusive Mkdir and walks src into it. On any failure it removes dst, which
// it alone made.
func tree(ctx context.Context, src, dst string) (err error) {
	if err := os.Mkdir(dst, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("clone: %s: %w", dst, fs.ErrExist)
		}
		return fmt.Errorf("clone: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, removeMade(dst))
		}
	}()
	from, err := os.OpenRoot(src)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	defer from.Close() //nolint:errcheck // read only; nothing is written through it
	to, err := os.OpenRoot(dst)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	w := walk{ctx: ctx, from: from, to: to}
	err = w.folder(".")
	if cerr := to.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("clone: %w", cerr)
	}
	return err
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
		if err := w.file(name); err != nil {
			return err
		}
		return w.finish(name, info)
	default:
		return fmt.Errorf("clone: %s is a %s, which has no clone", name, kind(m))
	}
}

// file clones the regular file name with FICLONE.
func (w walk) file(name string) (err error) {
	in, err := w.from.Open(name)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	defer in.Close() //nolint:errcheck // read only; nothing is written through it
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

// removeMade removes dst, which tree made, opening each of its folders to its owner first, so a
// folder whose mode was set without write is emptied too. The walk goes through an os.Root at dst
// and follows no symlink.
func removeMade(dst string) error {
	var errs []error
	if root, err := os.OpenRoot(dst); err != nil {
		errs = append(errs, err)
	} else {
		walked := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				err = root.Chmod(name, 0o700) //nolint:gosec // G302: a folder is emptied only with its write and search bits, and only its owner gets them
			}
			if err != nil {
				errs = append(errs, err)
			}
			return nil
		})
		errs = append(errs, walked, root.Close())
	}
	if err := os.RemoveAll(dst); err != nil {
		return fmt.Errorf("clone: removing what it made: %w", errors.Join(append(errs, err)...))
	}
	return nil
}
