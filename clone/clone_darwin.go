package clone

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; clonefile(2) is unix.Clonefile
)

// tree clones src to dst with one clonefile call. clonefile creates dst exclusively, so a dst made
// since Tree's look is refused with EEXIST and left as it is. tree removes nothing on a failure:
// clonefile makes the clone or nothing, and what is at dst's name after it failed is not tree's.
func tree(ctx context.Context, src, dst string) error {
	return treeReached(ctx, src, dst, func() {})
}

// treeReached is tree, with failed run after a clonefile that failed, where a test puts a folder at
// dst.
func treeReached(ctx context.Context, src, dst string, failed func()) error {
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
	failed()
	if errors.Is(err, unix.EEXIST) {
		return fmt.Errorf("clone: %s: %w", dst, fs.ErrExist)
	}
	return fmt.Errorf("clone: clonefile %s to %s: %w", src, dst, noClone(err))
}
