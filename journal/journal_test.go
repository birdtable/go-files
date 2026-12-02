package journal

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"
)

// The four files of the change four makes: a replaced, b appended to, c removed and d new.
func names() []string { return []string{"a", "b", "c", "d"} }

func oldFiles() map[string]string {
	return map[string]string{"a": "a old", "b": "b old", "c": "c old"}
}

func newFiles() map[string]string {
	return map[string]string{"a": "a new", "b": "b old and more", "d": "d new"}
}

func four(c *Change) error {
	for _, op := range []func() error{
		func() error { return c.Replace("a", []byte("a new")) },
		func() error { return c.Append("b", []byte(" and more")) },
		func() error { return c.Remove("c") },
		func() error { return c.Replace("d", []byte("d new")) },
	} {
		if err := op(); err != nil {
			return err
		}
	}
	return nil
}

// fixture is a journal's folder and the root it serves, each made owner-only beneath the test's
// temp folder, and the journal opened on the first.
type fixture struct {
	t                 *testing.T
	dirPath, rootPath string
	dir, root         *os.Root
	j                 *Journal
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	top, err := os.OpenRoot(base)
	must(t, err)
	t.Cleanup(func() { top.Close() })
	f := &fixture{t: t, dirPath: filepath.Join(base, "journal"), rootPath: filepath.Join(base, "data")}
	f.dir, err = confine.MkdirPrivate(top, "journal")
	must(t, err)
	t.Cleanup(func() { f.dir.Close() })
	f.root, err = confine.MkdirPrivate(top, "data")
	must(t, err)
	t.Cleanup(func() { f.root.Close() })
	f.j, err = Open(f.dir, trust.Who{})
	must(t, err)
	return f
}

// plant makes the four names hold files, and no more: each owner-only, and a 0o640 on Unix.
func (f *fixture) plant(files map[string]string) {
	f.t.Helper()
	for _, n := range names() {
		if err := f.root.Remove(n); err != nil && !errors.Is(err, fs.ErrNotExist) {
			f.t.Fatal(err)
		}
		if s, ok := files[n]; ok {
			must(f.t, f.root.WriteFile(n, []byte(s), 0o600))
		}
	}
	if modeBits && files["a"] != "" {
		must(f.t, f.root.Chmod("a", 0o640))
	}
}

// want fails the test unless the four names hold files, and no more; and on Unix, a the mode
// plant gave it, where it holds its old bytes.
func (f *fixture) want(files map[string]string) {
	f.t.Helper()
	got := map[string]string{}
	for _, n := range names() {
		b, err := f.root.ReadFile(n)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		must(f.t, err)
		got[n] = string(b)
	}
	if !maps.Equal(got, files) {
		f.t.Errorf("the files hold %q, and want %q", got, files)
	}
	if modeBits && got["a"] == oldFiles()["a"] {
		st, err := f.root.Stat("a")
		must(f.t, err)
		if st.Mode().Perm() != 0o640 {
			f.t.Errorf("a was put back with mode %v, and want 0o640", st.Mode().Perm())
		}
	}
}

// journal is the journal's bytes, written whole.
func (f *fixture) journal(lines ...string) {
	f.t.Helper()
	must(f.t, f.dir.WriteFile("journal", []byte(strings.Join(lines, "")), 0o600))
}

func line(t *testing.T, r record) string {
	t.Helper()
	r.V = version
	b, err := encode(r)
	must(t, err)
	return string(b)
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func is(t testing.TB, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s answered %v, and want %v", what, err, want)
	}
}

