//go:build unix

package appdirs

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall" //nolint:depguard // arch.ports.24: go-files is the platform library that holds the system calls; the test binds a socket at the longest path, and names ENAMETOOLONG
	"testing"

	"github.com/birdtable/go-files/trust"
)

// shortCase is a program of the test's own name, TMPDIR set to a short folder of the test's own
// right in /tmp, and the two folders ShortTemp may answer: under, below TMPDIR, and tmp, below /tmp.
// Neither is there, and each is removed when the test ends.
func shortCase(t *testing.T) (app, under, tmp string) {
	t.Helper()
	base := folder(t, sticky(t))
	app = "s" + rand.Text()[:10]
	under, tmp = filepath.Join(base, tempName(app)), filepath.Join(filepath.Dir(base), tempName(app))
	for _, p := range []string{under, tmp} {
		removed(t, p)
	}
	if roomBelow(under) < 0 {
		t.Fatalf("%s is too long for a socket below it, so no row here says anything", under)
	}
	t.Setenv("TMPDIR", base) // serial: the process environment, which os.TempDir reads
	return app, under, tmp
}

// removed removes p, where it is there, when the test ends.
func removed(t *testing.T, p string) {
	t.Helper()
	t.Cleanup(func() {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("removing %s: %v", p, err)
		}
	})
}

// roomBelow is the most bytes a socket's name below dir may have.
func roomBelow(dir string) int { return socketPath - len(dir) - 1 }

// ShortTemp is the folder below TMPDIR while the room fits there to the byte, and the one below /tmp
// from one byte more; the length is the folder's with its links resolved, and a room below zero is
// none. A socket whose path is as long as the room allows binds in the answer.
//
// What it costs when this fails: a program with a long TMPDIR, as every one on macOS may have, gets
// a folder its socket cannot be bound in, or one with room below its own temp folder meets
// strangers' runs in /tmp.
func TestOnUnixShortTempFallsToTmpFromTheFirstByteThatDoesNotFit(t *testing.T) {
	app, under, tmp := shortCase(t)
	most := roomBelow(under)
	for _, c := range []struct {
		room int
		want string
	}{{0, under}, {-1, under}, {most, under}, {most + 1, tmp}, {roomBelow(tmp), tmp}} {
		got, err := ShortTemp(app, c.room)
		if err != nil || got != c.want {
			t.Fatalf("ShortTemp, %d bytes of room where %d fit below TMPDIR = %q, %v, want %s", c.room, most, got, err, c.want)
		}
		if c.room > 0 {
			binds(t, filepath.Join(got, strings.Repeat("s", c.room)))
		}
	}
	base := filepath.Dir(under)
	long, l := filepath.Join(base, strings.Repeat("l", 60)), filepath.Join(base, "l")
	folder(t, long)
	removed(t, long)
	link(t, l, long)
	removed(t, l)
	t.Setenv("TMPDIR", l)
	if got, err := ShortTemp(app, 0); err != nil || got != tmp {
		t.Errorf("ShortTemp with TMPDIR a short link to %s = %q, %v, want %s, as the length is the resolved folder's", long, got, err, tmp)
	}
	absent(t, filepath.Join(long, filepath.Base(under)))
}

// binds fails t unless a Unix socket can be bound at path, and removes it.
func binds(t *testing.T, path string) {
	t.Helper()
	s, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(s) }()
	if err := syscall.Bind(s, &syscall.SockaddrUnix{Name: path}); err != nil {
		t.Errorf("a socket at %s, %d bytes: %v", path, len(path), err)
		return
	}
	if err := os.Remove(path); err != nil {
		t.Error(err)
	}
}

// A room that fits neither folder is refused, naming both with their lengths and the limit, and
// nothing is made below TMPDIR or /tmp.
//
// What it costs when this fails: a program is handed a folder whose socket cannot be bound, and
// hears of it as a bind error that names no length.
func TestOnUnixShortTempRefusesARoomNeitherFolderHasAndMakesNothing(t *testing.T) { //nolint:paralleltest // serial: shortCase sets TMPDIR, the process environment
	app, under, tmp := shortCase(t)
	for _, room := range []int{roomBelow(tmp) + 1, math.MaxInt} {
		got, err := ShortTemp(app, room)
		if !errors.Is(err, syscall.ENAMETOOLONG) {
			t.Fatalf("ShortTemp with %d bytes of room = %q, %v, want ENAMETOOLONG", room, got, err)
		}
		for _, s := range []string{
			under + " is " + strconv.Itoa(len(under)) + " bytes",
			tmp + " is " + strconv.Itoa(len(tmp)) + ",",
			strconv.Itoa(room) + " bytes more", "held to " + strconv.Itoa(socketPath),
		} {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("the refusal %q does not say %q", err, s)
			}
		}
		absent(t, under)
		absent(t, tmp)
	}
}

