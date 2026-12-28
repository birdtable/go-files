package trust

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix" //nolint:depguard // arch.ports.24: the test reads the mount it made by statfs and getattrlist; go-files is the platform library that holds the system calls
)

// tmpfsOn is the folder the tmpfs is mounted on, made for it and removed with it.
const tmpfsOn = "/Volumes/go-files-tmpfs"

// What it costs when this fails: macOS reports another type, folder, owner, flag, device or access
// list of a tmpfs volume than the ones written here, and nothing else says so.
//
// It wants root, and runs on CI's macOS alone, whose account has it by sudo -n, which never asks for a
// password: it mounts one tmpfs of at most 1 MB on a folder of its own in /Volumes, puts one empty
// file on it, and takes both off however the test ends. There a mount that cannot be made, or taken
// off, is red. Every fact is logged before the first is judged, so a red shows all of them.
func TestWhatMacOSReportsOfATmpfsVolume(t *testing.T) {
	t.Parallel()
	if os.Getenv("CI") == "" || os.Getenv("GITHUB_ACTIONS") != "true" { // CI, both kept by TestMain as the test binary started with them; a person's shell may set the first
		// A skip fails the run (tests.admission.5), so the test logs and reads nothing here.
		t.Log("a tmpfs mount wants root, which CI's macOS account alone is sure to have by sudo -n, so nothing is read")
		return
	}
	const d = tmpfsOn
	f := filepath.Join(d, "f")
	asRoot(t, "/bin/mkdir", "-m", "0755", d) // which fails where the folder is there already
	t.Cleanup(func() { asRoot(t, "/bin/rmdir", d) })
	t.Cleanup(func() { // runs first
		if mounted(t, d) {
			asRoot(t, "/sbin/umount", "-f", d)
		}
		if mounted(t, d) {
			t.Errorf("the tmpfs on %s is still mounted after its cleanup", d)
		}
	})
	asRoot(t, "/sbin/mount_tmpfs", "-s", "1m", d)
	asRoot(t, "/usr/bin/touch", f)
	file, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	fd := int(file.Fd())
	number := fmt.Sprintf("/dev/fd/%d", fd)
	all := []*facts{
		factsOfName("the file's name", f),
		factsOfFile("the open file", fd),
		factsOfName("the open file's name in /dev/fd", number),
	}
	for _, r := range all {
		r.log(t)
	}
	all[0].want(t, "tmpfs", d)
	all[1].want(t, "tmpfs", d)
	all[2].want(t, "devfs", "/dev")
	for _, r := range all[:2] {
		if r.unread != nil || len(r.at.aces) != 0 {
			t.Errorf("%s: its access list has %d entries, %v, and want it read, with none", r.of, len(r.at.aces), r.unread)
		}
	}
}

// facts is what statfs, stat and getattrlist report of one name, or of one open file.
type facts struct {
	of                  string
	fs                  unix.Statfs_t
	st                  unix.Stat_t
	at                  attributes
	fsErr, stErr, atErr error // each call's own
	unread              error // why getattrlist's answer could not be read
}

// factsOfName reads the facts of the name path, following no link but for statfs.
func factsOfName(of, path string) *facts {
	r, buf := &facts{of: of}, make([]byte, macBuf)
	r.fsErr, r.stErr = unix.Statfs(path, &r.fs), unix.Lstat(path, &r.st)
	if r.atErr = attributesOfName(path, buf); r.atErr == nil {
		r.at, r.unread = readAttributes(buf)
	}
	return r
}

// factsOfFile reads the facts of the file the descriptor fd is open on.
func factsOfFile(of string, fd int) *facts {
	r, buf := &facts{of: of}, make([]byte, macBuf)
	r.fsErr, r.stErr = unix.Fstatfs(fd, &r.fs), unix.Fstat(fd, &r.st)
	if r.atErr = attributesOfFile(fd, buf); r.atErr == nil {
		r.at, r.unread = readAttributes(buf)
	}
	return r
}

