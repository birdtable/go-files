// Package keep holds bytes by key across processes, each entry held by the fileprint print of the
// files its bytes were read from, so a program can answer again from disk while none of those files
// moved, and reads afresh once one did.
//
// Each entry is a file of its own in a folder the caller names, written by write.FileIn beneath an
// os.Root of the folder: a temp file beside it, renamed over, so a reader sees the old entry or the
// new one and never half of one. Two writers of one key both write a true answer and the last
// rename wins; no lock is taken, so no reader waits.
//
// It trusts an entry only where no other account could have written it, and owner and mode alone
// are not that test: an access list can let another account write a file of mode 0600. The folder
// is a real folder, no link, owned by this account, open to no group or other, and carries no access
// list; each entry is a regular file of mode 0600 exactly, of this account, with one name and no
// access list, no larger than MaxEntry. Any list is doubt, one that only denies included. Each is
// checked on every read, and the whole key is kept in the entry and compared, so two keys whose
// names clash are two misses. Any doubt is a miss, never an error to the caller: an entry that
// fails a check, is cut short, does not parse, holds another key, or whose print does not decode or
// has moved.
//
// The folder holds at most MaxEntries entries: a write that finds more removes the oldest by
// modification time, and removes the temp files of entries a killed writer left more than an hour
// ago. It removes only keep's own files: a file reached through the folder with no link followed,
// with keep's head and version, and for a temp file a temp file's name as well. The folder should
// be keep's alone. A removal that races another process is a miss for someone, never a wrong answer.
//
// Off Linux and macOS nothing is kept: Open makes no folder, every Get is a miss and every Put
// keeps nothing. A Windows stat gives no change time, so a file written in place with its size kept
// and its time set back would leave a print standing, and fileprint writes no print there that reads
// back as standing. On the other Unixes keep reads no access list, so it cannot tell that no other
// account could write an entry.
package keep

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/fileprint"
	"github.com/birdtable/go-files/write"
)

// MaxEntry is the most bytes one entry's file may hold: its key, its print and its value, with
// their lengths and the entry's head. A larger entry is never written, and one found on disk is a
// miss.
const MaxEntry = 1 << 20

// MaxEntries is the most entries the folder holds. A write that finds more removes the oldest.
const MaxEntries = 1024

// staleTemp is how old a temp file of an entry must be before a write removes it as a killed
// writer's.
const staleTemp = time.Hour

var (
	// ErrNotTrusted is Open's and Put's error for a folder that is a link, is not a folder, is
	// another account's, is open to its group or to others, or carries an access list: an entry in
	// it could be another account's.
	ErrNotTrusted = errors.New("is not a folder of this account's alone: a link, not a folder, another account's, open to its group or others, or carrying an access list")

	// ErrTooLarge is Put's error for an entry past MaxEntry, which is not written.
	ErrTooLarge = fmt.Errorf("the entry is past %d bytes, so it is not kept", MaxEntry)
)

// entryVersion is the version of an entry's layout, in its head and in the hash that names it, so
// an entry another go-files wrote is a miss.
const entryVersion = 1

// entryMagic leads every entry.
const entryMagic = "go-files keep\x00"

// A Store holds bytes by key in one folder. It is safe for use by several goroutines.
type Store struct {
	root *os.Root // nil on Windows, where nothing is kept
	uid  int      // the account entries and the folder must be
	max  int      // MaxEntries; a test's own bound
	// restat is a test's change to what a stat of the folder (".") or an entry found, read only
	// under testing.Testing(): no test can make a file another account's.
	restat func(name string, fi fs.FileInfo) fs.FileInfo
}

// Open is the store in folder, an absolute, clean path. It makes the folder, and any folder above
// it that is missing, with mode 0700, and refuses with ErrNotTrusted a folder that is a link, is not
// a folder, is not this account's, has a group or other bit, or carries an access list, one it made
// that inherited a list from the folder above among them: the list is refused, never taken off. The
// folder should be keep's alone: keep removes only its own files from it, but a file of another's
// there is read past on each write. It holds the folder open until Close, so a folder renamed away
// or swapped afterwards is not followed. Off Linux and macOS it makes nothing and its Store keeps
// nothing.
func Open(folder string) (*Store, error) { return openWith(folder, nil) }

func openWith(folder string, restat func(string, fs.FileInfo) fs.FileInfo) (*Store, error) {
	if !filepath.IsAbs(folder) || filepath.Clean(folder) != folder {
		return nil, fmt.Errorf("keep: %q is not an absolute, clean path: %w", folder, fs.ErrInvalid)
	}
	s := &Store{uid: account(), max: MaxEntries, restat: restat}
	root, err := s.open(folder)
	if err != nil {
		return nil, fmt.Errorf("keep: %s: %w", folder, err)
	}
	s.root = root
	return s, nil
}

