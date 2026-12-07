//go:build darwin && !osusergo

package confine

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
)

// beyondCred is the groups the directory service has this account, its effective uid's, in, by
// getgrouplist(3), which os/user's GroupIds calls in libSystem without cgo. getgroups answers at
// most 16 groups here, NGROUPS_MAX, those the kernel's credential holds, and the kernel asks the
// directory service about a group a chown names that its credential does not hold: this asks it
// too. The kernel asks about the account the credential's groups were set for (initgroups), and
// this about the effective uid's, which differs in a setuid program; a process that set its own
// groups (setgroups) has a credential the kernel asks no directory for. Either way, a group
// answered here that the kernel would not take is refused by the system at the chown, matching
// fs.ErrPermission.
func beyondCred() ([]int, error) {
	u, err := user.LookupId(strconv.Itoa(os.Geteuid()))
	if err != nil {
		return nil, err
	}
	ids, err := u.GroupIds()
	if err != nil {
		return nil, err
	}
	gids := make([]int, 0, len(ids))
	for _, id := range ids {
		gid, err := strconv.Atoi(id)
		if err != nil {
			return nil, fmt.Errorf("the directory service answers the gid %q, which is not a number: %w", id, err)
		}
		gids = append(gids, gid)
	}
	return gids, nil
}
