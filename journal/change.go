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
// Recover to put back.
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
		err = j.add(record{Kind: kindBegin, Run: id, Time: time.Now().UTC().Format(time.RFC3339Nano), Extra: raw})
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
// A failed operation fails the change: every later operation and Done refuse, and the caller
// calls RollBack.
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
		effect: func(now sum) error {
			w := o.write
			if now == (sum{}) {
				w = append(w, write.NoReplace())
			} else {
				w = append(w, write.IfHolds(now))
			}
			return changed(write.FileIn(c.root, filepath.FromSlash(name), content, w...))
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
	open := func() (*os.File, error) {
		f, err := confine.Open(c.root, filepath.FromSlash(name), os.O_RDWR|os.O_APPEND, 0)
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
	return c.op(name, step{kind: opAppend, open: open, after: after, effect: func(sum) error {
		if held == nil {
			return changed(write.FileIn(c.root, filepath.FromSlash(name), data, write.NoReplace()))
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
		effect: func(now sum) error { return changed(write.RemoveIn(c.root, filepath.FromSlash(name), now)) }})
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
			if err = c.j.rollBack(r, c.root); err != nil && c.standsDone() {
				err = fmt.Errorf("journal: run %q: %w: %w", c.id, ErrDone, err)
			}
		case r.outcome != outcomeRolledBack:
			err = c.j.rollBack(r, c.root)
		}
	}
	if err != nil {
		return errors.Join(err, c.release())
	}
	return c.ended(outcomeRolledBack)
}

// standsDone answers whether the journal, read again, holds the run ended done: a roll back that
// failed before its first put-back record was whole has not reopened it.
func (c *Change) standsDone() bool {
	b, err := read(c.j.dir)
	if err != nil {
		return false
	}
	r := b.find(c.id)
	return r != nil && r.outcome == outcomeDone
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

// step is one operation, as op runs it: its kind, whether it is Shared, the open of a file held
// from its read to its write where it holds one, a check of the digest read, the digest after
// from the bytes before, and the change itself.
type step struct {
	kind   string
	shared bool
	open   func() (*os.File, error)
	check  func(sum) error
	after  func([]byte) sum
	effect func(sum) error
}

// op runs one operation on name: the file read, through s.open's file where given, and s.check
// run on its digest; its old bytes kept and journalled the first time the run touches it; the
// step journalled with the digest after; the file changed by s.effect; and read back against that
// digest.
func (c *Change) op(name string, s step) error {
	if err := c.usable(); err != nil {
		return err
	}
	return c.fail(func() error {
		f, old, now, err := c.keep(name, s.open, s.check)
		if err != nil {
			return err
		}
		next := s.after(old)
		if err := c.j.add(record{Kind: kindStep, Run: c.id, Name: name, Op: s.kind, After: sumText(next), Shared: s.shared}); err != nil {
			return err
		}
		f.After = next
		c.j.at("before write")
		if err := s.effect(now); err != nil {
			return err
		}
		c.j.at("after write")
		if got, err := digest(c.root, name); err != nil || got != next {
			return fmt.Errorf("journal: %s does not read back as written: %w", name, errors.Join(err, ErrChanged))
		}
		return nil
	}())
}

// keep reads name, through open's file where given, and answers its file, bytes and digest, zero
// where it is not there, once check passes it. The first time the run touches name, its bytes are
// written to its copy, flushed, before its kept record is journalled. A later operation must find
// the file holding the last step's digest, or it is ErrChanged.
func (c *Change) keep(name string, open func() (*os.File, error), check func(sum) error) (*file, []byte, sum, error) {
	local, err := confine.Local(name)
	if err != nil || filepath.ToSlash(local) != name || name == "." || !utf8.ValidString(name) {
		return nil, nil, sum{}, fmt.Errorf("journal: %q is not a clean, local, slash-separated UTF-8 name: %w", name, errors.Join(err, fs.ErrInvalid))
	}
	key := fold(name)
	if other, ok := c.keys[key]; ok && other != name {
		return nil, nil, sum{}, fmt.Errorf("journal: %q is %q to a folder that folds case: %w", name, other, fs.ErrInvalid)
	}
	shut := open == nil
	if shut {
		open = func() (*os.File, error) { return confine.Open(c.root, local, os.O_RDONLY, 0) }
	}
	data, now, mode, err := readHeld(open, shut)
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