// Close lets go of the folder. Every Get after it is a miss, and every Put an error.
func (s *Store) Close() error {
	if s.root == nil {
		return nil
	}
	if err := s.root.Close(); err != nil {
		return fmt.Errorf("keep: %w", err)
	}
	return nil
}

// Get is the value kept at key, and true, while the entry is whole, trusted, holds key, and its
// print has not moved. Anything else is nil and false, never an error.
func (s *Store) Get(key string) ([]byte, bool) {
	if s.root == nil || !s.folderTrusted() {
		return nil, false
	}
	b, ok := s.read(name(key))
	if !ok {
		return nil, false
	}
	k, print, val, ok := decodeEntry(b)
	if !ok || k != key {
		return nil, false
	}
	p, err := fileprint.DecodePrint(print)
	if err != nil {
		return nil, false
	}
	if _, moved := p.Moved(); moved {
		return nil, false
	}
	return val, true
}

// Put keeps val at key, held by p, which the caller took across the read of val. A print that is
// not settled keeps nothing, and is no error. An entry past MaxEntry is ErrTooLarge, a folder no
// longer trusted ErrNotTrusted, and a write that fails its error; each keeps nothing. On Windows it
// keeps nothing.
func (s *Store) Put(key string, val []byte, p fileprint.Print) error {
	if s.root == nil || !p.Settled() {
		return nil
	}
	print, err := p.MarshalBinary()
	if err != nil {
		return fmt.Errorf("keep: %w", err)
	}
	b := encodeEntry(key, print, val)
	if len(b) > MaxEntry {
		return fmt.Errorf("keep: %w", ErrTooLarge)
	}
	if !s.folderTrusted() {
		return fmt.Errorf("keep: %s: %w", s.root.Name(), ErrNotTrusted)
	}
	n := name(key)
	s.sweep(n)
	if err := write.FileIn(s.root, n, b, write.NoSync()); err != nil {
		return fmt.Errorf("keep: %w", err)
	}
	return nil
}

// stat is what a stat found of name, beneath the folder, as a test changes it.
func (s *Store) stat(name string, fi fs.FileInfo) fs.FileInfo {
	if s.restat != nil && testing.Testing() {
		return s.restat(name, fi)
	}
	return fi
}

// folderTrusted is whether the folder held open is still a folder of this account's alone.
func (s *Store) folderTrusted() bool {
	_, ok := s.heldFolder()
	return ok
}

// heldFolder is the stat of the folder held open, and whether it is a folder of this account's
// alone: trusted by its owner and mode, and carrying no access list, read on a handle of its own.
func (s *Store) heldFolder() (fs.FileInfo, bool) {
	d, err := s.root.Open(".")
	if err != nil {
		return nil, false
	}
	defer d.Close() //nolint:errcheck // read only: a close that fails loses nothing
	fi, err := d.Stat()
	if err != nil {
		return nil, false
	}
	return fi, s.trusted(s.stat(".", fi), true) && unlisted(d)
}

// read is the whole of the entry at name, while it is a trusted entry.
func (s *Store) read(name string) ([]byte, bool) {
	look, err := s.root.Lstat(name)
	if err != nil || !look.Mode().IsRegular() {
		return nil, false
	}
	f, err := s.openEntry(name)
	if err != nil {
		return nil, false
	}
	defer f.Close() //nolint:errcheck // read only: a close that fails loses nothing
	fi, err := f.Stat()
	if err != nil || !os.SameFile(look, fi) {
		return nil, false
	}
	if fi = s.stat(name, fi); !s.trusted(fi, false) || fi.Size() > MaxEntry || !unlisted(f) {
		return nil, false
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxEntry+1))
	if err != nil || int64(len(b)) != fi.Size() {
		return nil, false
	}
	return b, true
}

// name is the file name of key's entry: the SHA-256 of the entry version and key, in hex.
func name(key string) string {
	h := sha256.New()
	h.Write([]byte{entryVersion})
	h.Write([]byte(key))
	return hex.EncodeToString(h.Sum(nil))
}

// isEntry is whether n is an entry's file name.
func isEntry(n string) bool {
	if len(n) != 2*sha256.Size {
		return false
	}
	_, err := hex.DecodeString(n)
	return err == nil && strings.ToLower(n) == n
}

// isTemp is whether n is the name write.FileIn gives an entry's temp file: a dot, the entry's
// name, a dot and a random hex part, and ".tmp".
func isTemp(n string) bool {
	rest, ok := strings.CutPrefix(n, ".")
	if !ok || len(rest) < 2*sha256.Size+1 || !isEntry(rest[:2*sha256.Size]) || rest[2*sha256.Size] != '.' {
		return false
	}
	mid, ok := strings.CutSuffix(rest[2*sha256.Size+1:], ".tmp")
	if !ok || mid == "" {
		return false
	}
	_, err := hex.DecodeString(mid)
	return err == nil
}

