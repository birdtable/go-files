package clone

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; clonefile(2) is unix.Clonefile
)

// tree clones src to dst with one clonefile call. clonefile creates dst exclusively, so a dst made
// since Tree's look is refused with EEXIST and left as it is. Where clonefile fails having made a
// dst, tree removes it.
func tree(ctx context.Context, src, dst string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if err := check(src, dst); err != nil {
		return err
	}
	err := unix.Clonefile(src, dst, unix.CLONE_NOFOLLOW|unix.CLONE_NOOWNERCOPY)
	if err == nil {
		return nil
	}
	if errors.Is(err, unix.EEXIST) {
		return fmt.Errorf("clone: %s: %w", dst, fs.ErrExist)
	}
	err = fmt.Errorf("clone: clonefile %s to %s: %w", src, dst, noClone(err))
	if _, lerr := os.Lstat(dst); lerr == nil {
		return errors.Join(err, os.RemoveAll(dst))
	}
	return err
}
