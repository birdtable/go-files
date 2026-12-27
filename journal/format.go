package journal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/birdtable/go-files/confine"
)

// version is the format this package writes and the newest it reads.
const version = 1

// maxJournal is the most bytes of journal read: past it the journal is refused as ErrJournal.
const maxJournal = 1 << 30

// The kinds of record, the operations of a step and the outcomes of an end, as written.
const (
	kindBegin = "begin"
	kindKept  = "kept"
	kindStep  = "step"
	kindEnd   = "end"

	opReplace = "replace"
	opAppend  = "append"
	opRemove  = "remove"
	opPutBack = "put-back"

	outcomeDone       = "done"
	outcomeRolledBack = "rolled back"
)

var runID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// record is one line of the journal. Each kind holds only its own fields, in this order, as
// encode writes them; a line that is not byte for byte its record encoded again is refused.
type record struct {
	V       int             `json:"v"`
	Kind    string          `json:"kind"`
	Run     string          `json:"run"`
	Time    string          `json:"time,omitempty"`
	Extra   json.RawMessage `json:"extra,omitempty"`
	Name    string          `json:"name,omitempty"`
	Existed bool            `json:"existed,omitempty"`
	Before  string          `json:"before,omitempty"`
	Mode    uint32          `json:"mode,omitempty"`
	Copy    string          `json:"copy,omitempty"`
	Op      string          `json:"op,omitempty"`
	After   string          `json:"after,omitempty"`
	Shared  bool            `json:"shared,omitempty"`
	Outcome string          `json:"outcome,omitempty"`
}

// encode is the line r is written as, its newline included: compact, no HTML escaping.
func encode(r record) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(r); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// only is r with every field its kind does not hold cleared.
func only(r record) record {
	c := record{V: r.V, Kind: r.Kind, Run: r.Run}
	switch r.Kind {
	case kindBegin:
		c.Time, c.Extra = r.Time, r.Extra
	case kindKept:
		c.Name, c.Existed, c.Before, c.Mode, c.Copy = r.Name, r.Existed, r.Before, r.Mode, r.Copy
	case kindStep:
		c.Name, c.Op, c.After, c.Shared = r.Name, r.Op, r.After, r.Shared
	case kindEnd:
		c.Outcome = r.Outcome
	}
	return c
}

// sum is a SHA-256 as the journal holds it; the zero sum is a file that is not there, which no
// file's SHA-256 is.
type sum = [sha256.Size]byte

func sumText(s sum) string {
	if s == (sum{}) {
		return ""
	}
	return hex.EncodeToString(s[:])
}

func parseSum(t string) (sum, bool) {
	var s sum
	if t == "" {
		return s, true
	}
	b, err := hex.DecodeString(t)
	if err != nil || len(b) != len(s) || hex.EncodeToString(b) != t {
		return s, false
	}
	copy(s[:], b)
	return s, s != sum{}
}

// file is one file of a run, as its records say.
type file struct {
	Kept
	mode   fs.FileMode
	sums   []sum // every step's after on it, put-backs included
	shared bool  // the last operation's, a put-back aside
}

// run is one run, as its records say.
type run struct {
	id      string
	began   time.Time
	extra   []byte
	outcome string // the last end's, or "" while open
	ended   bool   // an end was written once
	rolled  bool   // a put-back was written
	files   []*file
	byName  map[string]*file
	lines   []int
}

func (r *run) open() bool { return r.outcome == "" }

// book is the journal as read: every run, in the order begun, and the lines.
type book struct {
	runs  []*run
	byKey map[string]*run
	lines [][]byte
	whole int // bytes up to the end of the last whole line
}

func (b *book) find(id string) *run {
	if r := b.byKey[runKey(id)]; r != nil && r.id == id {
		return r
	}
	return nil
}

// unlisted answers whether no run in the journal, open or closed, has key.
func (b *book) unlisted(key string) bool { return b.byKey[key] == nil }

func (b *book) openRun() *run {
	for _, r := range b.runs {
		if r.open() {
			return r
		}
	}
	return nil
}

// runKey is the key two run ids share when a folder that folds case reads them as one.
func runKey(id string) string {
	k, err := confine.Portable(id)
	if err != nil {
		return id
	}
	return k
}

func validRun(id string) error {
	if !runID.MatchString(id) {
		return fmt.Errorf("journal: run id %q is not 1 to 64 of A-Z, a-z, 0-9, _ and -: %w", id, fs.ErrInvalid)
	}
	if _, err := confine.Portable(id); err != nil {
		return fmt.Errorf("journal: run id %q: %w", id, err)
	}
	return nil
}