// What it costs when this fails: a change said done is not all-new, one rolled back is not
// all-old, or Runs tells a caller another story than the journal.
func TestADoneChangeIsAllNewAndARolledBackOneAllOld(t *testing.T) {
	t.Parallel()
	for _, done := range []bool{true, false} {
		f := newFixture(t)
		f.plant(oldFiles())
		c, err := f.j.Begin("r1", f.root, []byte(`{ "for": "a test" }`))
		must(t, err)
		must(t, four(c))
		want, outcome := oldFiles(), outcomeRolledBack
		if done {
			want, outcome = newFiles(), outcomeDone
			must(t, c.Done())
		} else {
			must(t, c.RollBack())
		}
		f.want(want)
		runs, err := f.j.Runs()
		must(t, err)
		if len(runs) != 1 || runs[0].ID != "r1" || runs[0].Outcome != outcome || string(runs[0].Extra) != `{"for":"a test"}` || len(runs[0].Kept) != 4 {
			t.Fatalf("Runs answered %+v", runs)
		}
		a, d := runs[0].Kept[0], runs[0].Kept[3]
		if a.Name != "a" || !a.Existed || a.Before != sha256.Sum256([]byte("a old")) || a.After != sha256.Sum256([]byte("a new")) || a.Copy != "copies/r1/1" {
			t.Errorf("a was kept as %+v", a)
		}
		if d.Name != "d" || d.Existed || d.Before != (sum{}) || d.After != sha256.Sum256([]byte("d new")) {
			t.Errorf("d was kept as %+v", d)
		}
		is(t, "an operation after the end", c.Replace("a", nil), errEnded)
	}
}

// What it costs when this fails: a run said done cannot be taken back from its record, or one
// forgotten leaves its old bytes behind in the journal's folder.
func TestRunsUndoAndForgetWorkFromAClosedRunsRecord(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, four(c))
	must(t, c.Done())
	j, err := Open(f.dir, trust.Who{}) // as another process opens it, with nothing of the first in memory
	must(t, err)
	runs, err := j.Runs()
	must(t, err)
	if len(runs) != 1 || runs[0].Outcome != outcomeDone {
		t.Fatalf("Runs answered %+v", runs)
	}
	must(t, j.Undo(runs[0].ID, f.root))
	f.want(oldFiles())
	is(t, "a second Undo", j.Undo("r1", f.root), fs.ErrInvalid)
	is(t, "Undo of no run", j.Undo("r9", f.root), fs.ErrNotExist)
	must(t, j.Forget("r1"))
	if runs, err := j.Runs(); err != nil || len(runs) != 0 {
		t.Errorf("Runs after Forget answered %+v, %v", runs, err)
	}
	if _, err := f.dir.Stat("copies/r1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Forget left the copies: %v", err)
	}
	is(t, "a second Forget", j.Forget("r1"), fs.ErrNotExist)
}

// What it costs when this fails: Undo puts back a file a later run or another hand changed since,
// and what they wrote is lost.
func TestUndoRefusesAFileChangedSince(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	for _, s := range []string{"a r1", "a r2"} {
		c, err := f.j.Begin(s[2:], f.root, nil)
		must(t, err)
		must(t, c.Replace("a", []byte(s)))
		must(t, c.Done())
	}
	is(t, "Undo of r1 under r2", f.j.Undo("r1", f.root), ErrChanged)
	if b, _ := f.root.ReadFile("a"); string(b) != "a r2" {
		t.Errorf("a holds %q, and want r2's", b)
	}
	must(t, f.j.Undo("r2", f.root))
	must(t, f.j.Undo("r1", f.root))
	f.want(oldFiles())
}

// What it costs when this fails: an Undo that fails before it puts a file back says the run is
// left open while the journal holds it done, and a caller whose Recover then answers nil takes the
// run's all-new files for all-old.
func TestAnUndoThatFailsBeforeItPutsBackSaysTheRunStandsDone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, four(c))
	must(t, c.Done())
	must(t, f.root.WriteFile("a", []byte("a other"), 0o600))
	want := newFiles()
	want["a"] = "a other"
	err = f.j.Undo("r1", f.root)
	is(t, "Undo of r1, a changed", err, ErrChanged)
	is(t, "Undo of r1, a changed", err, ErrDone)
	if runs, err := f.j.Runs(); err != nil || len(runs) != 1 || runs[0].Outcome != outcomeDone {
		t.Errorf("Runs after the Undo answered %+v, %v, and want r1 done", runs, err)
	}
	if err := f.j.Recover(f.root); err != nil {
		t.Errorf("Recover answered %v", err)
	}
	f.want(want)
}

