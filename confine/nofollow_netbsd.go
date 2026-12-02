package confine

import "golang.org/x/sys/unix"

// linkRefused is an open's refusal of a link with O_NOFOLLOW: EFTYPE on NetBSD.
const linkRefused = unix.EFTYPE
