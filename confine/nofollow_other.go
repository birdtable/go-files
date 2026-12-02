//go:build unix && !freebsd && !netbsd

package confine

import "golang.org/x/sys/unix"

// linkRefused is an open's refusal of a link with O_NOFOLLOW: ELOOP, as POSIX names it.
const linkRefused = unix.ELOOP