// What it costs when this fails: a file another hand changed in the middle of a run is written
// over, by the run or by its roll back, and what that hand wrote is lost.
func TestAFileChangedByAnotherHandMidRunIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, c.Replace("a", []byte("a new")))
	must(t, f.root.WriteFile("a", []byte("another hand"), 0o600))
	is(t, "a second Replace", c.Replace("a", []byte("a newer")), ErrChanged)
	is(t, "Done of a failed change", c.Done(), ErrChanged)
	is(t, "RollBack", c.RollBack(), ErrChanged)
	if b, _ := f.root.ReadFile("a"); string(b) != "another hand" {
		t.Errorf("a holds %q, and want another hand's", b)
	}
	is(t, "Begin with r1 open", errOf(f.j.Begin("r2", f.root, nil)), ErrOpen)
	is(t, "Forget of r1 open", f.j.Forget("r1"), ErrOpen)
	must(t, f.root.WriteFile("a", []byte("a new"), 0o640))
	must(t, f.j.Recover(f.root))
	f.want(oldFiles())
}

// What it costs when this fails: a file another hand changes between its copy and its write is
// written over, and what that hand wrote is lost, though its copy holds what was there before.
func TestAFileChangedBetweenItsCopyAndItsWriteIsNotWrittenOver(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		op   func(*Change) error
	}{
		{"a", func(c *Change) error { return c.Replace("a", []byte("a new")) }},
		{"d", func(c *Change) error { return c.Replace("d", []byte("d new")) }},
		{"c", func(c *Change) error { return c.Remove("c") }},
	} {
		f := newFixture(t)
		f.plant(oldFiles())
		f.j.boundary = func(at string) {
			if at == "before write" {
				must(t, f.root.WriteFile(c.name, []byte("another hand"), 0o600))
			}
		}
		ch, err := f.j.Begin("r1", f.root, nil)
		must(t, err)
		is(t, c.name, c.op(ch), ErrChanged)
		f.j.boundary = nil
		if b, _ := f.root.ReadFile(c.name); string(b) != "another hand" {
			t.Errorf("%s holds %q, and want another hand's", c.name, b)
		}
		is(t, "RollBack", ch.RollBack(), ErrChanged)
	}
}

// What it costs when this fails: a Replace told to write only over what it read writes over
// something else, or keeps a copy of a file it never meant to change.
func TestReplaceWithIfHoldsKeepsNothingOfAFileThatHoldsOther(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	is(t, "IfHolds of other bytes", c.Replace("a", []byte("a new"), IfHolds(sha256.Sum256([]byte("other")))), ErrChanged)
	must(t, c.RollBack())
	runs, err := f.j.Runs()
	must(t, err)
	if len(runs[0].Kept) != 0 {
		t.Errorf("a refused IfHolds kept %+v", runs[0].Kept)
	}
	f.want(oldFiles())
}

// What it costs when this fails: a journal's folder another account may read hands it the old
// bytes of every file changed, and one it may write lets it choose what a roll back writes.
func TestAJournalFolderAnotherAccountCanReachIsRefused(t *testing.T) {
	t.Parallel()
	for _, who := range []trusttest.Who{trusttest.GroupReads, trusttest.OthersWrite} {
		f := newFixture(t)
		trusttest.Loosen(t, f.dirPath, who)
		_, err := Open(f.dir, trust.Who{})
		if _, ok := errors.AsType[*trust.Unsafe](err); !ok {
			t.Errorf("Open of a folder loosened for %v answered %v, and want trust's refusal", who, err)
		}
	}
}

// What it costs when this fails: a journal of a newer format, read as this one, is rolled back by
// what this version guesses its records mean.
func TestANewerVersionIsRefusedWhole(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	begin := line(t, record{Kind: kindBegin, Run: "r1", Time: "2026-12-02T00:00:00Z"})
	f.journal(begin, `{"v":2,"kind":"step","run":"r1","name":"a","op":"replace"}`+"\n")
	_, err := f.j.Runs()
	is(t, "Runs", err, ErrVersion)
	is(t, "Recover", f.j.Recover(f.root), ErrVersion)
	is(t, "Begin", errOf(f.j.Begin("r2", f.root, nil)), ErrVersion)
	f.want(oldFiles())
}

