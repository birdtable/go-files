package trusttest

import (
	"testing"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; MountID builds the statx result Bind reads
)

// BoundIn is whether mountinfo, the text of /proc/self/mountinfo, shows a Bind's mount at e, as
// Bind's taken reads it, so a test of package trusttest_test reaches the split of a line. It is
// built into the test binary only.
func BoundIn(mountinfo, e string) bool {
	for _, m := range mountsIn(mountinfo) {
		if m.bound(e) {
			return true
		}
	}
	return false
}

// ErrnoOf is the errno a skip of a refused mount names, so a test of package trusttest_test
// reaches it. It is built into the test binary only.
func ErrnoOf(err error) string { return errnoOf(err) }

// DetachBy is Bind's detach of the mount numbered id, of handle fd, with unmount in place of its
// unmount through the handle and mountinfo, the text of /proc/self/mountinfo, read in place of
// the system's, so a test of package trusttest_test reaches its bound on a mount that stands
// still. It is built into the test binary only.
func DetachBy(fd int, id string, unmount func() error, mountinfo func() string) error {
	return detachBy(fd, id, unmount, func() (map[string]mount, error) { return mountsIn(mountinfo()), nil })
}

// MountID is the mount id Bind reads from statx's mask and mnt_id, err its error, so a test of
// package trusttest_test reaches a statx that fails or gives no mount id. It is built into the
// test binary only.
func MountID(mask uint32, id uint64, err error) (string, error) {
	return mountID(unix.Statx_t{Mask: mask, Mnt_id: id}, err)
}

// BindRunHooked is BindRun that runs the test again in a namespace of its own whatever this process
// may do, and, with noCaps, gives that run no CAP_SYS_ADMIN, and, where refuse is not "", takes it
// for the setting by which the kernel refuses this account a user namespace, so a test of package
// trusttest_test reaches the run again where this process may mount, a run again that still may
// not, and the refusal. It is built into the test binary only.
func BindRunHooked(t testing.TB, how Bound, noCaps bool, refuse string, body func(entry, dir string)) {
	t.Helper()
	bindRun(t, how, body, hook{again: again{rerun: true, noCaps: noCaps, refuse: refuse}})
}

// UnderCI is whether BindRun takes this process to run under CI, so a test of package
// trusttest_test sees what a run again was told. It is built into the test binary only.
func UnderCI() bool { return started.ci }

// InRerun is whether this process is a run again BindRun started, so a test of package
// trusttest_test knows where its body runs. It is built into the test binary only.
func InRerun() bool { return started.child }

// Refused is the setting by which the kernel refuses this account a user namespace, or "", as
// BindRun reads it, so a test of package trusttest_test skips where BindRun would. It is built
// into the test binary only.
func Refused() string { return refused() }

// RerunVar is the name of the marker BindRun gives a run again. It is built into the test binary
// only.
const RerunVar = rerunVar