// volume is the type of r's volume and the folder it is mounted on, as statfs gives them.
func (r *facts) volume() (kind, on string) {
	return unix.ByteSliceToString(r.fs.Fstypename[:]), unix.ByteSliceToString(r.fs.Mntonname[:])
}

// device is the device of r's volume by getattrlist, or by stat where getattrlist's answer has none.
func (r *facts) device() int32 {
	if r.at.volume != nil {
		return *r.at.volume
	}
	return r.st.Dev
}

func (r *facts) log(t *testing.T) {
	t.Helper()
	kind, on := r.volume()
	t.Logf("%s: statfs: type %q, mounted on %q, owner %d, flags %#x, device %d, error %v", r.of, kind, on, r.fs.Owner, r.fs.Flags, r.fs.Fsid.Val[0], r.fsErr)
	t.Logf("%s: stat: device %d, inode %d, error %v", r.of, r.st.Dev, r.st.Ino, r.stErr)
	told := "none"
	if r.at.volume != nil {
		told = fmt.Sprint(*r.at.volume)
	}
	t.Logf("%s: getattrlist: attributes %#x and %#x, device %d, inode %d, the volume's device %s, an access list of %d entries, error %v, unread %v",
		r.of, r.at.common, r.at.fork, r.at.dev, r.at.ino, told, len(r.at.aces), r.atErr, r.unread)
}

// want fails t unless each call answered, r's volume is of the type kind, mounted on the folder on
// by root, and keeps ownership, and getattrlist's device and inode are stat's, and its volume statfs's.
func (r *facts) want(t *testing.T, kind, on string) {
	t.Helper()
	if err := errors.Join(r.fsErr, r.stErr, r.atErr); err != nil {
		t.Errorf("%s: %v, and want every call to answer", r.of, err)
		return
	}
	if k, o := r.volume(); k != kind || o != on || r.fs.Owner != 0 || r.fs.Flags&unix.MNT_IGNORE_OWNERSHIP != 0 {
		t.Errorf("%s: want type %q, mounted on %q, owner 0, and no MNT_IGNORE_OWNERSHIP, %#x, in the flags", r.of, kind, on, unix.MNT_IGNORE_OWNERSHIP)
	}
	if r.unread != nil {
		return // an answer that was not read gives no device; the test says of which names it wants one
	}
	if r.at.dev != r.st.Dev || r.at.ino != r.st.Ino {
		t.Errorf("%s: getattrlist gives device %d and inode %d, and want stat's, %d and %d", r.of, r.at.dev, r.at.ino, r.st.Dev, r.st.Ino)
	}
	if r.device() != r.fs.Fsid.Val[0] {
		t.Errorf("%s: its volume's device is %d, and want statfs's, %d", r.of, r.device(), r.fs.Fsid.Val[0])
	}
}

// realDev is ATTR_CMNEXT_REALDEVID of sys/attr.h, which x/sys does not name: the device of the
// name's own volume.
const realDev = 0x40

// asked is the attributes getattrlist is asked: which ones the answer holds, the device, the access
// list, the inode and the volume's device.
func asked() unix.Attrlist {
	return unix.Attrlist{Bitmapcount: unix.ATTR_BIT_MAP_COUNT, Commonattr: macAttrs, Forkattr: realDev}
}

// attributesOfName reads the attributes asked of the one name path, following no link, into buf.
func attributesOfName(path string, buf []byte) error {
	p, err := unix.BytePtrFromString(path)
	if err != nil {
		return fmt.Errorf("getattrlist: %w", err)
	}
	al := asked()
	//nolint:forbidigo,gosec,staticcheck // register: a test's read-only call, which x/sys does not wrap (golang/go#83151); G103: the name, the attributes asked and the buffer, each by address for the one call, as getattrlist(2) takes them; SA1019: the same
	_, _, e := unix.Syscall6(unix.SYS_GETATTRLIST, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&al)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), unix.FSOPT_NOFOLLOW|unix.FSOPT_ATTR_CMN_EXTENDED, 0)
	if e != 0 {
		return fmt.Errorf("getattrlist: %w", e)
	}
	return nil
}

