package write

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test waits on two AppendAfter writers it started as helper processes
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// With Unbounded and a limit of 10, a log of 1 MiB takes each line at its end, by Append, by
// AppendAfter and by a LogWriter, and the folder holds the log alone afterwards: nothing is moved,
// nothing is made beside it.
//
// What it costs when this fails: a log its readers count by byte offset or by line from its start
// is moved away under them, and every offset and mark they keep points into another file.
func TestAnUnboundedLogIsNeverMovedAside(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := openRoot(t, dir)
	log := filepath.Join(dir, "spool.log")
	big := strings.Repeat("x", 1<<20-1) + "\n"
	put0(t, log, big)
	if err := Append(t.Context(), root, "spool.log", []byte("a"), 10, Unbounded()); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := AppendAfter(t.Context(), root, "spool.log", func(last []byte) ([]byte, error) {
		return append([]byte("after "), last...), nil
	}, 10, Unbounded()); err != nil {
		t.Fatalf("AppendAfter: %v", err)
	}
	if _, err := io.WriteString(LogWriter(t.Context(), root, "spool.log", 10, Unbounded()), "w\n"); err != nil {
		t.Fatalf("LogWriter: %v", err)
	}
	holds(t, log, big+"a\nafter a\nw\n")
	alone(t, dir, "spool.log")
}

// Two processes run 1000 AppendAfter calls each on one Unbounded log, each line the number of the
// line before it and one: the log holds 1 to 2000, with no gap and no number twice.
//
// What it costs when this fails: two writers of a chain both read the same last line and both
// write the line after it, so the chain forks, and a ledger's hash chain no longer verifies.
func TestAppendAfterFromTwoProcessesCountsWithNoGap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "ledger.log")
	const n = 1000
	cmds := make([]*exec.Cmd, 0, 2)
	for range 2 {
		cmd := helperCmd(t, "append-after", log, strconv.Itoa(n))
		cmd.Stderr = &strings.Builder{}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds = append(cmds, cmd)
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("a writer: %v %s", err, cmd.Stderr)
		}
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(b), "\n")
	if lines[len(lines)-1] != "" || len(lines) != 2*n+1 {
		t.Fatalf("the log holds %d lines, the last %q, and want %d whole ones", len(lines)-1, lines[len(lines)-1], 2*n)
	}
	for i, line := range lines[:2*n] {
		if line != strconv.Itoa(i+1)+"\n" {
			t.Fatalf("line %d is %q, and want %d", i+1, line, i+1)
		}
	}
}

// next sees the log's last whole line without its newline: nil where there is none, an empty
// slice for an empty line, and past a torn last line the whole line before it, and what next
// answers goes after the torn line, which is ended first.
//
// What it costs when this fails: a chain's next line is computed from half a line a crash left, or
// joins it, and a kick is written after a kick already there.
func TestAppendAfterEndsATornLineAndSeesTheWholeLineBeforeIt(t *testing.T) {
	t.Parallel()
	none := "\x00none" // no log at the name
	cases := []struct {
		what, log string
		last      []byte // nil where next must see nil
		after     string
	}{
		{"one whole line", "a\n", []byte("a"), "a\nnext\n"},
		{"a torn line after whole ones", "a\nb\ntorn", []byte("b"), "a\nb\ntorn\nnext\n"},
		{"a torn line alone", "torn", nil, "torn\nnext\n"},
		{"an empty last line", "a\n\n", []byte{}, "a\n\nnext\n"},
		{"a torn line after an empty one", "a\n\ntorn", []byte{}, "a\n\ntorn\nnext\n"},
		{"an empty log", "", nil, "next\n"},
		{"no log", none, nil, "next\n"},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			root := openRoot(t, dir)
			if c.log != none {
				put0(t, filepath.Join(dir, "c.log"), c.log)
			}
			var seen []byte
			ran := 0
			err := AppendAfter(t.Context(), root, "c.log", func(last []byte) ([]byte, error) {
				seen, ran = last, ran+1
				return []byte("next"), nil
			}, 0, Unbounded())
			if err != nil {
				t.Fatal(err)
			}
			if ran != 1 || (seen == nil) != (c.last == nil) || !bytes.Equal(seen, c.last) {
				t.Errorf("next ran %d times and saw %q (nil: %v), and want once with %q (nil: %v)", ran, seen, seen == nil, c.last, c.last == nil)
			}
			holds(t, filepath.Join(dir, "c.log"), c.after)
			alone(t, dir, "c.log")
		})
	}
}

