package journal

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/write"
)

// A Change is one run, begun and not yet done or rolled back. It holds the journal's lock until
// Done or RollBack. It is not safe for use by several goroutines at once.
type Change struct {
	j      *Journal
	l      *lock.Lock
	root   *os.Root
	id     string
	files  map[string]*file
	keys   map[string]string // each file's name by its folded key
	failed error
}

// Option is one way a Replace differs from write.FileIn's plain write.
type Option func(*options)

type options struct {
	write  []write.Option
	shared bool
	mode   bool
	holds  *sum
}

// Mode is write.Mode: the file's mode, exactly.
func Mode(perm fs.FileMode) Option {
	return func(o *options) { o.write, o.mode = append(o.write, write.Mode(perm)), true }
}

// Shared is write.Shared: a file other accounts read. A roll back puts the file back as Shared on
// Windows where the run's last operation on it was Shared.
func Shared() Option {
	return func(o *options) { o.write, o.shared = append(o.write, write.Shared()), true }
}

// KeepMode is write.KeepMode: the mode of the file replaced is kept.
func KeepMode() Option { return func(o *options) { o.write = append(o.write, write.KeepMode()) } }

// KeepOwner is write.KeepOwner: the owner of the file replaced is kept. A roll back does not keep
// it: the file put back is this account's.
func KeepOwner() Option { return func(o *options) { o.write = append(o.write, write.KeepOwner()) } }

// IfHolds is write.IfHolds: the file is replaced only if, when it is read to be kept, it holds what
// has this SHA-256. One that holds anything else fails the change with ErrChanged, with nothing
// kept or journalled.
func IfHolds(s [sha256.Size]byte) Option { return func(o *options) { o.holds = &s } }

// Begin begins run id on root: 1 to 64 of A-Z, a-z, 0-9, _ and -, refused matching fs.ErrInvalid
// otherwise, and matching fs.ErrExist where the journal holds it already, in any case. extra is the
// caller's own JSON, or nil; it is kept compacted and handed back by Runs, and never read. Begin
// takes the journal's lock, not waiting, and holds it until Done or RollBack: a holder is refused
// with lock's error, which names it. With a run open in the journal it refuses with ErrOpen and
// changes nothing: the caller runs Recover first. The library starts no recovery of its own. A
// Begin that fails after its record is written leaves the run open, with nothing changed for
// Recover to put back. Copies that a stopped Forget left under id, in any case, are removed before
// the record is written.
func (j *Journal) Begin(id string, root *os.Root, extra []byte) (*Change, error) {
	if err := validRun(id); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if extra != nil {
		var b bytes.Buffer
		if err := json.Compact(&b, extra); err != nil {
			return nil, fmt.Errorf("journal: extra is not JSON: %w", errors.Join(err, fs.ErrInvalid))
		}
		raw = b.Bytes()
	}
	l, b, err := j.take(id)
	if err != nil {
		return nil, err
	}
	switch other := b.byKey[runKey(id)]; {
	case b.openRun() != nil:
		err = ErrOpen
	case other != nil:
		err = fmt.Errorf("journal: the journal holds run %q: %w", other.id, fs.ErrExist)
	default:
		if err = j.sweep(func(key string) bool { return key == runKey(id) }); err == nil {
			err = j.add(record{Kind: kindBegin, Run: id, Time: time.Now().UTC().Format(time.RFC3339Nano), Extra: raw})
		}
	}
	if err == nil {
		var d *os.Root
		if d, err = confine.MkdirPrivate(j.dir, filepath.Join("copies", id)); err == nil {
			err = d.Close()
		}
	}
	if err != nil {
		return nil, errors.Join(err, l.Release())
	}
	return &Change{j: j, l: l, root: root, id: id, files: map[string]*file{}, keys: map[string]string{}}, nil
}

// Replace replaces the whole content of name, beneath the root, with content, as write.FileIn
// does with opts, once its old bytes are kept and the step journalled. A file that was not there
// is made, as write.NoReplace makes one: one that appears before the write fails with ErrChanged.
// The write is made with write.IfHolds of the digest just kept, so a file changed between its copy
// and its write is refused with ErrChanged and never written over. No operation makes a folder.
// Every operation reads and writes in one folder, held from the read to the write: a name through a
// link at any folder, at the read or the write, or with a folder a system cannot open with no link
// followed, is refused matching confine.ErrOutside, with nothing written. RollBack, Recover and
// Undo put each file back in its folder held so too. A failed operation fails
// the change: every later operation and Done refuse, and the caller calls RollBack.
func (c *Change) Replace(name string, content []byte, opts ...Option) error {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if o.shared && o.mode {
		return c.fail(fmt.Errorf("journal: Shared with Mode: %w", fs.ErrInvalid))
	}
	check := func(now sum) error {
		if o.holds != nil && *o.holds != now {
			return fmt.Errorf("journal: %s: %w", name, ErrChanged)
		}
		return nil
	}
	return c.op(name, step{kind: opReplace, shared: o.shared, check: check,
		after: func([]byte) sum { return sha256.Sum256(content) },
		effect: func(d *folder, now sum) error {
			w := o.write
			if now == (sum{}) {
				w = append(w, write.NoReplace())
			} else {
				w = append(w, write.IfHolds(now))
			}
			return changed(write.FileIn(d.root, d.base, content, w...))
		}})
}

