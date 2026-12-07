package confine

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// On Linux a folder whose handle carries an NFSv4 list (system.nfs4_acl) or a CIFS one
// (system.cifs_acl) is refused with ErrUnreadList, which matches ErrOutside and names the
// attribute; a POSIX list is refused with ErrOutside and not ErrUnreadList; a folder where every
// attribute is not there, or is of a kind the file system keeps none of, holds none; and any other
// error is answered, so the folder is not judged. Each row's attributes answer through a read of
// the test's, as no runner's mount keeps an NFSv4 or CIFS list.
//
// What it costs when this fails: on an NFSv4 or CIFS mount, a list confine does not read gives the
// folder made for the group to an account its mode does not, and MkdirGroup answers it made.
func TestAFolderWithAnNFSv4OrCIFSListIsErrUnreadListOnLinux(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		holds  string
		other  error
		unread bool
	}{
		{"an NFSv4 list", "system.nfs4_acl", unix.ENODATA, true},
		{"a CIFS list", "system.cifs_acl", unix.ENOTSUP, true},
		{"a POSIX access list", "system.posix_acl_access", unix.ENODATA, false},
		{"a POSIX default list", "system.posix_acl_default", unix.ENOTSUP, false},
	}
	for _, c := range cases {
		got, err := firstListed("d", func(name string) error {
			if name == c.holds {
				return nil
			}
			return c.other
		})
		if err != nil || got != c.holds {
			t.Errorf("%s: listed %q, %v, and want %q", c.name, got, err, c.holds)
			continue
		}
		err = listRefusal(got, "d")
		var pe *fs.PathError
		if !errors.Is(err, ErrOutside) || errors.Is(err, ErrUnreadList) != c.unread || !errors.As(err, &pe) || pe.Path != "d" || !strings.Contains(err.Error(), c.holds) {
			t.Errorf("%s: %v, and want ErrOutside naming %s at d, ErrUnreadList %t", c.name, err, c.holds, c.unread)
		}
	}
	for _, none := range []error{unix.ENODATA, unix.ENOTSUP} {
		if got, err := firstListed("d", func(string) error { return none }); got != "" || err != nil {
			t.Errorf("every attribute answering %v: listed %q, %v, and want none", none, got, err)
		}
	}
	got, err := firstListed("d", func(name string) error {
		if name == "system.nfs4_acl" {
			return unix.EIO
		}
		return unix.ENODATA
	})
	if got != "" || !errors.Is(err, unix.EIO) {
		t.Errorf("system.nfs4_acl answering EIO: listed %q, %v, and want EIO, the folder not judged", got, err)
	}
}