// An answer of length zero, nil or empty, writes nothing, and an error from next writes nothing
// and comes back as it is; a nil next, and options Append refuses, are refused before next runs.
//
// What it costs when this fails: a kick already there is written again, or a stray empty line
// breaks a chain a reader parses line by line; a line next refused goes into the log anyway.
func TestAppendAfterWritesNothingForAZeroLengthAnswerOrAnError(t *testing.T) {
	t.Parallel()
	mine := errors.New("next's own refusal")
	cases := []struct {
		what   string
		answer []byte
		err    error
	}{
		{"nil", nil, nil},
		{"an empty slice", []byte{}, nil},
		{"an error", []byte("x"), mine},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			root := openRoot(t, dir)
			put0(t, filepath.Join(dir, "c.log"), "a\n")
			err := AppendAfter(t.Context(), root, "c.log", func([]byte) ([]byte, error) { return c.answer, c.err }, 0, Unbounded())
			if !errors.Is(err, c.err) || c.err == nil && err != nil {
				t.Errorf("AppendAfter answered %v, and want %v", err, c.err)
			}
			holds(t, filepath.Join(dir, "c.log"), "a\n")
			alone(t, dir, "c.log")
		})
	}
	t.Run("a new log", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		root := openRoot(t, dir)
		if err := AppendAfter(t.Context(), root, "c.log", func([]byte) ([]byte, error) { return nil, nil }, 0, Unbounded()); err != nil {
			t.Fatal(err)
		}
		holds(t, filepath.Join(dir, "c.log"), "") // made, as the doc says, and nothing written
	})
	t.Run("refused before next", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		root := openRoot(t, dir)
		ran := false
		next := func([]byte) ([]byte, error) { ran = true; return []byte("x"), nil }
		if err := AppendAfter(t.Context(), root, "c.log", nil, 0, Unbounded()); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("a nil next: %v, and want fs.ErrInvalid", err)
		}
		if err := AppendAfter(t.Context(), root, "c.log", next, 10); !errors.Is(err, ErrNoAside) {
			t.Errorf("no Aside and no Unbounded: %v, and want ErrNoAside", err)
		}
		if err := AppendAfter(t.Context(), root, "c.log", next, 10, Unbounded(), Aside("c.log.1")); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Unbounded with Aside: %v, and want fs.ErrInvalid", err)
		}
		if ran {
			t.Error("next ran for a call refused before the log was opened")
		}
		alone(t, dir)
	})
}