// Append adds data to the end of name, beneath the root, as given, in one write flushed after,
// once its old bytes are kept and the step journalled. The file is held open from its read to its
// write, so the bytes kept are the bytes written after. A file that was not there is made
// owner-only, as write.FileIn with write.NoReplace makes one. A write that fails, part way or
// whole, is cut back through the file held to the length read, and flushed, so a roll back finds
// the old bytes; only where the file holds that length and the bytes the write made, and no more:
// a file another hand wrote to as well is left for the roll back to refuse with ErrChanged.
func (c *Change) Append(name string, data []byte) (err error) {
	var held *os.File
	var size int64 // the length read, which a failed write is cut back to
	defer func() {
		if held != nil {
			err = c.fail(errors.Join(err, held.Close()))
		}
	}()
	open := func(d *folder) (*os.File, error) {
		f, err := confine.Open(d.root, d.base, os.O_RDWR|os.O_APPEND, 0)
		if err == nil {
			held = f
		}
		return f, err
	}
	after := func(old []byte) sum {
		size = int64(len(old))
		h := sha256.New()
		h.Write(old)
		h.Write(data)
		var s sum
		h.Sum(s[:0])
		return s
	}
	return c.op(name, step{kind: opAppend, open: open, after: after, effect: func(d *folder, _ sum) error {
		if held == nil {
			return changed(write.FileIn(d.root, d.base, data, write.NoReplace()))
		}
		if n, err := held.Write(data); err != nil {
			return errors.Join(err, cutBack(held, size, n))
		}
		return held.Sync()
	}})
}

// cutBack cuts f back to size, and flushes it, where it holds size and the n bytes a failed write
// made, and no more: a file of another length is left as it is.
func cutBack(f *os.File, size int64, n int) error {
	st, err := f.Stat()
	if err != nil || st.Size() != size+int64(n) {
		return err
	}
	return errors.Join(f.Truncate(size), f.Sync())
}

// Remove removes name, beneath the root, once its old bytes are kept and the step journalled, by
// write.RemoveIn while it holds the digest kept. A name that is not there fails the change,
// matching fs.ErrNotExist, with nothing kept or journalled.
func (c *Change) Remove(name string) error {
	check := func(now sum) error {
		if now == (sum{}) {
			return fmt.Errorf("journal: %s: %w", name, fs.ErrNotExist)
		}
		return nil
	}
	return c.op(name, step{kind: opRemove, check: check, after: func([]byte) sum { return sum{} },
		effect: func(d *folder, now sum) error { return changed(write.RemoveIn(d.root, d.base, now)) }})
}

// Done ends the run done, which makes it all-new, and lets the lock go. A failed change refuses,
// and one whose end could not be written stays failed and holds the lock, for RollBack. Once an
// end is in the journal, Done's error and RollBack's say the run is ended, and whole.
func (c *Change) Done() error {
	if err := c.usable(); err != nil {
		return err
	}
	if err := c.j.add(record{Kind: kindEnd, Run: c.id, Outcome: outcomeDone}); err != nil {
		return c.fail(err)
	}
	return c.ended(outcomeDone)
}

// RollBack rolls the run back, as Recover rolls back an open run, from the journal and never from
// memory, ends it rolled back, and lets the lock go. It reads the journal as Begin does, cutting
// off a line a failed write left short. A run whose end done reached the journal though Done
// failed is rolled back as Undo rolls one back, and a run the journal does not hold is ErrJournal.
// A roll back that fails leaves the run open: the next Begin refuses with ErrOpen until a Recover
// gets through. A run ended done whose roll back fails before it journals a put-back stands done
// instead, all-new as the journal says: the error matches ErrDone too, Begin goes on, Recover
// leaves the run, and Undo is the call that takes it back.
func (c *Change) RollBack() error {
	if c.l == nil {
		return errEnded
	}
	b, err := c.j.readCut()
	if err == nil {
		switch r := b.find(c.id); {
		case r == nil:
			err = fmt.Errorf("%w: run %q is not in it", ErrJournal, c.id)
		case r.outcome == outcomeDone:
			err = c.j.rollBackDone(r, c.root)
		case r.outcome != outcomeRolledBack:
			err = c.j.rollBack(r, c.root)
		}
	}
	if err != nil {
		return errors.Join(err, c.release())
	}
	return c.ended(outcomeRolledBack)
}

