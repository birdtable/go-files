package confine

import "golang.org/x/sys/unix"

// linkRefused is an open's refusal of a link with O_NOFOLLOW: EMLINK on FreeBSD, tested before
// O_DIRECTORY's ENOTDIR.
const linkRefused = unix.EMLINK