// The last whole line is read back up to 64 KiB without its newline, and a torn line is read past
// up to 64 KiB: a longer one is refused, next does not run, and nothing is written.
//
// What it costs when this fails: a log with one long line makes AppendAfter read the whole log
// back under the hold on every call, or hand next a piece of a line as if it were the last one.
func TestAppendAfterRefusesALineLongerThanItReadsBack(t *testing.T) {
	t.Parallel()
	const most = 64 << 10
	x, y := strings.Repeat("x", most), strings.Repeat("y", most)
	cases := []struct {
		what, log, last string
		ok              bool
	}{
		{"a last line of 64 KiB", "a\n" + x + "\n", x, true},
		{"a log of one line of 64 KiB", x + "\n", x, true},
		{"a torn line of 64 KiB after a whole line of 64 KiB", y + "\n" + x, y, true},
		{"a last line of 64 KiB and a byte", "a\n" + x + "x\n", "", false},
		{"a log of one line of 64 KiB and a byte", x + "x\n", "", false},
		{"a torn line of 64 KiB and a byte", "a\n" + x + "x", "", false},
		{"a torn line alone of 64 KiB and a byte", x + "x", "", false},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			root := openRoot(t, dir)
			log := filepath.Join(dir, "c.log")
			put0(t, log, c.log)
			var seen []byte
			ran := false
			err := AppendAfter(t.Context(), root, "c.log", func(last []byte) ([]byte, error) {
				seen, ran = last, true
				return []byte("next"), nil
			}, 0, Unbounded())
			if !c.ok {
				if err == nil || !strings.Contains(err.Error(), "64 KiB") || ran {
					t.Errorf("AppendAfter answered %v and next ran: %v, and want the cap named and next not run", err, ran)
				}
				holds(t, log, c.log)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(seen) != c.last {
				t.Errorf("next saw %d bytes, and want the %d of the last whole line", len(seen), len(c.last))
			}
			holds(t, log, strings.TrimSuffix(c.log, "\n")+"\nnext\n")
		})
	}
}

// An answer of 64 KiB is written and read back by the next call; an answer of 64 KiB and a byte is
// refused with the cap error before anything is written, Unbounded and with Aside alike, and the
// log is not moved.
//
// What it costs when this fails: AppendAfter writes a line it then refuses to read back, and every
// later call on that log is refused, for good on a chain, whose next alone could write the short line.
func TestAppendAfterRefusesAnAnswerLongerThanItReadsBack(t *testing.T) {
	t.Parallel()
	const most = 64 << 10
	x := strings.Repeat("x", most)
	opts := map[string][]LogOption{"Unbounded": {Unbounded()}, "Aside": {Aside("c.log.1")}}
	for what, o := range opts {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			root := openRoot(t, dir)
			log := filepath.Join(dir, "c.log")
			put0(t, log, "a\n")
			limit := int64(2 * most) // room for the line of 64 KiB, so Aside's log is not moved
			err := AppendAfter(t.Context(), root, "c.log", func([]byte) ([]byte, error) { return []byte(x + "x"), nil }, limit, o...)
			if err == nil || !strings.Contains(err.Error(), "64 KiB") {
				t.Errorf("an answer of 64 KiB and a byte: %v, and want the cap named", err)
			}
			holds(t, log, "a\n")
			alone(t, dir, "c.log")
			if err := AppendAfter(t.Context(), root, "c.log", func([]byte) ([]byte, error) { return []byte(x), nil }, limit, o...); err != nil {
				t.Fatalf("an answer of 64 KiB: %v", err)
			}
			var seen []byte
			if err := AppendAfter(t.Context(), root, "c.log", func(last []byte) ([]byte, error) { seen = last; return nil, nil }, limit, o...); err != nil {
				t.Fatalf("the call after the line of 64 KiB: %v", err)
			}
			if string(seen) != x {
				t.Errorf("the call after saw %d bytes, and want the %d written", len(seen), most)
			}
			holds(t, log, "a\n"+x+"\n")
		})
	}
}

// A refusal at the move, a link at the name aside, comes after next has run, as the move depends on
// its answer's length: next ran once, the call is refused, and the log and the link's target are as
// they were.
//
// What it costs when this fails: the log is moved over the link, or the answer is written past the
// cap; a caller reading the doc counts on next not having run.
func TestAppendAfterRefusedAtTheMoveHasRunNextAndWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := openRoot(t, dir)
	put0(t, filepath.Join(dir, "c.log"), "x\n")
	put0(t, filepath.Join(dir, "mine"), "mine\n")
	plantLink(t, "mine", filepath.Join(dir, "c.log.1"))
	ran := 0
	err := AppendAfter(t.Context(), root, "c.log", func([]byte) ([]byte, error) { ran++; return []byte("next"), nil }, 3, Aside("c.log.1"))
	if err == nil || ran != 1 {
		t.Errorf("AppendAfter answered %v and next ran %d times, and want a refusal after one run", err, ran)
	}
	holds(t, filepath.Join(dir, "c.log"), "x\n")
	holds(t, filepath.Join(dir, "mine"), "mine\n")
	if fi, err := os.Lstat(filepath.Join(dir, "c.log.1")); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("c.log.1 is %v (%v), and want the link left", fi, err)
	}
}

