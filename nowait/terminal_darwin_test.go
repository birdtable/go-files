package nowait_test

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// newTerminal opens a pty's master, and answers it with the path of its slave, granted and
// unlocked to be opened: the ttys entry of the master's minor number, the name TIOCPTYGNAME gives,
// which x/sys has no call to read.
func newTerminal() (*os.File, string, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}
	fd := int(master.Fd())
	for _, req := range []uint{unix.TIOCPTYGRANT, unix.TIOCPTYUNLK} {
		if err := unix.IoctlSetInt(fd, req, 0); err != nil {
			master.Close()
			return nil, "", err
		}
	}
	info, err := master.Stat()
	if err != nil {
		master.Close()
		return nil, "", err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		master.Close()
		return nil, "", errors.New("the master's stat holds no device number")
	}
	return master, fmt.Sprintf("/dev/ttys%03d", unix.Minor(uint64(st.Rdev))), nil
}