// What it costs when this fails: a journal with a bad line is rolled back by what is left of it,
// or a line a crash cut short is taken as a bad one and a run is never recovered.
func TestABadLineIsRefusedAndATornLastLineIsNot(t *testing.T) {
	t.Parallel()
	begin := line(t, record{Kind: kindBegin, Run: "r1", Time: "2026-12-02T00:00:00Z"})
	kept := func(c string) string {
		return line(t, record{Kind: kindKept, Run: "r1", Name: "a", Existed: true, Before: sumText(sha256.Sum256([]byte("a old"))), Mode: 0o600, Copy: c})
	}
	for _, c := range []struct{ name, journal string }{
		{"not JSON", begin + "{\n" + kept("copies/r1/1")},
		{"no v", `{"kind":"begin","run":"r1","time":"2026-12-02T00:00:00Z"}` + "\n"},
		{"v 0", `{"v":0,"kind":"begin","run":"r1","time":"2026-12-02T00:00:00Z"}` + "\n"},
		{"fields out of order", `{"kind":"begin","v":1,"run":"r1","time":"2026-12-02T00:00:00Z"}` + "\n"},
		{"a field of another kind", `{"v":1,"kind":"begin","run":"r1","time":"2026-12-02T00:00:00Z","name":"a"}` + "\n"},
		{"a run never begun", kept("copies/r1/1")},
		{"a copy elsewhere", begin + kept("copies/r1/../../x")},
		{"a name outside", begin + line(t, record{Kind: kindKept, Run: "r1", Name: "../a", Copy: "copies/r1/1"})},
		{"a name not UTF-8", begin + strings.Replace(kept("copies/r1/1"), `"name":"a"`, "\"name\":\"a\xff\"", 1)},
		{"a step of no kept file", begin + line(t, record{Kind: kindStep, Run: "r1", Name: "a", Op: opReplace, After: sumText(sha256.Sum256(nil))})},
		{"an end refused", begin + line(t, record{Kind: kindEnd, Run: "r1", Outcome: "refused"})},
		{"a run begun twice", begin + line(t, record{Kind: kindEnd, Run: "r1", Outcome: outcomeDone}) + begin},
	} {
		f := newFixture(t)
		f.plant(oldFiles())
		f.journal(c.journal)
		_, err := f.j.Runs()
		is(t, c.name+": Runs", err, ErrJournal)
		is(t, c.name+": Recover", f.j.Recover(f.root), ErrJournal)
		f.want(oldFiles())
	}
	f := newFixture(t)
	f.plant(oldFiles())
	torn := begin + `{"v":1,"kind":"ke`
	f.journal(torn)
	runs, err := f.j.Runs()
	if err != nil || len(runs) != 1 || runs[0].Outcome != "" {
		t.Fatalf("Runs of a journal with a torn last line answered %+v, %v", runs, err)
	}
	must(t, f.j.Recover(f.root))
	b, err := f.dir.ReadFile("journal")
	must(t, err)
	if want := begin + line(t, record{Kind: kindEnd, Run: "r1", Outcome: outcomeRolledBack}); string(b) != want {
		t.Errorf("Recover left the journal %q, and want the torn line cut off: %q", b, want)
	}
}

// What it costs when this fails: a copy changed in the journal's folder is written over a file by
// a roll back, which then holds what whoever changed the copy chose.
func TestACopyThatDiffersIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, four(c))
	must(t, f.dir.WriteFile("copies/r1/1", []byte("not a old"), 0o600))
	is(t, "RollBack", c.RollBack(), ErrJournal)
	if b, _ := f.root.ReadFile("a"); string(b) != "a new" {
		t.Errorf("a holds %q after a refused roll back", b)
	}
	runs, err := f.j.Runs()
	must(t, err)
	if runs[0].Outcome != "" {
		t.Errorf("a refused roll back closed the run: %+v", runs[0])
	}
}

