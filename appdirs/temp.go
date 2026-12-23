//go:build unix || windows

package appdirs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/trust"
)

// Temp is the running account's own temp folder for the program app, made 0700 when it is not
// there, on Windows with an access list that only this account and SYSTEM reach, none of the
// folder above's inherited, which what is made in it inherits (a volume that keeps no access
// lists is refused with ErrNoAccessList, and nothing is made), and answered with no link in it: <temp>/<app>-<uid> on Unix, <uid> the effective one, and
// <temp>\<app> on Windows, whose temp folder is the account's already. <temp> is os.TempDir read
// through its links once trust has judged each of them, as what it names; from there down, trust
// judges every name of the way as this account's, with no link (Who.NoLinks), before the folder is
// made and again after it, so a folder swapped for a link between the check and the make is
// refused, never answered. Of each of who only Apart, FileSystems and Mounts are read, joined.
// Each of Apart must be an absolute, clean path to a folder that is there: Temp refuses, with an
// error matching trust.ErrInside, a temp folder that is one of them, lies below one, or holds one.
// FileSystems and Mounts are trust's, for both walks, so a temp folder on a disk mounted nosuid,
// as a hardened /tmp, /var/tmp or /home is, or noexec without nosuid, passes once a folder of
// Mounts is on it.
// A temp folder right in root's sticky folder, as /tmp, passes only on that folder's device,
// whoever owns it, and root's there passes as root's own, as trust judges both. The answer is a
// path judged once, and not kept: call Temp again before each use.
func Temp(app string, who ...trust.Who) (string, error) { return tempOf(app, who, false) }

// TempOverflow is Temp for a test in a Linux user namespace that maps this account and not root,
// where / and the temp folder above this account's show as the kernel's overflow account: both of
// Temp's walks set trust.Who.Overflow, so trust trusts that account as root, and judge every other
// rule as Temp's do. It is for tests alone. Outside a test binary in such a
// namespace it refuses, with an error matching trust.ErrOverflow, as trust does, and off Linux
// with one matching errors.ErrUnsupported too; nothing is made. Temp never sets Who.Overflow, and
// TempOverflow reads only Apart, FileSystems and Mounts of who, as Temp does.
func TempOverflow(app string, who ...trust.Who) (string, error) { return tempOf(app, who, true) }

// ShortTemp is Temp's folder where a path of room bytes more, below it and past one separator,
// still fits a Unix socket's address, and else the same folder under /tmp. A program that binds a
// socket in the folder needs it, as macOS's own temp folder and a long TMPDIR leave little of the
// 103 bytes an address holds there and on the BSDs, and of the 107 on Linux. The length is the
// answer's own, its links resolved. Only length moves it to /tmp: a temp folder trust refuses is
// the error Temp gives, and /tmp is not tried. Where neither has the room the error matches
// syscall.ENAMETOOLONG and names both folders, their lengths and the limit, and nothing is made. A
// room below zero is none. On Windows it is Temp, whatever room is.
//
// The folder is made, judged and answered as Temp's is, with what Temp reads of who. It is one
// folder for the account and app, and is not removed: make each run's own folder in it, and remove
// that. The answer follows TMPDIR and room, so two programs that are to meet in it ask with the
// same two. XDG_RUNTIME_DIR is not read, and stays a program's first choice for its own sockets
// (Folders.Run). A program a test starts with a long TMPDIR falls to /tmp, and meets there this
// account's other programs of that app, so a test gives it a short TMPDIR.
func ShortTemp(app string, room int, who ...trust.Who) (string, error) {
	name, w, err := tempWho(app, who, false)
	if err != nil {
		return "", err
	}
	dir, err := shortDir(name, max(room, 0), w)
	if err != nil {
		return "", err
	}
	return tempAs(dir, w, nil, false)
}

// tempOf is Temp, who joined, with trust.Who.Overflow set in both walks where overflow is.
func tempOf(app string, who []trust.Who, overflow bool) (string, error) {
	name, w, err := tempWho(app, who, overflow)
	if err != nil {
		return "", err
	}
	dir, err := tempDir(os.TempDir(), name, w)
	if err != nil {
		return "", err
	}
	return tempAs(dir, w, nil, false)
}

// tempWho is the name of app's temp folder, and what its walk judges by: Apart, FileSystems and
// Mounts of who, joined, with no link, and with Overflow where overflow is.
func tempWho(app string, who []trust.Who, overflow bool) (string, trust.Who, error) {
	if !plain(app) {
		return "", trust.Who{}, fmt.Errorf("%q: %w", app, ErrApp)
	}
	w := trust.Who{NoLinks: true, Overflow: overflow}
	for _, o := range who {
		w.Apart = append(w.Apart, o.Apart...)
		w.FileSystems = append(w.FileSystems, o.FileSystems...)
		w.Mounts = append(w.Mounts, o.Mounts...)
	}
	return tempName(app), w, nil
}

