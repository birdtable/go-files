package treesum

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/go-files/confine"
)

const opSize = "size"

// Usage is what a tree holds, as TreeSize answers it. A file with several names in the tree, a hard
// link, is counted once in Bytes and Apparent, by its volume and its file ID, and in Entries once
// for each name.
type Usage struct {
	Bytes    int64     // the space its files and links hold on the disk: their blocks on Unix, their allocation on Windows
	Apparent int64     // the sum of its files' and links' lengths
	Entries  int       // the names walked, folders, files and links, the top folder aside
	Newest   time.Time // the latest modification time of any name walked; zero in an empty tree
}

// GitFolder is a folder named .git that TreeSizeGit met: its path from the top it walked, in the
// system's form, so that filepath.Join of the top's name and it is a name TreeSize takes, and what it
// holds, as TreeSize of that folder answers it.
type GitFolder struct {
	Path  string
	Usage Usage
}

// ErrTooMany is matched by TreeSize's refusal of a tree with more entries than its cap.
var ErrTooMany = errors.New("the tree holds more entries than the cap")

// TreeSize walks the folder tree at name in root by handle, following no link, and answers what it
// holds, as du -x counts it but for the folders' own blocks. name is clean and local, as Sum takes
// it. A link, a junction or another reparse point, a device, a FIFO and a socket are each counted as
// one entry with its own size, and never opened; a folder on another device than the top, a volume
// mounted there, is counted as one entry and not walked. A name removed while the tree is walked is
// not counted.
//
// A tree with more than maxEntries entries is refused with an error matching ErrTooMany and the
// Usage of the maxEntries entries it walked, so a caller can say "at least" that much; a cap below
// zero is refused before anything is read. The cap bounds the depth too: each folder on the way
// down stays open while its names are taken, so a chain of folders as deep as the cap holds as
// many open at once, and a walk the system refuses for them is refused with its error. A folder
// swapped between its look and its open is refused, matching confine.ErrOutside, and a Windows
// folder with no 64-bit index, matching write.ErrNoFileIndex, as Sum refuses them.
func TreeSize(root *os.Root, name string, maxEntries int) (Usage, error) {
	u, _, err := treeSize(root, name, maxEntries, false, func(string, string) {})
	return u, err
}

// TreeSizeGit is TreeSize, and answers too, from the same walk, each folder named .git below the top,
// sorted by its path, with what it holds as TreeSize of it answers: a file with a second name outside
// it is counted in its Usage, and once in the tree's. Its names count in the tree's Usage as any
// others do, and the names below it are not looked at for another: a .git folder inside one is its
// content. A .git that is a file, a link or a volume mounted in the tree is counted as TreeSize
// counts it and not answered, and a name is .git by its bytes alone, whatever the volume's case.
// Refused over its cap, it answers the .git folders it met and what it walked of each.
func TreeSizeGit(root *os.Root, name string, maxEntries int) (Usage, []GitFolder, error) {
	return treeSize(root, name, maxEntries, true, func(string, string) {})
}

// sizer is one TreeSize's state: what it counted, the entries the cap leaves, whether a name was
// left for the cap, the top's device and the files of several names already counted, and for
// TreeSizeGit the .git folders met and what the one being walked holds.
type sizer struct {
	u       Usage
	left    int
	over    bool
	dev     any
	seen    map[fileKey]bool
	reached func(step, at string)
	gits    bool
	found   []GitFolder
	git     *Usage
	gitSeen map[fileKey]bool
}

// held is what one entry holds: its space on the disk, its length, its count of names and the key
// a file of several names is counted once by.
type held struct {
	bytes, length int64
	names         uint64
	key           fileKey
}

// fileKey is a file's identity: its device or volume, in its system's own type, and its file ID.
type fileKey struct {
	dev any
	ino uint64
}

func treeSize(root *os.Root, name string, maxEntries int, gits bool, reached func(step, at string)) (Usage, []GitFolder, error) {
	if maxEntries < 0 {
		return Usage{}, nil, fmt.Errorf("a cap of %d entries: %w", maxEntries, ErrTooMany)
	}
	dir, look, err := openTop(root, name)
	if err != nil {
		return Usage{}, nil, err
	}
	s := &sizer{left: maxEntries, dev: deviceOf(look), seen: map[fileKey]bool{}, reached: reached, gits: gits}
	err = errors.Join(s.folder(dir, "."), dir.Close())
	slices.SortFunc(s.found, func(a, b GitFolder) int { return strings.Compare(a.Path, b.Path) })
	if err == nil && s.over {
		err = &fs.PathError{Op: opSize, Path: ".", Err: fmt.Errorf("it holds more than %d entries: %w", maxEntries, ErrTooMany)}
	}
	return s.u, s.found, err
}

// folder lists dir, at the slash path at, and takes each name in it the cap leaves room for. A name
// is reserved as it is listed, so the names held at once, in every folder open, are maxEntries.
func (s *sizer) folder(dir *os.Root, at string) error {
	f, err := confine.Open(dir, ".", os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	var names []string
	for !s.over {
		batch, err := f.Readdirnames(256)
		for _, n := range batch {
			if s.left == 0 {
				s.over = true
				break
			}
			s.left--
			names = append(names, n)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errors.Join(err, f.Close())
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	for _, n := range names {
		if err := s.take(dir, n, path.Join(at, n)); err != nil {
			return err
		}
	}
	return nil
}

// take counts the name in dir, at p, and walks it when it is a folder on the top's device.
func (s *sizer) take(dir *os.Root, name, p string) error {
	look, err := lookAt(dir, name, p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // removed since the listing
	}
	if err != nil {
		return err
	}
	named(&s.u, look)
	if s.git != nil {
		named(s.git, look)
	}
	if m := look.Mode(); !m.IsDir() || m&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return s.add(dir, name, p, look)
	}
	if deviceOf(look) != s.dev {
		return nil // a volume mounted here: its name is counted, and nothing below it
	}
	s.reached(stepFolder, p)
	sub, err := enter(dir, name, p, look)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !s.gits || s.git != nil || name != ".git" {
		return errors.Join(s.folder(sub, p), sub.Close())
	}
	s.git, s.gitSeen = &Usage{}, map[fileKey]bool{}
	err = errors.Join(s.folder(sub, p), sub.Close())
	s.found = append(s.found, GitFolder{Path: filepath.FromSlash(p), Usage: *s.git})
	s.git, s.gitSeen = nil, nil
	return err
}

// named counts one name, whose look is look, in u.
func named(u *Usage, look fs.FileInfo) {
	u.Entries++
	if t := look.ModTime(); t.After(u.Newest) {
		u.Newest = t
	}
}

// add counts the space and the length of the entry look found at name in dir, at p, a file of
// several names once, in the tree and in the .git folder being walked.
func (s *sizer) add(dir *os.Root, name, p string, look fs.FileInfo) error {
	h, err := heldBy(dir, name, p, look)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	count(&s.u, s.seen, h)
	if s.git != nil {
		count(s.git, s.gitSeen, h)
	}
	return nil
}

// count adds what h holds to u, a file of several names once by seen.
func count(u *Usage, seen map[fileKey]bool, h held) {
	if h.names > 1 {
		if seen[h.key] {
			return
		}
		seen[h.key] = true
	}
	u.Bytes += h.bytes
	u.Apparent += h.length
}
