package write

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/internal/loghold"
)

// LogOption is one way a log Append keeps differs from the plain one, which is made 0600, and
// Aside, which names where a full log moves, as Append takes no default, or Unbounded, a log never
// moved. It is a type of its own, so an Option Append does not read, as Owner or Check, is no
// option it takes.
type LogOption func(*options)

// LogMode is the mode of a log Append makes, at first and after each move, exactly: the umask
// does not narrow it. A log already there keeps its own. It must give the owner read and write,
// as Append opens the log for both. Windows refuses it with ErrNoMode, as Mode: a new log there
// has the owner-only access list Option says.
func LogMode(perm fs.FileMode) LogOption {
	return func(o *options) { o.perm, o.modeSet = perm&fs.ModePerm, true }
}

// Aside is the name beneath root a full log is moved to, over the one there. Append takes no
// default name: without Aside or Unbounded, or with Aside("") alone, it is refused with ErrNoAside
// before anything is opened, and no line is written, so where an old log goes is always the
// caller's. A caller that keeps more than one old log gives KeepAside.
// It must not be the log's own name: as written or cleaned it is refused before anything is
// opened, and in a spelling the volume alone reads as the log (another case where the volume
// ignores case, or on Windows a trailing dot or space) it is refused at the move, which finds the
// file at it is the log, and no line is written.
func Aside(name string) LogOption { return func(o *options) { o.aside = name } }

// ErrNoAside is Append's refusal when no Aside names where a full log moves.
var ErrNoAside = errors.New("no Aside names where a full log moves, and Append takes no default, so no line is written")

// Unbounded is a log that is never moved aside, for a log its readers count by byte offset or by
// line from its start, or a chain AppendAfter keeps: Append and AppendAfter read no limit, ask for
// no Aside, and append each line to the log at the name whatever its size. Unbounded with an Aside
// that names a file is refused with an error matching fs.ErrInvalid before anything is opened, and
// no line is written. A LogWriter given it never moves its log.
func Unbounded() LogOption { return func(o *options) { o.unbounded = true } }

// KeepAside keeps n older logs, not one: Aside's name, which must then end in ".1", and the same
// name ending in ".2" and on to "."+n, the oldest last. Before a full log moves aside, under
// Append's hold, the older logs move one name on, the newest last, into the first of the n names
// that holds no log. Where every name holds one, the next to oldest moves over the oldest, as a
// full log moves over Aside's name, and the oldest is dropped; where one is free, the logs before
// it move up into it and none is dropped, so a move that a crash cut short loses no log, and the
// next move finishes it. Every move but the one over the oldest is confine.RenameNoReplace's,
// which replaces nothing: a name taken since its look is refused, and no line is written. A link,
// anything that is not a plain file, or the log itself by another spelling at any of the n names
// is refused as at Aside's, before anything moves, and no line is written. KeepAside(1) is the
// default, one older log. n under 1, n over 1 with an Aside that does not end in ".1", KeepAside
// with Unbounded, and one of the n names that cleans to the log's own are refused with an error
// matching fs.ErrInvalid before anything is opened, and no line is written. Where
// confine.RenameNoReplace refuses as unsupported (FreeBSD and the other systems it names), a move
// of n over 1 that has older logs to move on is refused with its error, and no line is written.
func KeepAside(n int) LogOption { return func(o *options) { o.older, o.olderSet = n, true } }