// A TMPDIR trust refuses, or one that is not there, is the error, whether the room fits below it or
// not, and nothing is made below it or /tmp.
//
// What it costs when this fails: a temp folder others can write in, which the program should be told
// of, is passed over in silence, and its files are in /tmp.
func TestOnUnixShortTempRefusesATempFolderTrustRefusesAndNeverTriesTmp(t *testing.T) {
	app, under, tmp := shortCase(t)
	base := filepath.Dir(under)
	rooms := []int{0, roomBelow(under) + 1}
	if err := os.Chmod(base, 0o777); err != nil {
		t.Fatal(err)
	}
	for _, room := range rooms {
		if got, err := ShortTemp(app, room); !errors.Is(err, trust.ErrOthersWrite) {
			t.Errorf("ShortTemp, %d bytes of room, below a folder others can write = %q, %v, want ErrOthersWrite", room, got, err)
		}
		absent(t, under)
		absent(t, tmp)
	}
	if err := os.Chmod(base, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", filepath.Join(base, "gone"))
	for _, room := range rooms {
		if got, err := ShortTemp(app, room); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("ShortTemp, %d bytes of room, with a TMPDIR that is not there = %q, %v, want fs.ErrNotExist", room, got, err)
		}
		absent(t, tmp)
	}
}

// Below TMPDIR and below /tmp alike, ShortTemp's folder is Temp's: made 0700, answered again, and
// refused where it is an apart folder, where others can read it, where a link is at its name, and
// where Who.Mounts names nothing.
//
// What it costs when this fails: a program whose temp folder is too long keeps its sockets in a
// folder of /tmp that another account chose or can read.
func TestOnUnixShortTempJudgesEitherFolderAsTempDoes(t *testing.T) { //nolint:paralleltest // serial: shortCase sets TMPDIR, the process environment
	app, under, tmp := shortCase(t)
	to := folder(t, filepath.Join(filepath.Dir(under), "to"))
	removed(t, to)
	for _, c := range []struct {
		dir  string
		room int
	}{{under, 0}, {tmp, roomBelow(under) + 1}} {
		if got, err := ShortTemp(app, c.room, trust.Who{Mounts: []string{"/go-files-no-such-entry-" + rand.Text()}}); !errors.Is(err, trust.ErrMountEntry) {
			t.Errorf("%s, a Mounts entry that names nothing: %q, %v, want ErrMountEntry", c.dir, got, err)
		}
		absent(t, c.dir)
		link(t, c.dir, to)
		if got, err := ShortTemp(app, c.room); !errors.Is(err, trust.ErrNotPlain) && !errors.Is(err, trust.ErrNotOwners) {
			t.Errorf("%s a link: %q, %v, want it refused as a link", c.dir, got, err)
		}
		if err := os.Remove(c.dir); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if got, err := ShortTemp(app, c.room); err != nil || got != c.dir {
				t.Fatalf("ShortTemp, %d bytes of room = %q, %v, want %s", c.room, got, err, c.dir)
			}
		}
		info, err := os.Lstat(c.dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode() != fs.ModeDir|0o700 {
			t.Errorf("%s is %v, want a folder 0700", c.dir, info.Mode())
		}
		if got, err := ShortTemp(app, c.room, trust.Who{}, trust.Who{Apart: []string{c.dir}}); !errors.Is(err, trust.ErrInside) {
			t.Errorf("%s kept apart from itself: %q, %v, want ErrInside", c.dir, got, err)
		}
		if err := os.Chmod(c.dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if got, err := ShortTemp(app, c.room); !errors.Is(err, trust.ErrOthersRead) {
			t.Errorf("%s its group can read: %q, %v, want ErrOthersRead", c.dir, got, err)
		}
		if err := os.Remove(c.dir); err != nil { // the one below TMPDIR would refuse the next row
			t.Fatal(err)
		}
	}
}