// A line next answers that would take the log past limit moves the log aside, and next runs again
// over the new log, with nil; only its last answer is written.
//
// What it costs when this fails: the new log begins with a line computed from a line it does not
// hold, or the answer is written into the log that is moved away, past its cap.
func TestAppendAfterOverTheCapMovesTheLogAndAsksAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := openRoot(t, dir)
	put0(t, filepath.Join(dir, "c.log"), "x\n")
	var calls []string
	err := AppendAfter(t.Context(), root, "c.log", func(last []byte) ([]byte, error) {
		if last == nil {
			calls = append(calls, "nil")
			return []byte("none"), nil
		}
		calls = append(calls, string(last))
		return append([]byte("seen "), last...), nil
	}, 3, Aside("c.log.1"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, " ") != "x nil" {
		t.Errorf("next saw %q, and want x and then nil", calls)
	}
	holds(t, filepath.Join(dir, "c.log.1"), "x\n")
	holds(t, filepath.Join(dir, "c.log"), "none\n")
	alone(t, dir, "c.log", "c.log.1")
}

// After the move, next runs over the new log as it is then: a line another writer put there between
// the move and this writer's next hold is what next sees, not nil, and the answer goes after it.
//
// What it costs when this fails: a chain's writer that lost the race to the new log computes its line
// as the first of an empty log, and the chain holds two first lines.
func TestAppendAfterOverTheCapSeesALineAnotherWriterPutInTheNewLog(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := openRoot(t, dir)
	log := filepath.Join(dir, "c.log")
	put0(t, log, "xxxx\n")
	looks := 0
	var calls []string
	err := AppendAfter(t.Context(), root, "c.log", func(last []byte) ([]byte, error) {
		calls = append(calls, string(last))
		return append([]byte("seen "), last...), nil
	}, 12, Aside("c.log.1"), LogOption(stepWith(func(at string) {
		if at != "look" {
			return
		}
		if looks++; looks == 2 { // the try after the move: another writer makes the new log first
			put0(t, log, "ab\n")
		}
	})))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, " ") != "xxxx ab" {
		t.Errorf("next saw %q, and want xxxx and then the other writer's ab", calls)
	}
	holds(t, filepath.Join(dir, "c.log.1"), "xxxx\n")
	holds(t, log, "ab\nseen ab\n")
	alone(t, dir, "c.log", "c.log.1")
}

// A link at the name and a log with a second name are refused as Append refuses them, next does
// not run, and what they lead to is not touched.
//
// What it costs when this fails: a link planted at a chain's name has a privileged writer read
// and append to a file of the attacker's choosing.
func TestAppendAfterRefusesALinkAndASecondNameAndNextDoesNotRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	for _, d := range []string{in, out} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(out, "target")
	put0(t, target, "theirs\n")
	put0(t, filepath.Join(in, "mine"), "mine\n")
	plantLink(t, "mine", filepath.Join(in, "linked.log"))
	if err := os.Link(target, filepath.Join(in, "named.log")); err != nil {
		t.Fatal(err)
	}
	root := openRoot(t, in)
	for _, name := range []string{"linked.log", "named.log"} {
		ran := false
		err := AppendAfter(t.Context(), root, name, func([]byte) ([]byte, error) { ran = true; return []byte("x"), nil }, 0, Unbounded())
		if err == nil || ran {
			t.Errorf("%s: AppendAfter answered %v and next ran: %v, and want a refusal before next", name, err, ran)
		}
	}
	holds(t, target, "theirs\n")
	holds(t, filepath.Join(in, "mine"), "mine\n")
}