// What it costs when this fails: two runs share an id, and Undo or Forget of one takes the other's
// records or copies with it, or a name the folder cannot hold is made.
func TestARunIDIsOneOfItsKindAndHeldToItsAlphabet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, c.Done())
	is(t, "Begin r1 again", errOf(f.j.Begin("r1", f.root, nil)), fs.ErrExist)
	is(t, "Begin R1", errOf(f.j.Begin("R1", f.root, nil)), fs.ErrExist)
	for _, id := range []string{"", "a/b", "a.b", "..", strings.Repeat("a", 65), "CON", "a b"} {
		if _, err := f.j.Begin(id, f.root, nil); err == nil {
			t.Errorf("Begin(%q) was not refused", id)
		}
	}
	is(t, "extra that is not JSON", errOf(f.j.Begin("r2", f.root, []byte("{"))), fs.ErrInvalid)
	if runs, err := f.j.Runs(); err != nil || len(runs) != 1 {
		t.Errorf("refused Begins left the runs %+v, %v", runs, err)
	}
}

// What it costs when this fails: a second change begins while another is open, and the two runs'
// steps on one file make a roll back of either put back the wrong bytes.
func TestASecondBeginWhileARunIsOpenIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	c, err := f.j.Begin("r1", f.root, nil)
	must(t, err)
	must(t, c.Replace("a", []byte("a new")))
	if _, err := f.j.Begin("r2", f.root, nil); !lock.IsHeld(err) {
		t.Errorf("Begin with the lock held answered %v, and want lock's refusal", err)
	}
	must(t, c.l.Release()) // as a crash lets the lock go, with r1 left open
	c.l = nil
	is(t, "Begin with r1 open", errOf(f.j.Begin("r2", f.root, nil)), ErrOpen)
	is(t, "Undo with r1 open", f.j.Undo("r1", f.root), ErrOpen)
	must(t, f.j.Recover(f.root))
	f.want(oldFiles())
	c, err = f.j.Begin("r2", f.root, nil)
	must(t, err)
	must(t, c.Done())
}

// What it costs when this fails: an operation the journal cannot put back is made, or a change
// goes on past a failed operation and Done makes half of it all-new.
func TestAnOperationTheJournalCannotPutBackIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.plant(oldFiles())
	must(t, f.root.Mkdir("sub", 0o700))
	for _, c := range []struct {
		name string
		op   func(*Change) error
		want error
	}{
		{"Shared with Mode", func(c *Change) error { return c.Replace("a", nil, Shared(), Mode(0o644)) }, fs.ErrInvalid},
		{"a name above the root", func(c *Change) error { return c.Replace("../a", nil) }, fs.ErrInvalid},
		{"a name not clean", func(c *Change) error { return c.Replace("sub//a", nil) }, fs.ErrInvalid},
		{"a backslash name", func(c *Change) error { return c.Replace(`sub\a`, nil) }, fs.ErrInvalid},
		{"the root itself", func(c *Change) error { return c.Remove(".") }, fs.ErrInvalid},
		{"a name not UTF-8", func(c *Change) error { return c.Replace("a\xff", []byte("a new")) }, fs.ErrInvalid},
		{"a name that folds to another", func(c *Change) error {
			must(t, c.Replace("a", []byte("a new")))
			return c.Replace("A", []byte("A new"))
		}, fs.ErrInvalid},
		{"a missing file removed", func(c *Change) error { return c.Remove("d") }, fs.ErrNotExist},
		{"a folder", func(c *Change) error { return c.Replace("sub", nil) }, nil},
		{"a file in no folder", func(c *Change) error { return c.Replace("none/a", nil) }, nil},
	} {
		ch, err := f.j.Begin("r-"+strings.ReplaceAll(c.name, " ", "-"), f.root, nil)
		must(t, err)
		err = c.op(ch)
		if err == nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s answered %v, and want a refusal matching %v", c.name, err, c.want)
		}
		is(t, c.name+": a later operation", ch.Append("b", []byte("more")), err)
		is(t, c.name+": Done", ch.Done(), err)
		must(t, ch.RollBack())
		f.want(oldFiles())
	}
	if _, err := f.root.Stat("none"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a Replace made a folder: %v", err)
	}
	if _, err := f.root.Stat("a\xff"); err == nil {
		t.Error("a Replace of a name not UTF-8 made it")
	}
	runs, err := f.j.Runs()
	if err != nil || len(runs) != 10 {
		t.Errorf("Runs after the refusals answered %d runs, %v", len(runs), err)
	}
	for _, r := range runs {
		if len(r.Kept) != 0 && r.ID == "r-a-name-not-UTF-8" {
			t.Errorf("a name not UTF-8 was kept as %+v", r.Kept)
		}
	}
	must(t, f.j.Recover(f.root))
}