var errEnded = errors.New("journal: the change is ended, and takes no more")

// ended lets the lock go once the run's end is in the journal, ended outcome: an error says so, so
// a caller can tell it from one before the end.
func (c *Change) ended(outcome string) error {
	if err := c.release(); err != nil {
		return fmt.Errorf("journal: run %q is ended %s, and whole; only letting the lock go failed: %w", c.id, outcome, err)
	}
	return nil
}

func (c *Change) release() error {
	l := c.l
	c.l, c.failed = nil, errEnded
	return l.Release()
}

func (c *Change) usable() error {
	switch {
	case c.l == nil:
		return errEnded
	case c.failed != nil:
		return fmt.Errorf("journal: the change failed, and takes no more until RollBack: %w", c.failed)
	}
	return nil
}

func (c *Change) fail(err error) error {
	if err != nil && c.failed == nil {
		c.failed = err
	}
	return err
}

// step is one operation, as op runs it: its kind, whether it is Shared, the open, in the file's
// folder, of a file held from its read to its write where it holds one, a check of the digest
// read, the digest after from the bytes before, and the change itself, made in the file's folder.
type step struct {
	kind   string
	shared bool
	open   func(*folder) (*os.File, error)
	check  func(sum) error
	after  func([]byte) sum
	effect func(*folder, sum) error
}

// op runs one operation on name: its folder held; the file read in it, through s.open's file where
// given, and s.check run on its digest; its old bytes kept and journalled the first time the run
// touches it; the step journalled with the digest after; the folder looked at again; the file
// changed by s.effect in the held folder; and read back against that digest.
func (c *Change) op(name string, s step) error {
	if err := c.usable(); err != nil {
		return err
	}
	return c.fail(func() (err error) {
		local, err := confine.Local(name)
		if err != nil || filepath.ToSlash(local) != name || name == "." || !utf8.ValidString(name) {
			return fmt.Errorf("journal: %q is not a clean, local, slash-separated UTF-8 name: %w", name, errors.Join(err, fs.ErrInvalid))
		}
		d, err := c.j.hold(c.root, local)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, d.close()) }()
		f, old, now, err := c.keep(name, d, s.open, s.check)
		if err != nil {
			return err
		}
		next := s.after(old)
		if err := c.j.add(record{Kind: kindStep, Run: c.id, Name: name, Op: s.kind, After: sumText(next), Shared: s.shared}); err != nil {
			return err
		}
		f.After = next
		c.j.at("before write")
		if err := d.still(); err != nil {
			return err
		}
		c.j.at("folder checked")
		if err := s.effect(d, now); err != nil {
			return err
		}
		c.j.at("after write")
		if got, err := digest(c.root, name); err != nil || got != next {
			return fmt.Errorf("journal: %s does not read back as written: %w", name, errors.Join(err, ErrChanged))
		}
		return nil
	}())
}

// keep reads name in d, through open's file where given, and answers its file, bytes and digest,
// zero where it is not there, once check passes it. The first time the run touches name, its bytes
// are written to its copy, flushed, before its kept record is journalled. A later operation must
// find the file holding the last step's digest, or it is ErrChanged.
func (c *Change) keep(name string, d *folder, open func(*folder) (*os.File, error), check func(sum) error) (*file, []byte, sum, error) {
	key := fold(name)
	if other, ok := c.keys[key]; ok && other != name {
		return nil, nil, sum{}, fmt.Errorf("journal: %q is %q to a folder that folds case: %w", name, other, fs.ErrInvalid)
	}
	shut := open == nil
	if shut {
		open = func(d *folder) (*os.File, error) { return confine.Open(d.root, d.base, os.O_RDONLY, 0) }
	}
	data, now, mode, err := readHeld(func() (*os.File, error) { return open(d) }, shut)
	if err == nil && check != nil {
		err = check(now)
	}
	if err != nil {
		return nil, nil, sum{}, err
	}
	if f := c.files[name]; f != nil {
		if now != f.After {
			return nil, nil, sum{}, fmt.Errorf("journal: %s: %w", name, ErrChanged)
		}
		return f, data, now, nil
	}
	f := &file{Name: name, Copy: copyName(c.id, len(c.files)+1), Existed: now != sum{}, Before: now, After: now}
	if f.Existed {
		f.mode = mode
	}
	c.j.at("before copy")
	if err := write.FileIn(c.j.dir, filepath.FromSlash(f.Copy), data, write.NoReplace()); err != nil {
		return nil, nil, sum{}, err
	}
	c.j.at("after copy")
	if err := c.j.add(record{Kind: kindKept, Run: c.id, Name: name, Existed: f.Existed, Before: sumText(now), Mode: uint32(f.mode), Copy: f.Copy}); err != nil {
		return nil, nil, sum{}, err
	}
	c.files[name], c.keys[key] = f, name
	return f, data, now, nil
}