// attributesOfFile reads the attributes asked of the file the descriptor fd is open on into buf.
func attributesOfFile(fd int, buf []byte) error {
	al := asked()
	//nolint:forbidigo,gosec,staticcheck // register: a test's read-only call, which x/sys does not wrap (golang/go#83151); G103: the attributes asked and the buffer, each by address for the one call, as fgetattrlist(2) takes them; SA1019: the same
	_, _, e := unix.Syscall6(unix.SYS_FGETATTRLIST, uintptr(fd), uintptr(unsafe.Pointer(&al)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), unix.FSOPT_ATTR_CMN_EXTENDED, 0)
	if e != 0 {
		return fmt.Errorf("fgetattrlist: %w", e)
	}
	return nil
}

// attributes is getattrlist's answer: which attributes it holds, the device and the inode, the
// entries of the access list, and the volume's device, nil where the answer has none.
type attributes struct {
	common, fork uint32
	dev          int32
	ino          uint64
	aces         []macACE
	volume       *int32
}

// readAttributes reads the answer b to asked: its length, the attributes it holds, the device, the
// reference to the access list when one is set, the inode, and the volume's device when it is told.
func readAttributes(b []byte) (attributes, error) {
	le := binary.LittleEndian
	total := le.Uint32(b)
	a := attributes{common: le.Uint32(b[4:]), fork: le.Uint32(b[20:])}
	if total < 24 || uint64(total) > uint64(len(b)) {
		return a, fmt.Errorf("the answer says it holds %d bytes, of %d", total, len(b))
	}
	b = b[:total]
	const must = unix.ATTR_CMN_DEVID | unix.ATTR_CMN_FILEID
	if a.common&^macAttrs != 0 || a.common&must != must || a.fork&^realDev != 0 || le.Uint32(b[8:])|le.Uint32(b[12:])|le.Uint32(b[16:]) != 0 {
		return a, errors.New("the answer holds other attributes than those asked")
	}
	listed, end := a.common&unix.ATTR_CMN_EXTENDED_SECURITY != 0, 24+4+8
	if listed {
		end += 8
	}
	if a.fork != 0 {
		end += 4
	}
	if len(b) < end {
		return a, fmt.Errorf("the answer is %d bytes, and its attributes take %d", len(b), end)
	}
	a.dev = devAt(b[24:])
	off := 28
	if listed { // the list's offset from here, and its length
		start, size := uint64(off)+uint64(le.Uint32(b[off:])), uint64(le.Uint32(b[off+4:]))
		off += 8
		if start < uint64(end) || start+size > uint64(len(b)) {
			return a, fmt.Errorf("the access list's %d bytes at %d lie outside the answer's %d", size, start, len(b))
		}
		var err error
		if a.aces, err = parseFilesec(b[start : start+size]); err != nil {
			return a, err
		}
	}
	a.ino = le.Uint64(b[off:])
	if a.fork != 0 {
		v := devAt(b[off+8:])
		a.volume = &v
	}
	return a, nil
}

// devAt is the device at the start of b, whose 32 bits are a dev_t's.
func devAt(b []byte) int32 {
	return int32(binary.LittleEndian.Uint32(b))
}

// asRoot runs the program at the full path args[0], with literal arguments, as root by sudo -n, and
// fails the test with what it said where it fails. A cleanup calls it too, after t's context ends.
func asRoot(t *testing.T, args ...string) {
	t.Helper()
	ctx, stop := context.WithTimeout(context.WithoutCancel(t.Context()), 30*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, "/usr/bin/sudo", append([]string{"-n"}, args...)...) //nolint:gosec // G204: sudo and one of five programs, by full path with literal arguments
	cmd.WaitDelay = 5 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sudo -n %q: %v: %s", args, err, out)
	}
}