// Append adds line and a newline to the log at name beneath root, in one write, and keeps the log
// under limit bytes: a line that would take it past limit first moves the log aside, to Aside's
// name, over the one there, and goes into a new log. A line is never cut, so a line longer than
// limit is a log of its own. A log that is not there is made 0600, or LogMode's mode.
//
// A log whose last byte is not a newline has a torn last line, which a crash in another writer's
// write can leave: Append ends it, with a newline put before line in the same one write, so the
// new line never joins the torn one. The torn line is kept as it is, never cut, and a reader sees
// it as a line of its own. The newline counts toward limit; a log moved aside keeps its torn line.
//
// A link at the name or at the name aside, anything there that is not a plain file, and a log with
// a second name are refused, and the line goes nowhere. Two processes appending at once each hold
// the log for the look, the move and the write, so no line is cut. The hold is Append's own, which
// Append alone takes: one another process's Append keeps is waited on until ctx ends, and then
// refused with ctx's error, found by errors.Is, and the line goes nowhere. Append always tries the
// hold once, so a ctx already ended still writes to a log no other process holds. lock.Take or
// lock.Wait on the log keeps Append out on Unix, where both lock the whole file, and not on
// Windows, where Append locks a byte past the log's end and lock its first byte. There, with
// lock's hold on an empty or one-byte log, Append's write or read is of that first byte, and is
// refused at once with ERROR_LOCK_VIOLATION, found by errors.Is, neither let in nor kept waiting:
// the line goes nowhere. On Windows a name whose last part ends in a dot or
// a space is refused before anything is opened, with an error matching fs.ErrInvalid, as the
// system strips the end and would reach another log. On Windows a move that another process holds back
// is tried again for about 635 ms, as File's rename is: the window is a fact of the system, not
// the caller's. Any other failure is said as it is.
func Append(ctx context.Context, root *os.Root, name string, line []byte, limit int64, opts ...LogOption) error {
	return appendWith(ctx, root, name, line, limit, logSettle(opts))
}

