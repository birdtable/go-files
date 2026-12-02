package write

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the tests start this test binary again as a writer to kill and as two appenders
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// appendKept appends line to the log audit.log in dir, under a cap of 2 bytes, so a log holding
// one line moves aside before the next, with KeepAside(keep).
func appendKept(t *testing.T, dir, line string, keep int) error {
	t.Helper()
	root := openRoot(t, dir)
	return Append(t.Context(), root, "audit.log", []byte(line), 2, Aside("audit.log.1"), KeepAside(keep))
}

// KeepAside(n) keeps n older logs, the newest at Aside's name and the oldest at its ".n", each
// moved one name on as the log moves aside, the one past the oldest dropped.
//
// What it costs when this fails: an app that keeps three old logs loses its second to last, or
// finds them out of order, and reads an incident's lines in the wrong log.
func TestAppendKeepsNOlderLogsInOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for i := range 6 {
		if err := appendKept(t, dir, strconv.Itoa(i), 3); err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
	}
	for name, body := range map[string]string{"audit.log": "5\n", "audit.log.1": "4\n", "audit.log.2": "3\n", "audit.log.3": "2\n"} {
		holds(t, filepath.Join(dir, name), body)
	}
	alone(t, dir, "audit.log", "audit.log.1", "audit.log.2", "audit.log.3")
}

// KeepAside under 1, with Unbounded, over 1 with an Aside that does not end in ".1", and over 1
// where one of its names is the log's own are refused with fs.ErrInvalid before anything is
// opened, and nothing is made.
//
// What it costs when this fails: a count of 0 drops every old log, or a name of the n that is the
// log's own moves an old log over the live one.
func TestKeepAsideRefusesWhatItCannotKeep(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		what, log string
		opts      []LogOption
	}{
		{"none kept", "a.log", []LogOption{Aside("a.log.1"), KeepAside(0)}},
		{"under none", "a.log", []LogOption{Aside("a.log.1"), KeepAside(-1)}},
		{"Unbounded", "a.log", []LogOption{Unbounded(), KeepAside(2)}},
		{"an Aside without .1", "a.log", []LogOption{Aside("a.log.old"), KeepAside(2)}},
		{"the log among the names", "a.log.2", []LogOption{Aside("a.log.1"), KeepAside(3)}},
		{"the log among the names, unclean", "a.log.3", []LogOption{Aside("./a.log.1"), KeepAside(3)}},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			err := Append(t.Context(), openRoot(t, dir), c.log, []byte("line"), 100, c.opts...)
			if !errors.Is(err, fs.ErrInvalid) {
				t.Errorf("%s: %v, and want fs.ErrInvalid", c.what, err)
			}
			alone(t, dir)
		})
	}
	dir := t.TempDir()
	if err := Append(t.Context(), openRoot(t, dir), "a.log.2", []byte("line"), 100, Aside("a.log.1"), KeepAside(1)); err != nil {
		t.Errorf("KeepAside(1), the log at what would be its .2: %v, and want it written", err)
	}
}

// A link or a folder at one of KeepAside's names that the shift reaches is refused before any log
// moves, and no line is written; what the link leads to is not touched.
//
// What it costs when this fails: a link planted at an old log's name makes a privileged writer
// move a log over the file it leads to, or a log is dropped into a folder no reader looks in.
func TestKeepAsideRefusesALinkOrAFolderAtAnOlderName(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"link", "folder"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			put0(t, filepath.Join(dir, "audit.log"), "L\n")
			put0(t, filepath.Join(dir, "audit.log.1"), "1\n")
			put0(t, filepath.Join(dir, "theirs"), "theirs")
			if kind == "link" {
				plantLink(t, "theirs", filepath.Join(dir, "audit.log.2"))
			} else if err := os.Mkdir(filepath.Join(dir, "audit.log.2"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := appendKept(t, dir, "N", 3); err == nil {
				t.Errorf("a %s at audit.log.2: <nil>, and want it refused", kind)
			}
			holds(t, filepath.Join(dir, "audit.log"), "L\n")
			holds(t, filepath.Join(dir, "audit.log.1"), "1\n")
			holds(t, filepath.Join(dir, "theirs"), "theirs")
			alone(t, dir, "audit.log", "audit.log.1", "audit.log.2", "theirs")
		})
	}
}

// A writer killed after its first move of an older log, with a free name among the n and with
// none, loses no log and overwrites none, and the next Append finishes the move: every log is one
// name on, the oldest past the n dropped.
//
// What it costs when this fails: a crash while logs move on loses an old log, the record of what
// happened before the crash.
func TestKeepAsideKilledMidShiftLosesNoLog(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		what   string
		keep   int
		older  []string // the bodies at .1 and on, before the writer runs
		killed map[string]string
	}{
		{"a free name", 4, []string{"1\n", "2\n"}, map[string]string{"audit.log": "L\n", "audit.log.1": "1\n", "audit.log.3": "2\n"}},
		{"every name taken", 3, []string{"1\n", "2\n", "3\n"}, map[string]string{"audit.log": "L\n", "audit.log.1": "1\n", "audit.log.3": "2\n"}},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			log := filepath.Join(dir, "audit.log")
			put0(t, log, "L\n")
			for i, body := range c.older {
				put0(t, log+"."+strconv.Itoa(i+1), body)
			}
			killMidShift(t, log, c.keep)
			names := []string{}
			for name, body := range c.killed {
				holds(t, filepath.Join(dir, name), body)
				names = append(names, name)
			}
			slices.Sort(names)
			alone(t, dir, names...)
			if err := appendKept(t, dir, "N", c.keep); err != nil {
				t.Fatalf("the next Append: %v", err)
			}
			for name, body := range map[string]string{"audit.log": "N\n", "audit.log.1": "L\n", "audit.log.2": "1\n", "audit.log.3": "2\n"} {
				holds(t, filepath.Join(dir, name), body)
			}
			alone(t, dir, "audit.log", "audit.log.1", "audit.log.2", "audit.log.3")
		})
	}
}

// killMidShift starts a writer that appends to the full log with KeepAside(keep) and kills it once
// it says it moved the first older log on.
func killMidShift(t *testing.T, log string, keep int) {
	t.Helper()
	cmd := helperCmd(t, "shift-stop", log, strconv.Itoa(keep))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = &strings.Builder{}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "shifted" {
		_ = cmd.Wait()
		t.Fatalf("the writer said %q (%v; %s), and want shifted", line, err, cmd.Stderr)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

// Two processes appending at once with KeepAside(5) lose no line and cut none: the older logs and
// the log hold every line of each, in its order, and none is dropped while fewer than six files
// hold them.
//
// What it costs when this fails: two writers that both move the older logs on, one inside the
// other's shift, drop or overwrite an old log, and an audit trail loses its lines.
func TestAppendKeepFromTwoProcessesLosesAndCutsNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "audit.log")
	const n, limit = 1000, 3000 // 11780 bytes in all: the log moves three or four times
	var cmds []*exec.Cmd
	for _, tag := range []string{"a", "b"} {
		cmd := helperCmd(t, "append-keep", log, tag, strconv.Itoa(n), strconv.Itoa(limit), "5")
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
	if _, err := os.Lstat(log + ".3"); err != nil {
		t.Errorf("audit.log.3: %v, and want the logs moved on at least three times", err)
	}
	countIn(t, []string{log + ".5", log + ".4", log + ".3", log + ".2", log + ".1", log}, true, n, limit)
}
