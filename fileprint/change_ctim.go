//go:build aix || dragonfly || illumos || linux || openbsd || solaris

package fileprint

import (
	"syscall" //nolint:depguard // arch.ports.24: fileprint reads a Unix stat's device, inode and change time so a caller names no system call; go-files is the platform library that holds them
	"time"
)

func changed(st *syscall.Stat_t) time.Time { return time.Unix(int64(st.Ctim.Sec), int64(st.Ctim.Nsec)) }