// logSettle is the options opts give a log.
func logSettle(opts []LogOption) options {
	o := settle(nil)
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// AppendAfter is Append of a line computed from the log's last one, with no other writer between
// the read and the write: under Append's hold it reads the log back from its end to its last whole
// line and hands it to next, without its newline, and appends what next answers as Append appends
// line. next sees nil for a log with no whole line, an empty or new one among them, and an empty
// line as an empty slice it may keep. A torn last line is not a whole line: next sees the whole line
// before it, and what next answers is put after the torn line, which is ended first, as Append ends
// it. A result of length zero writes nothing, nil or not, so Append is the way to write an empty line;
// an error from next writes nothing and comes back as it is, found by errors.Is. A new log is made
// even when nothing is written to it.
//
// The read goes back at most 64 KiB for the last whole line, without its newline, and at most 64 KiB
// past a torn line: a log whose line is longer is refused, and nothing is written. An answer longer
// than 64 KiB is refused too, before anything is written, so a log AppendAfter alone writes is never one.
//
// next runs under the hold, so it must not block or append to the same log, which would wait on its own
// hold. It may run more than once in one call: when its answer would take the log past limit, the log is
// moved aside and next runs again over the new log as it is then, nil where it holds no whole line yet, or
// the line another writer put there first; only its last answer is written. So next must do nothing but
// answer, and a chain, which counts on its last line, must take Unbounded. Every refusal of Append's, of a
// name, an option, a link or a second name, is AppendAfter's, before next runs; a nil next is refused, matching fs.ErrInvalid.
// A refusal at the move, of a name aside that is the log by another spelling or is not a plain file, comes
// after next has run, as the move depends on its answer's length, and nothing is written.
func AppendAfter(ctx context.Context, root *os.Root, name string, next func(last []byte) ([]byte, error), limit int64, opts ...LogOption) error {
	if next == nil {
		return fmt.Errorf("%s: AppendAfter has no next to compute the line, so none is written: %w", name, fs.ErrInvalid)
	}
	return appendBy(ctx, root, name, after(next), limit, logSettle(opts))
}

// after is AppendAfter's line: next's answer to the log's last whole line, with its newline, or nil
// for a line not written.
func after(next func(last []byte) ([]byte, error)) func(*os.File, int64, bool) ([]byte, error) {
	return func(f *os.File, size int64, torn bool) ([]byte, error) {
		last, err := lastLine(f, size, torn)
		if err != nil {
			return nil, err
		}
		line, err := next(last)
		if err != nil || len(line) == 0 {
			return nil, err
		}
		if len(line) > afterMost { // a line AppendAfter would refuse to read back is never written
			return nil, fmt.Errorf("next's answer of %d bytes is longer than the %d KiB AppendAfter reads back, so no line is written", len(line), afterMost>>10)
		}
		return append(slices.Clip(line), '\n'), nil
	}
}

// appendWith is Append with a test's options: steps "look", "held" and "checked" (once pinned).
// Its options' perm is the mode of a log it makes, and aside the name a full log moves to, which
// "" leaves unnamed and refused.
func appendWith(ctx context.Context, root *os.Root, name string, line []byte, limit int64, o options) error {
	line = append(slices.Clip(line), '\n')
	return appendBy(ctx, root, name, func(*os.File, int64, bool) ([]byte, error) { return line, nil }, limit, o)
}

// appendBy is appendWith of the line made answers under the hold, given the held log, its size and
// whether its last line is torn: a line with its newline, or nil for none.
func appendBy(ctx context.Context, root *os.Root, name string, made func(*os.File, int64, bool) ([]byte, error), limit int64, o options) error {
	if err := rootOnPipes(root, name); err != nil {
		return fmt.Errorf("%s beneath %s: %w", name, root.Name(), err)
	}
	if err := logNamed(name); err != nil {
		return fmt.Errorf("%s beneath %s: %w", name, root.Name(), err)
	}
	if err := logOptions(name, o); err != nil {
		return fmt.Errorf("%s beneath %s: %w", name, root.Name(), err)
	}
	for range tries {
		again, err := appendOnce(ctx, root, name, made, limit, o)
		if err != nil {
			return fmt.Errorf("%s beneath %s: %w", name, root.Name(), err)
		}
		if !again {
			return nil
		}
	}
	return fmt.Errorf("%s beneath %s was moved by another writer %d times while this one tried", name, root.Name(), tries)
}

// appendOnce writes the line made answers, or moves the log aside, and answers whether to go again.
func appendOnce(ctx context.Context, root *os.Root, name string, made func(*os.File, int64, bool) ([]byte, error), limit int64, o options) (again bool, err error) {
	f, mine, at, err := loghold.Take(ctx, root, name, logHow(root, name, o))
	if errors.Is(err, loghold.ErrMoved) {
		return true, nil // moved by another writer before this one held it
	}
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, loghold.Release(f)) }()
	unpin, err := pin(root, name, mine)
	if unpin == nil || err != nil {
		return err == nil, err // no unpin and no error: moved since the match, or not the held log
	}
	defer func() { err = errors.Join(err, unpin()) }()
	o.reached("checked")
	if err := loghold.Opened(f, name, at); err != nil { // counted by the look that matched: a link the open followed, swapped for a hard link
		return false, err
	}
	torn, err := tornAt(f, mine.Size())
	if err != nil {
		return false, err
	}
	line, err := made(f, mine.Size(), torn)
	if line == nil || err != nil {
		return false, err
	}
	if !o.unbounded && mine.Size() > 0 && mine.Size()+ends(torn)+int64(len(line)) > limit {
		if fi, err := root.Lstat(o.aside); err == nil && os.SameFile(fi, at) {
			// a spelling logOptions cannot see: another case on a volume that ignores it, or on
			// Windows a trailing dot or space, which os.Root strips
			return false, fmt.Errorf("%s is the log itself, by another spelling, and the log is not moved over it, so no line is written", o.aside)
		} else if err == nil && !fi.Mode().IsRegular() {
			return false, fmt.Errorf("%s is %v, not a plain file, and the log is not moved over it", o.aside, fi.Mode().Type())
		}
		if err := shiftOlder(root, at, o); err != nil {
			return false, err
		}
		return true, errors.Join(unpin(), aside(root, name, o.aside)) // the pin is let go first: the rename needs delete
	}
	if torn {
		line = append([]byte{'\n'}, line...) // one write: the torn line ended and the new one after it
	}
	_, err = f.Write(line)
	return false, err
}

