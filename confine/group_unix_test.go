//go:build unix

package confine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// gidAt is the group of what is at path, not followed.
func gidAt(t *testing.T, path string) int {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return int(fi.Sys().(*syscall.Stat_t).Gid)
}

// heldGids is this account's effective group and the groups of os.Getgroups.
func heldGids(t *testing.T) []int {
	t.Helper()
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	return append([]int{os.Getegid()}, groups...)
}

// heldGroup is the name of a group this account is in that a folder made in a temp folder does not
// take by itself, so the group MkdirGroup gives is seen; "" where there is none (noneFound).
func heldGroup(t *testing.T) string {
	t.Helper()
	taken := gidAt(t, t.TempDir())
	for _, gid := range heldGids(t) {
		if gid == taken {
			continue
		}
		g, err := user.LookupGroupId(strconv.Itoa(gid))
		if err != nil {
			continue
		}
		if back, err := user.LookupGroup(g.Name); err == nil && back.Gid == g.Gid {
			return g.Name
		}
	}
	noneFound(t, "group this account is in beside the one a folder made takes")
	return ""
}

// outsideGroup is the name of a group this account is not in, or "" where there is none
// (noneFound).
func outsideGroup(t *testing.T) string {
	t.Helper()
	names := []string{"nogroup", "nobody", "daemon", "bin", "sys", "kmem", "tty"}
	if g, err := user.LookupGroupId("0"); err == nil {
		names = append([]string{g.Name}, names...)
	}
	held := heldGids(t)
	for _, n := range names {
		g, err := user.LookupGroup(n)
		if err != nil {
			continue
		}
		if gid, err := strconv.Atoi(g.Gid); err == nil && !slices.Contains(held, gid) {
			return n
		}
	}
	noneFound(t, "group this account is not in")
	return ""
}

// groupGID is the gid of the group named name.
func groupGID(t *testing.T, name string) int {
	t.Helper()
	g, err := user.LookupGroup(name)
	if err != nil {
		t.Fatal(err)
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		t.Fatal(err)
	}
	return gid
}

// stateOf is the mode and group of the folder at path.
func stateOf(t *testing.T, path string) string {
	t.Helper()
	return fmt.Sprintf("mode %v, group %d", modeAt(t, path), gidAt(t, path))
}

// wantGrouped fails t unless the folder at path is in the group named group with the mode perm alone.
func wantGrouped(t *testing.T, path, group string, perm fs.FileMode) {
	t.Helper()
	if got, want := stateOf(t, path), fmt.Sprintf("mode %v, group %d", perm|fs.ModeDir, groupGID(t, group)); got != want {
		t.Errorf("%s: %s, and want %s", path, got, want)
	}
}

// A folder swapped in at the name between the open of the folder MkdirGroup made and its group's
// set is never given the group: the group is set on the handle opened, the folder made, and the
// folder swapped in is refused with ErrOutside at its open as a root, left in the group it had,
// with the mode it had and nothing made in it.
//
// What it costs when this fails: a folder a second account may write swaps in at the name, and the
// group and mode meant for the folder made are given to it by name.
func TestMkdirGroupSetsTheGroupOnTheFolderOpenedNotByName(t *testing.T) {
	t.Parallel()
	g := heldGroup(t)
	if g == "" {
		return
	}
	m, err := lookupGroup(g)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	beside := filepath.Join(dir, "beside")
	if err := os.Mkdir(beside, 0o700); err != nil {
		t.Fatal(err)
	}
	was := stateOf(t, beside)
	made := filepath.Join(dir, "new")
	done := false
	r, err := mkdirGroup(rootAt(t, dir), filepath.Join("new", "deeper"), m, 0o750, func(step string) {
		if step != stepGroupOpened || done {
			return
		}
		done = true
		if err := os.Rename(made, filepath.Join(dir, "away")); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(beside, made); err != nil {
			t.Fatal(err)
		}
	}, false)
	if err == nil {
		r.Close()
	}
	if !done || !errors.Is(err, ErrOutside) {
		t.Errorf("a folder swapped in before its group's set (reached %v): %v, and want ErrOutside", done, err)
	}
	if got := stateOf(t, made); got != was {
		t.Errorf("the folder swapped in is %s now, and was %s: it was given the group by name", got, was)
	}
	if names := namesIn(made); len(names) != 0 {
		t.Errorf("the folder swapped in holds %q, and want nothing made in it", names)
	}
	wantGrouped(t, filepath.Join(dir, "away"), g, 0o750)
}