// tail appends s to the journal's bytes, as a write that failed part way leaves them.
func (f *fixture) tail(s string) {
	f.t.Helper()
	j, err := f.dir.OpenFile("journal", os.O_WRONLY|os.O_APPEND, 0)
	must(f.t, err)
	_, err = j.WriteString(s)
	must(f.t, errors.Join(err, j.Close()))
}

// What it costs when this fails: a change whose end done reached the journal though Done failed
// is said rolled back while its files hold the run's new bytes, or one whose journal a failed write
// left with a torn last line has its roll back's records glued to that line, and the journal is
// refused from then on; or one whose end done reached the journal and whose roll back then failed
// is said open while the journal holds it done, and a caller whose Recover answers nil takes its
// all-new files for all-old.
func TestRollBackTakesTheJournalAsAFailedWriteLeftIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, tail    string
		gone, changed bool
	}{
		{"a torn last line", `{"v":1,"kind":"st`, false, false},
		{"an end done", line(t, record{Kind: kindEnd, Run: "r1", Outcome: outcomeDone}), false, false},
		{"an end done, then a changed file", line(t, record{Kind: kindEnd, Run: "r1", Outcome: outcomeDone}), false, true},
		{"the run's lines gone", "", true, false},
	} {
		f := newFixture(t)
		f.plant(oldFiles())
		ch, err := f.j.Begin("r1", f.root, nil)
		must(t, err)
		must(t, four(ch))
		if c.gone {
			f.journal()
			is(t, c.name+": RollBack", ch.RollBack(), ErrJournal)
			f.want(newFiles())
			continue
		}
		f.tail(c.tail)
		if c.changed {
			f.rollBackStandsDone(ch)
			continue
		}
		if err := ch.RollBack(); err != nil {
			t.Errorf("%s: RollBack answered %v", c.name, err)
		}
		f.want(oldFiles())
		runs, err := f.j.Runs()
		if err != nil || len(runs) != 1 || runs[0].Outcome != outcomeRolledBack {
			t.Errorf("%s: Runs after RollBack answered %+v, %v", c.name, runs, err)
		}
	}
}

func errOf[T any](_ T, err error) error { return err }

// rollBackStandsDone changes a, of a run whose end done is in the journal, and wants ch's RollBack
// refused with ErrChanged and ErrDone, the run done, Recover to answer nil and touch nothing, and a
// Begin of another run to go on.
func (f *fixture) rollBackStandsDone(ch *Change) {
	f.t.Helper()
	must(f.t, f.root.WriteFile("a", []byte("a other"), 0o600))
	want := newFiles()
	want["a"] = "a other"
	err := ch.RollBack()
	is(f.t, "RollBack of a run ended done, a changed", err, ErrChanged)
	is(f.t, "RollBack of a run ended done, a changed", err, ErrDone)
	if runs, err := f.j.Runs(); err != nil || len(runs) != 1 || runs[0].Outcome != outcomeDone {
		f.t.Errorf("Runs after the RollBack answered %+v, %v, and want r1 done", runs, err)
	}
	if err := f.j.Recover(f.root); err != nil {
		f.t.Errorf("Recover answered %v", err)
	}
	f.want(want)
	c2, err := f.j.Begin("r2", f.root, nil)
	if err != nil {
		f.t.Errorf("Begin of r2 answered %v", err)
		return
	}
	must(f.t, c2.Done())
}