// shiftOlder moves KeepAside's older logs one name on, under Append's hold, before the full log
// moves to Aside's name: it looks at the n names in order to the first that holds no log, or to
// the oldest where every one holds one, and moves each log before that name into the next, the
// newest last. Each name it looks at must hold a plain file that is not the log at. Every move but
// the one over the oldest replaces nothing, so a move a crash cut short leaves a free name the
// next shift moves into, and no log is lost. Step "shifted" follows each move.
func shiftOlder(root *os.Root, at fs.FileInfo, o options) error {
	if o.older < 2 { // one older log, or KeepAside not given: Aside's name alone, judged by appendOnce
		return nil
	}
	gap := 0
	for k := 1; k <= o.older && gap == 0; k++ {
		fi, err := root.Lstat(olderName(o, k))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			gap = k
		case err != nil:
			return err
		case os.SameFile(fi, at):
			return fmt.Errorf("%s is the log itself, by another spelling, and no older log is moved onto it, so no line is written", olderName(o, k))
		case !fi.Mode().IsRegular():
			return fmt.Errorf("%s is %v, not a plain file, and no older log is moved onto it, so no line is written", olderName(o, k), fi.Mode().Type())
		}
	}
	full, last := gap == 0, gap
	if full {
		last = o.older
	}
	for k := last; k > 1; k-- {
		from, to := olderName(o, k-1), olderName(o, k)
		var err error
		if full && k == last {
			err = aside(root, from, to) // over the oldest, which is dropped
		} else {
			err = retried(func() error { return confine.RenameNoReplace(root, from, to) })
		}
		if err != nil {
			return fmt.Errorf("the older log %s is not moved on to %s, so no line is written: %w", from, to, err)
		}
		o.reached("shifted")
	}
	return nil
}

// olderName is KeepAside's k-th name, 1 the newest: Aside's own, and from 2 on Aside's with its
// ".1" made "."+k.
func olderName(o options, k int) string {
	if k == 1 {
		return o.aside
	}
	return strings.TrimSuffix(o.aside, ".1") + "." + strconv.Itoa(k)
}

// tornAt reports whether the log open at f, size bytes long, ends in anything but a newline: a last
// line a crash cut off. It reads the last byte through f, under Append's hold.
func tornAt(f *os.File, size int64) (bool, error) {
	if size == 0 {
		return false, nil
	}
	b := make([]byte, 1)
	if _, err := f.ReadAt(b, size-1); err != nil {
		return false, fmt.Errorf("the log's last byte could not be read, so no line is written: %w", err)
	}
	return b[0] != '\n', nil
}

// ends is the newline a torn log's next line takes before it.
func ends(torn bool) int64 {
	if torn {
		return 1
	}
	return 0
}

// logOptions refuses what Append's options cannot do, before anything is opened: no name aside,
// a name aside for a log Unbounded,
// Shared, which is File's, a mode where a file has none, a mode its owner cannot read and write the log by, and a log moved
// aside over itself by a name that cleans to its own. A spelling the volume alone reads as the
// log is appendOnce's to refuse, at the move.
func logOptions(name string, o options) error {
	if o.unbounded && o.aside != "" {
		return fmt.Errorf("an Unbounded log is never moved aside, and Aside names %s to move it to, so no line is written: %w", o.aside, fs.ErrInvalid)
	}
	if o.aside == "" && !o.unbounded {
		return ErrNoAside
	}
	if o.shared { // File's alone, reached as LogOption(Shared()): a log is its owner's
		return fmt.Errorf("a log takes LogMode and not Shared, which is File's, so no line is written: %w", fs.ErrInvalid)
	}
	if o.modeSet {
		if err := modeGiven(); err != nil {
			return err
		}
	}
	if o.perm&0o600 != 0o600 {
		return fmt.Errorf("a log's mode gives its owner read and write, as Append opens it for both, and %#o does not, so no line is written", o.perm)
	}
	if o.aside != "" && filepath.Clean(o.aside) == filepath.Clean(name) {
		return fmt.Errorf("the log would be moved aside to its own name, %s, so no line is written", o.aside)
	}
	return keptOptions(name, o)
}