// read reads the journal in dir. The bytes after the last newline are a line a crash cut short,
// and are not read. A missing journal is an empty one.
func read(dir *os.Root) (*book, error) {
	data, err := confine.ReadCapped(dir, "journal", maxJournal)
	if errors.Is(err, fs.ErrNotExist) {
		data, err = nil, nil
	}
	if errors.Is(err, confine.ErrOverCap) {
		return nil, fmt.Errorf("%w: %w", ErrJournal, err)
	}
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func parse(data []byte) (*book, error) {
	b := &book{byKey: map[string]*run{}, whole: bytes.LastIndexByte(data, '\n') + 1}
	for line := range bytes.Lines(data[:b.whole]) {
		n := len(b.lines)
		b.lines = append(b.lines, line)
		var probe struct {
			V *int `json:"v"`
		}
		if json.Unmarshal(line, &probe) != nil || probe.V == nil {
			return nil, fmt.Errorf("%w: line %d is not a record", ErrJournal, n+1)
		}
		if *probe.V > version {
			return nil, fmt.Errorf("%w: line %d is of version %d, and this package reads %d", ErrVersion, n+1, *probe.V, version)
		}
		var r record
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, fmt.Errorf("%w: line %d: %w", ErrJournal, n+1, err)
		}
		if again, err := encode(only(r)); err != nil || !bytes.Equal(again, line) || r.V != version {
			return nil, fmt.Errorf("%w: line %d is not a record as this package writes one", ErrJournal, n+1)
		}
		if err := b.add(r, n); err != nil {
			return nil, fmt.Errorf("%w: line %d: %w", ErrJournal, n+1, err)
		}
	}
	return b, nil
}

// add takes record r, line n, into b, refusing one that does not follow from the lines before.
func (b *book) add(rec record, n int) error {
	if rec.Kind == kindBegin {
		return b.begin(rec, n)
	}
	r := b.find(rec.Run)
	if r == nil {
		return errors.New("a record of a run never begun")
	}
	r.lines = append(r.lines, n)
	switch rec.Kind {
	case kindKept:
		return r.kept(rec)
	case kindStep:
		if err := b.reopen(r, rec.Op == opPutBack); err != nil {
			return err
		}
		return r.step(rec)
	case kindEnd:
		if rec.Outcome != outcomeDone && rec.Outcome != outcomeRolledBack {
			return errors.New("an end with an outcome this package does not write")
		}
		if err := b.reopen(r, rec.Outcome == outcomeRolledBack); err != nil {
			return err
		}
		if rec.Outcome == outcomeDone && (r.ended || r.rolled) {
			return errors.New("a run ended done after a roll back")
		}
		r.outcome, r.ended = rec.Outcome, true
		return nil
	}
	return fmt.Errorf("a record of kind %q", rec.Kind)
}

// reopen opens r again for an Undo's roll back, which writes its put-back steps and its end after
// the run's end done, where undo says the record is one and no other run is open.
func (b *book) reopen(r *run, undo bool) error {
	if r.open() {
		return nil
	}
	if !undo || r.outcome != outcomeDone || b.openRun() != nil {
		return errors.New("a record of a closed run that is not its Undo, or with another run open")
	}
	r.outcome = ""
	return nil
}

func (b *book) begin(rec record, n int) error {
	if err := validRun(rec.Run); err != nil {
		return err
	}
	if b.byKey[runKey(rec.Run)] != nil || b.openRun() != nil {
		return errors.New("a run begun twice, or begun with another open")
	}
	t, err := time.Parse(time.RFC3339Nano, rec.Time)
	if err != nil || t.UTC().Format(time.RFC3339Nano) != rec.Time {
		return errors.New("a begin with no time in UTC")
	}
	r := &run{id: rec.Run, began: t, extra: rec.Extra, byName: map[string]*file{}, lines: []int{n}}
	b.runs = append(b.runs, r)
	b.byKey[runKey(rec.Run)] = r
	return nil
}

func (r *run) kept(rec record) error {
	before, ok := parseSum(rec.Before)
	switch {
	case r.ended || r.rolled || r.byName[rec.Name] != nil:
		return errors.New("a kept record after its run ended, or a second for one file")
	case !ok || rec.Existed != (before != sum{}) || (!rec.Existed && rec.Mode != 0) || rec.Mode&^uint32(fs.ModePerm) != 0:
		return errors.New("a kept record whose digest or mode is not as written")
	case rec.Copy != copyName(r.id, len(r.files)+1):
		return errors.New("a kept record whose copy is not where this package puts it")
	}
	if l, err := confine.Local(rec.Name); err != nil || filepath.ToSlash(l) != rec.Name || rec.Name == "." {
		return fmt.Errorf("a kept record of name %q, which is not clean and local", rec.Name)
	}
	f := &file{Name: rec.Name, Copy: rec.Copy, Existed: rec.Existed, Before: before, After: before, mode: fs.FileMode(rec.Mode)}
	r.files = append(r.files, f)
	r.byName[rec.Name] = f
	return nil
}

func (r *run) step(rec record) error {
	f := r.byName[rec.Name]
	after, ok := parseSum(rec.After)
	switch {
	case f == nil:
		return errors.New("a step of a file with no kept record")
	case !ok:
		return errors.New("a step whose digest is not as written")
	case r.rolled && rec.Op != opPutBack:
		return errors.New("a step of a run being rolled back that is not a put-back")
	}
	switch rec.Op {
	case opReplace, opAppend:
		ok = after != sum{}
	case opRemove:
		ok = after == sum{}
	case opPutBack:
		ok = after == f.Before
	default:
		ok = false
	}
	if !ok {
		return fmt.Errorf("a step %q whose digest after cannot follow from it", rec.Op)
	}
	if rec.Op == opPutBack {
		r.rolled = true
	} else {
		f.After, f.shared = after, rec.Shared
	}
	f.sums = append(f.sums, after)
	return nil
}

func copyName(id string, n int) string { return fmt.Sprintf("copies/%s/%d", id, n) }