// sweep removes the temp files of entries older than staleTemp, and the oldest entries but keep
// while the folder holds max or more besides keep, so that keep's write leaves it at max. Only a
// file that is keep's own (own) is counted or removed: another file in the folder, with an entry's
// name or a temp file's or none, is passed over. Each failure is passed over too: a removal that
// races another process's is a miss for someone.
func (s *Store) sweep(keep string) {
	d, err := s.root.Open(".")
	if err != nil {
		return
	}
	names, err := d.Readdirnames(-1)
	d.Close() //nolint:errcheck,gosec // read only: a close that fails loses nothing
	if err != nil {
		return
	}
	type aged struct {
		name string
		mod  time.Time
	}
	var entries []aged
	cutoff := time.Now().Add(-staleTemp)
	for _, n := range names {
		switch {
		case isEntry(n) && n != keep:
			entries = append(entries, aged{name: n})
		case isTemp(n):
			if fi, ok := s.own(n); ok && fi.ModTime().Before(cutoff) {
				s.root.Remove(n) //nolint:errcheck,gosec // a removal that races another's is passed over
			}
		}
	}
	if len(entries) < s.max {
		return
	}
	owned := entries[:0]
	for _, e := range entries {
		if fi, ok := s.own(e.name); ok {
			owned = append(owned, aged{name: e.name, mod: fi.ModTime()})
		}
	}
	if len(owned) < s.max {
		return
	}
	slices.SortFunc(owned, func(a, b aged) int { return a.mod.Compare(b.mod) })
	for _, e := range owned[:len(owned)-s.max+1] {
		s.root.Remove(e.name) //nolint:errcheck,gosec // a removal that races another's is passed over
	}
}

// own is the stat of the file at name, and true, where it is keep's own: a regular file, opened
// beneath the folder without following a link at it, whose head is an entry's magic and version.
func (s *Store) own(name string) (fs.FileInfo, bool) {
	f, err := s.openEntry(name)
	if err != nil {
		return nil, false
	}
	defer f.Close() //nolint:errcheck // read only: a close that fails loses nothing
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil, false
	}
	head := make([]byte, len(entryMagic)+1)
	if _, err := io.ReadFull(f, head); err != nil || !bytes.Equal(head, append([]byte(entryMagic), entryVersion)) {
		return nil, false
	}
	return fi, true
}

// encodeEntry is an entry's bytes: its head; the key, the print and the value, each led by its
// length; and the SHA-256 of all before it, so an entry cut short or written over in part does not
// parse.
func encodeEntry(key string, print, val []byte) []byte {
	b := make([]byte, 0, len(entryMagic)+1+3*binary.MaxVarintLen64+len(key)+len(print)+len(val)+sha256.Size)
	b = append(b, entryMagic...)
	b = append(b, entryVersion)
	b = binary.AppendUvarint(b, uint64(len(key)))
	b = append(b, key...)
	b = binary.AppendUvarint(b, uint64(len(print)))
	b = append(b, print...)
	b = binary.AppendUvarint(b, uint64(len(val)))
	b = append(b, val...)
	sum := sha256.Sum256(b)
	return append(b, sum[:]...)
}

// decodeEntry reads back what encodeEntry wrote, and false for any other bytes: another head or
// version, a length past the end, bytes past the value but the sum, a sum that does not match, or
// bytes encodeEntry would write otherwise.
func decodeEntry(b []byte) (key string, print, val []byte, ok bool) {
	if len(b) < sha256.Size {
		return "", nil, nil, false
	}
	body, sum := b[:len(b)-sha256.Size], b[len(b)-sha256.Size:]
	if got := sha256.Sum256(body); !bytes.Equal(got[:], sum) {
		return "", nil, nil, false
	}
	rest, ok := bytes.CutPrefix(body, []byte(entryMagic))
	if !ok || len(rest) == 0 || rest[0] != entryVersion {
		return "", nil, nil, false
	}
	k, rest, ok := field(rest[1:])
	if !ok {
		return "", nil, nil, false
	}
	if print, rest, ok = field(rest); !ok {
		return "", nil, nil, false
	}
	if val, rest, ok = field(rest); !ok || len(rest) != 0 || !bytes.Equal(encodeEntry(string(k), print, val), b) {
		return "", nil, nil, false
	}
	return string(k), print, val, true
}

// field takes a length and that many bytes from the front of b.
func field(b []byte) (f, rest []byte, ok bool) {
	n, w := binary.Uvarint(b)
	if w <= 0 {
		return nil, nil, false
	}
	if b = b[w:]; n > uint64(len(b)) {
		return nil, nil, false
	}
	return b[:n], b[n:], true
}