// A folder is a step's file's folder, held from the step's read to its write.
type folder struct {
	j         *Journal
	top, root *os.Root    // the root the name is beneath, and its folder's: top itself where dir is "."
	dir, base string      // the folder's name, as confine.Local gives it, and the file's in it
	info      fs.FileInfo // what root is; nil where dir is "."
}

// hold holds the folder of local, a name beneath top, once look finds it and os.Root opens the
// same one: os.Root follows a link that stays beneath it, so the two are compared by os.SameFile.
func (j *Journal) hold(top *os.Root, local string) (*folder, error) {
	d := &folder{j: j, top: top, root: top, dir: filepath.Dir(local), base: filepath.Base(local)}
	if d.dir == "." {
		return d, nil
	}
	look, err := d.look()
	if err != nil {
		return nil, err
	}
	if d.root, err = top.OpenRoot(d.dir); err != nil {
		return nil, err
	}
	if d.info, err = d.root.Stat("."); err == nil {
		err = d.same(look)
	}
	if err != nil {
		return nil, errors.Join(err, d.root.Close())
	}
	return d, nil
}

// still looks at d's folder again by its name, which must still lead to the folder held: a name
// moved to another folder, or a link, after the read refuses the write.
func (d *folder) still() error {
	if d.info == nil {
		return nil
	}
	look, err := d.look()
	if err != nil {
		return err
	}
	return d.same(look)
}

func (d *folder) same(look fs.FileInfo) error {
	if os.SameFile(look, d.info) {
		return nil
	}
	return &fs.PathError{Op: "hold", Path: filepath.ToSlash(d.dir), Err: fmt.Errorf("it is not the folder the read went through: %w", confine.ErrOutside)}
}

// look opens d's folder by its name with no link followed at any component, and answers what it
// is, from the open. A system that cannot open so says so with errors.ErrUnsupported, and is
// refused matching confine.ErrOutside too, so nothing is read or written by name.
func (d *folder) look() (fs.FileInfo, error) {
	var f *os.File
	err := d.j.walk
	if err == nil || !testing.Testing() {
		f, err = confine.Open(d.top, d.dir, os.O_RDONLY, 0)
	}
	if errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, confine.ErrOutside) {
		err = &fs.PathError{Op: "hold", Path: filepath.ToSlash(d.dir), Err: fmt.Errorf("%w: %w", confine.ErrOutside, err)}
	}
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	return info, errors.Join(err, f.Close())
}

// close lets the held folder go, where hold opened one.
func (d *folder) close() error {
	if d.info == nil {
		return nil
	}
	return d.root.Close()
}

// readHeld reads the plain file open opens, whole, and answers its bytes, digest and permission
// bits; a file that is not there is no bytes and the zero digest. With shut, the file is closed
// after; without, it stays the caller's.
func readHeld(open func() (*os.File, error), shut bool) (data []byte, s sum, mode fs.FileMode, err error) {
	f, err := open()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, sum{}, 0, nil
	}
	if err != nil {
		return nil, sum{}, 0, err
	}
	if shut {
		defer func() { err = errors.Join(err, f.Close()) }()
	}
	st, err := f.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = confine.ErrNotRegular
	}
	if err == nil {
		data, err = io.ReadAll(f)
	}
	if err != nil {
		return nil, sum{}, 0, err
	}
	return data, sha256.Sum256(data), st.Mode().Perm(), nil
}

// digest is the digest of name beneath root now, zero where it is not there.
func digest(root *os.Root, name string) (sum, error) {
	_, s, _, err := readHeld(func() (*os.File, error) {
		return confine.Open(root, filepath.FromSlash(name), os.O_RDONLY, 0)
	}, true)
	return s, err
}

// changed is err, matching ErrChanged too where write refused a file that changed or appeared.
func changed(err error) error {
	if errors.Is(err, write.ErrChanged) || errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%w: %w", ErrChanged, err)
	}
	return err
}

// fold is name's key, each element's confine.Portable key, or the element where it has none.
func fold(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		if k, err := confine.Portable(p); err == nil {
			parts[i] = k
		}
	}
	return strings.Join(parts, "/")
}