// tempDir is the folder name of the temp folder t, t read through its links once tempBase has
// judged them. It makes nothing.
func tempDir(t, name string, w trust.Who) (string, error) {
	base, err := tempBase(t, name, trust.Who{FileSystems: w.FileSystems, Mounts: w.Mounts, Overflow: w.Overflow})
	if err != nil {
		return "", err
	}
	return filepath.Join(base, name), nil
}

// tempBase is t, the system's temp folder, as what it names, each link of its way judged before it
// is read: trust walks t's folder name with links followed (no NoLinks), so each link passes
// trust's own rule (its owner, its access list, the hold right in a sticky folder) before its
// target is read, and the walk ends below t, since a sticky folder as the last name is refused.
// name not there is that walk's pass. t is then read through the links the walk passed, which only
// an account trust trusts can change, and temp judges the whole answer again with no link. who is
// the walk's: Temp's FileSystems and Mounts, and for TempOverflow Overflow.
func tempBase(t, name string, who trust.Who) (string, error) {
	if _, err := trust.Path(filepath.Join(t, name), trust.PrivateFolder, who); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return realPath(t)
}

// temp is Temp's folder dir. between, set by a test alone and run only under testing.Testing(),
// runs between the check and the make, where another account would swap a folder of the way.
// listless, set by a test alone and read only under testing.Testing() (in winapi), takes every
// volume as one that keeps no access lists.
func temp(dir string, apart []string, between func(), listless bool) (string, error) {
	return tempAs(dir, trust.Who{NoLinks: true, Apart: apart}, between, listless)
}

// tempAs is temp, its walks judging by who, which holds NoLinks and the apart folders, and for
// TempOverflow Overflow.
func tempAs(dir string, who trust.Who, between func(), listless bool) (string, error) {
	apart := who.Apart
	for _, a := range apart {
		if err := notDevice("temp", a); err != nil {
			return "", err
		}
		if _, err := sysStat(a); err != nil { // before anything is made
			return "", err
		}
	}
	_, err := trust.Path(dir, trust.PrivateFolder, who)
	switch {
	case missing(err, dir):
		// The walk judged every folder above dir as it judges one above the last name, and ended
		// at dir, which is not there: that is its pass. Mkdir makes no name that is there by now.
		if between != nil && testing.Testing() {
			between()
		}
		if err := newFolder(dir, listless); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	case err != nil:
		return "", err
	}
	got, err := trust.Path(dir, trust.PrivateFolder, who)
	if err != nil {
		return "", err
	}
	if err := holdsNone(got, apart); err != nil {
		return "", err
	}
	return got, nil
}

// missing is whether err is the walk's pass at dir: a name not there, and the name is dir itself.
// A name not there above dir, or one the walk read for an apart folder, is a refusal, so nothing is
// made.
func missing(err error, dir string) bool {
	var pe *fs.PathError
	return errors.Is(err, fs.ErrNotExist) && errors.As(err, &pe) && pe.Path == dir
}

// holdsNone refuses dir when it holds a folder of apart: each one's way, as written and as its links
// resolve, is read by file ID, with no judgement, and a folder of it that is dir is ErrInside.
func holdsNone(dir string, apart []string) error {
	d, err := sysStat(dir)
	if err != nil {
		return err
	}
	if err := indexAtPath(dir, d, dir, changedWalk(dir)); err != nil {
		return err
	}
	for _, a := range apart {
		real, err := realPath(a)
		if err != nil {
			return err
		}
		for _, p := range []string{a, real} {
			on, err := onWay(p, d)
			if err != nil {
				return err
			}
			if on {
				return fmt.Errorf("the temp folder %s holds %s, a folder it is kept apart from: %w", dir, a, trust.ErrInside)
			}
		}
	}
	return nil
}

// onWay is whether d is p or a folder above it, each read through its links by file ID.
func onWay(p string, d os.FileInfo) (bool, error) {
	for ; ; p = filepath.Dir(p) {
		f, err := sysStat(p)
		if err != nil {
			return false, err
		}
		if err := indexAtPath(p, f, p, changedWalk(p)); err != nil {
			return false, err
		}
		if os.SameFile(f, d) {
			return true, nil
		}
		if filepath.Dir(p) == p {
			return false, nil
		}
	}
}

// changedWalk is the refusal when a folder on the apart-walk is not the one looked at when its file
// index is read, so it changed under the walk; nothing is made.
func changedWalk(path string) error {
	return fmt.Errorf("%s changed between its look and the read of its file index, and nothing was made: %w", path, fs.ErrInvalid)
}