// A folder MkdirGroup made that is in another group than the named one after the fchown the system
// answered as done, as on a mount that answers nil to a chown it does not make, is refused with
// ErrOutside, the gid read back from the handle named, and left with the owner's bits alone: the
// row puts the folder back in another group of this account's between the fchown and its read back.
//
// What it costs when this fails: on such a mount the folder is given the group bits in the group it
// was made in, this account's or the folder above's, and the call answers it made for the group.
func TestMkdirGroupReadsItsGroupBackFromTheHandle(t *testing.T) {
	t.Parallel()
	g := heldGroup(t)
	if g == "" {
		return
	}
	m, err := lookupGroup(g)
	if err != nil {
		t.Fatal(err)
	}
	back := -1
	for _, gid := range heldGids(t) {
		if gid != m.gid {
			back = gid
			break
		}
	}
	if back < 0 {
		noneFound(t, "second group this account is in")
		return
	}
	dir := t.TempDir()
	made := filepath.Join(dir, "new")
	done := false
	r, err := mkdirGroup(rootAt(t, dir), "new", m, 0o750, func(step string) {
		if step != stepGroupSet || done {
			return
		}
		done = true
		if err := os.Chown(made, -1, back); err != nil {
			t.Fatal(err)
		}
	}, false)
	if err == nil {
		r.Close()
	}
	if !done || !errors.Is(err, ErrOutside) || !strings.Contains(err.Error(), fmt.Sprintf("in the group %d after", back)) {
		t.Errorf("a folder in the group %d after its chown to %q (reached %v): %v, and want ErrOutside naming the gid read back", back, g, done, err)
	}
	if got, want := stateOf(t, made), fmt.Sprintf("mode %v, group %d", fs.ModeDir|0o700, back); got != want {
		t.Errorf("the folder refused is %s, and want %s, the owner's bits alone", got, want)
	}
}

// inGroup takes a gid that is the effective group or one of the credential's groups without asking
// beyond, takes one past them, as an account's 17th group past the 16 macOS's getgroups answers,
// where beyond answers it, refuses one beyond does not answer, and answers beyond's error where it
// cannot be read, never taking the gid then.
//
// What it costs when this fails: on macOS an account in more than 16 groups is refused a group it
// is in, which the kernel would let it give the folder to, or a group beyond never answers is
// taken, or one whose directory could not be read.
func TestInGroupAsksBeyondOnlyPastTheCredentialsGroups(t *testing.T) {
	t.Parallel()
	sixteen := make([]int, 16)
	for i := range sixteen {
		sixteen[i] = 100 + i
	}
	unread := errors.New("the directory could not be read")
	cases := []struct {
		name   string
		gid    int
		beyond []int
		err    error
		in     bool
		asked  bool
	}{
		{"the effective group", 20, nil, nil, true, false},
		{"one of the credential's groups", 115, nil, nil, true, false},
		{"a 17th group beyond answers", 116, []int{20, 100, 116}, nil, true, true},
		{"a group beyond does not answer", 117, []int{20, 100, 116}, nil, false, true},
		{"a group whose directory could not be read", 116, []int{116}, unread, false, true},
	}
	for _, c := range cases {
		asked := false
		in, err := inGroup(c.gid, 20, sixteen, func() ([]int, error) {
			asked = true
			if c.err != nil {
				return nil, c.err
			}
			return c.beyond, nil
		})
		if in != c.in || asked != c.asked || !errors.Is(err, c.err) || (c.err == nil) != (err == nil) {
			t.Errorf("%s: in %t, beyond asked %t, %v, and want in %t, asked %t, %v", c.name, in, asked, err, c.in, c.asked, c.err)
		}
	}
}