// keptOptions refuses KeepAside's count under 1, with Unbounded, over 1 with an Aside that does
// not end in ".1", and over 1 where one of its names cleans to the log's own.
func keptOptions(name string, o options) error {
	switch {
	case !o.olderSet:
		return nil
	case o.older < 1:
		return fmt.Errorf("KeepAside keeps at least one older log, and %d is under that, so no line is written: %w", o.older, fs.ErrInvalid)
	case o.unbounded:
		return fmt.Errorf("an Unbounded log is never moved aside, and KeepAside keeps %d older logs, so no line is written: %w", o.older, fs.ErrInvalid)
	case o.older > 1 && !strings.HasSuffix(o.aside, ".1"):
		return fmt.Errorf("KeepAside's %d older logs are named from Aside's, which must end in \".1\", and %s does not, so no line is written: %w", o.older, o.aside, fs.ErrInvalid)
	}
	c := filepath.Clean(name) // the one of the n names that could clean to the log's: the k its last dot ends in
	k, err := strconv.Atoi(c[strings.LastIndexByte(c, '.')+1:])
	if o.older > 1 && err == nil && k >= 2 && k <= o.older && filepath.Clean(olderName(o, k)) == c {
		return fmt.Errorf("KeepAside would move an older log onto the log's own name, %s, so no line is written: %w", olderName(o, k), fs.ErrInvalid)
	}
	return nil
}

// logHow is what Append brings to loghold.Take for the log at name beneath root: its create, which
// makes the log by an exclusive create and gives it o's perm on the descriptor, whatever the umask;
// fileid's test seam; and its test steps "look" and "held".
func logHow(root *os.Root, name string, o options) loghold.How {
	return loghold.How{
		Create: func(flag int) (*os.File, error) {
			f, err := newFile(root, name, flag, o)
			if err != nil {
				return nil, err
			}
			if err := mode(f, o.perm); err != nil {
				return nil, errors.Join(err, f.Close())
			}
			return f, nil
		},
		ForceNoIndex: o.forceNoIndex(),
		Look:         func() { o.reached("look") },
		Held:         func() { o.reached("held") },
	}
}

// afterMost is how far AppendAfter reads back for the log's last whole line, and past a torn one.
const afterMost = 64 << 10

// lastLine is the last whole line of the log open at f, size bytes long, without its newline, read
// through f under the hold: nil where there is none, and past a torn last line.
func lastLine(f *os.File, size int64, torn bool) ([]byte, error) {
	end := size // just past the last whole line's newline
	if torn {
		start, err := lineStart(f, size, "the torn line at the log's end")
		if err != nil {
			return nil, err
		}
		end = start
	}
	if end == 0 {
		return nil, nil
	}
	start, err := lineStart(f, end-1, "the log's last whole line")
	if err != nil {
		return nil, err
	}
	line := make([]byte, end-1-start)
	if _, err := f.ReadAt(line, start); err != nil {
		return nil, fmt.Errorf("the log's last line could not be read, so no line is written: %w", err)
	}
	return line, nil
}

// lineStart is where the line that ends at at begins in the log open at f: just past the newline
// before it, or the log's start. It reads back a step at a time, and refuses a line longer than
// afterMost, which what names.
func lineStart(f *os.File, at int64, what string) (int64, error) {
	b := make([]byte, 4<<10)
	for end := at; end > 0; {
		n := min(int64(len(b)), end, afterMost+1-(at-end))
		if n <= 0 {
			break
		}
		from := end - n
		if _, err := f.ReadAt(b[:n], from); err != nil {
			return 0, fmt.Errorf("the log could not be read back, so no line is written: %w", err)
		}
		if i := bytes.LastIndexByte(b[:n], '\n'); i >= 0 {
			return from + int64(i) + 1, nil
		}
		end = from
	}
	if at <= afterMost {
		return 0, nil
	}
	return 0, fmt.Errorf("%s is longer than the %d KiB AppendAfter reads back, so no line is written", what, afterMost>>10)
}
