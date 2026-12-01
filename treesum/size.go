package treesum

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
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
	return treeSize(root, name, maxEntries, func(string, string) {})
}

// sizer is one TreeSize's state: what it counted, the entries the cap leaves, whether a name was
// left for the cap, the top's device and the files of several names already counted.
type sizer struct {
	u       Usage
	left    int
	over    bool
	dev     any
	seen    map[fileKey]bool
	reached func(step, at string)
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

func treeSize(root *os.Root, name string, maxEntries int, reached func(step, at string)) (Usage, error) {
	if maxEntries < 0 {
		return Usage{}, fmt.Errorf("a cap of %d entries: %w", maxEntries, ErrTooMany)
	}
	dir, look, err := openTop(root, name)
	if err != nil {
		return Usage{}, err
	}
	s := &sizer{left: maxEntries, dev: deviceOf(look), seen: map[fileKey]bool{}, reached: reached}
	if err := errors.Join(s.folder(dir, "."), dir.Close()); err != nil {
		return s.u, err
	}
	if s.over {
		return s.u, &fs.PathError{Op: opSize, Path: ".", Err: fmt.Errorf("it holds more than %d entries: %w", maxEntries, ErrTooMany)}
	}
	return s.u, nil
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
	s.u.Entries++
	if t := look.ModTime(); t.After(s.u.Newest) {
		s.u.Newest = t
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
	return errors.Join(s.folder(sub, p), sub.Close())
}

// add counts the space and the length of the entry look found at name in dir, at p, a file of
// several names once.
func (s *sizer) add(dir *os.Root, name, p string, look fs.FileInfo) error {
	h, err := heldBy(dir, name, p, look)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if h.names > 1 {
		if s.seen[h.key] {
			return nil
		}
		s.seen[h.key] = true
	}
	s.u.Bytes += h.bytes
	s.u.Apparent += h.length
	return nil
}
