package write

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Replace gives the new file the name, over the old one or where none is, and leaves nothing at the
// name the new file had: with IfHolds of what the old file holds, and with NoSync.
//
// What it costs when this fails: a program that built its new file beside the old one cannot put it
// in place, or is left with a second copy it never sees.
func TestReplaceGivesTheNewFileTheName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		old  bool
		opts []Option
	}{
		{"over an old file", true, nil},
		{"where no file is", false, nil},
		{"over an old file that holds what is expected", true, []Option{IfHolds(sha256.Sum256([]byte("old")))}},
		{"with NoSync", true, []Option{NoSync()}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			file, fresh := filepath.Join(dir, "app.db"), filepath.Join(dir, "app.db.new")
			if c.old {
				put0(t, file, "old")
			}
			put0(t, fresh, "new")
			want, err := os.Lstat(fresh)
			// On Windows Lstat's answer finds which file it is of at its first SameFile, by the path.
			if err != nil || !os.SameFile(want, want) {
				t.Fatalf("the new file before the call: %v (%v)", want, err)
			}
			if err := Replace(file, fresh, c.opts...); err != nil {
				t.Fatal(err)
			}
			holds(t, file, "new")
			if got, err := os.Lstat(file); err != nil || !os.SameFile(got, want) {
				t.Errorf("the file in place is %v (%v), and want the very file that was at %s", got, err, fresh)
			}
			alone(t, dir, "app.db")
		})
	}
}

// At each step of a Replace the name holds the old file whole, till the rename, and the new one
// whole from there: read at every step, and by a reader that opens the name again and again while
// one file after another takes it. No read finds the name missing, or a part of a file.
//
// What it costs when this fails: a program that opens a database or a config while it is replaced
// finds no file, or half of one.
func TestReplaceLeavesTheOldFileOrTheNewOneAtEveryMoment(t *testing.T) {
	t.Parallel()
	const size = 1 << 16
	body := func(c byte) []byte { return bytes.Repeat([]byte{c}, size) }
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	// read answers the one letter the file at the name is made of.
	read := func() (byte, error) {
		f, err := root.Open("app.db")
		if err != nil {
			return 0, fmt.Errorf("open the name: %w", err)
		}
		b, err := io.ReadAll(f)
		if err = errors.Join(err, f.Close()); err != nil {
			return 0, err
		}
		if len(b) != size || !bytes.Equal(b, body(b[0])) {
			return 0, fmt.Errorf("%d bytes that are not one whole file", len(b))
		}
		return b[0], nil
	}
	file, fresh := filepath.Join(dir, "app.db"), filepath.Join(dir, "app.db.new")
	put0(t, file, string(body('a')))

	put0(t, fresh, string(body('b')))
	want, steps := byte('a'), []string{}
	err = Replace(file, fresh, IfHolds(sha256.Sum256(body('a'))), stepWith(func(at string) {
		if at == "placed" {
			want = 'b'
		}
		steps = append(steps, at)
		if got, err := read(); err != nil || got != want {
			t.Errorf("at the step %q the name reads %q (%v), and want %q", at, got, err, want)
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want != 'b' {
		t.Fatalf("the rename was never reached: the steps were %v", steps)
	}

	stop, reads, wrong := make(chan struct{}), 0, make(chan error, 1)
	started := make(chan struct{})
	go func() {
		defer close(wrong)
		for {
			if _, err := read(); err != nil {
				wrong <- fmt.Errorf("read %d: %w", reads, err)
				return
			}
			if reads++; reads == 1 {
				close(started)
			}
			select {
			case <-stop:
				return
			default:
			}
		}
	}()
	select {
	case <-started:
	case err := <-wrong:
		t.Fatalf("the reader's first look: %v", err)
	}
	var failed error
	for i := 0; i < 200 && failed == nil; i++ {
		put0(t, fresh, string(body("cd"[i%2])))
		failed = Replace(file, fresh, NoSync())
	}
	close(stop)
	if err := <-wrong; err != nil {
		t.Errorf("a reader that opens the name again and again: %v, and want one whole file each time", err)
	}
	if failed != nil {
		t.Errorf("a replace while a reader opens the name again and again: %v", failed)
	}
	t.Logf("the reader read the name %d times", reads)
}

// Each refusal leaves both names as they were: a link, a folder at either name, a missing new file,
// names in two folders, names that are one on some system, two names of one file, an old file that
// holds something else or is missing under IfHolds, and every option but IfHolds and NoSync.
//
// What it costs when this fails: a link's target is written over or a folder's name taken, a file
// another program changed is lost, or an option that does nothing lets the caller think the mode or
// the owner was set.
func TestReplaceRefusesAndLeavesBothNames(t *testing.T) {
	t.Parallel()
	type names struct{ file, fresh string }
	plain := names{"app", "app.new"}
	given := func(opts ...Option) func(*testing.T, string) (names, []Option) {
		return func(*testing.T, string) (names, []Option) { return plain, opts }
	}
	named := func(file, fresh string) func(*testing.T, string) (names, []Option) {
		return func(*testing.T, string) (names, []Option) { return names{file, fresh}, nil }
	}
	for _, c := range []struct {
		name string
		make func(t *testing.T, dir string) (names, []Option)
		want error // nil for a refusal that matches no error of its own
		says string
	}{
		{"a link at the file", func(t *testing.T, dir string) (names, []Option) {
			t.Helper()
			plantLink(t, "app", filepath.Join(dir, "link"))
			return names{"link", "app.new"}, nil
		}, nil, "not a plain file"},
		{"a link to nothing at the file", func(t *testing.T, dir string) (names, []Option) {
			t.Helper()
			plantLink(t, "gone", filepath.Join(dir, "link"))
			return names{"link", "app.new"}, nil
		}, nil, "not a plain file"},
		{"a link at the new file", func(t *testing.T, dir string) (names, []Option) {
			t.Helper()
			plantLink(t, "app.new", filepath.Join(dir, "link"))
			return names{"app", "link"}, nil
		}, nil, "not a plain file"},
		{"a folder at the file", func(t *testing.T, dir string) (names, []Option) {
			t.Helper()
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			return names{"sub", "app.new"}, nil
		}, nil, "not a plain file"},
		{"a folder at the new file", func(t *testing.T, dir string) (names, []Option) {
			t.Helper()
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			return names{"app", "sub"}, nil
		}, nil, "not a plain file"},
		{"a new file that is missing", named("app", "app.none"), fs.ErrNotExist, ""},
		{"two folders", func(t *testing.T, dir string) (names, []Option) {
			t.Helper()
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			put0(t, filepath.Join(dir, "sub", "app.new"), "new")
			return names{"app", filepath.Join("sub", "app.new")}, nil
		}, fs.ErrInvalid, "share one folder"},
		{"one name twice", named("app", "app"), fs.ErrInvalid, "one name"},
		{"names that differ in case alone", named("APP.new", "app.new"), fs.ErrInvalid, "one name"},
		{"a file ending in a dot", named("app.", "app.new"), fs.ErrInvalid, "not one plain name"},
		{"two names of one file", func(t *testing.T, dir string) (names, []Option) {
			t.Helper()
			if err := os.Link(filepath.Join(dir, "app"), filepath.Join(dir, "second")); err != nil {
				t.Fatal(err)
			}
			return names{"app", "second"}, nil
		}, fs.ErrInvalid, "two names of one file"},
		{"an old file that holds something else", given(IfHolds(sha256.Sum256([]byte("other")))), ErrChanged, ""},
		{"no old file, where one is expected", func(*testing.T, string) (names, []Option) {
			return names{"none", "app.new"}, []Option{IfHolds(sha256.Sum256([]byte("old")))}
		}, ErrChanged, ""},
		{"Mode", given(Mode(0o600)), fs.ErrInvalid, "Replace takes"},
		{"Shared", given(Shared()), fs.ErrInvalid, "Replace takes"},
		{"KeepMode", given(KeepMode()), fs.ErrInvalid, "Replace takes"},
		{"KeepOwner", given(KeepOwner()), fs.ErrInvalid, "Replace takes"},
		{"Owner", given(Owner(-1, 0)), fs.ErrInvalid, "Replace takes"},
		{"NoReplace", given(NoReplace()), fs.ErrInvalid, "Replace takes"},
		{"Gone", given(Gone()), fs.ErrInvalid, "Replace takes"},
		{"Runnable", given(Runnable()), fs.ErrInvalid, "Replace takes"},
		{"Check", given(Check(func(*os.File) error { return nil })), fs.ErrInvalid, "Replace takes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			put0(t, filepath.Join(dir, "app"), "old")
			put0(t, filepath.Join(dir, "app.new"), "new")
			n, opts := c.make(t, dir)
			before := pictured(t, dir)
			err := Replace(filepath.Join(dir, n.file), filepath.Join(dir, n.fresh), opts...)
			if err == nil || c.want != nil && !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("Replace is %v, and want it refused matching %v and saying %q", err, c.want, c.says)
			}
			if after := pictured(t, dir); after != before {
				t.Errorf("the refusal left\n%s\nand want what was there:\n%s", after, before)
			}
		})
	}
}

// pictured is each name in dir, a line each: what kind it is, and what it holds or leads to.
func pictured(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	for _, name := range namesIn(t, dir) {
		path := filepath.Join(dir, name)
		fi, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		held := ""
		switch {
		case fi.Mode().Type() == fs.ModeSymlink:
			held, err = os.Readlink(path)
		case fi.Mode().IsRegular():
			var b []byte
			b, err = os.ReadFile(path)
			held = string(b)
		}
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf("%s %v %q", name, fi.Mode(), held))
	}
	return strings.Join(lines, "\n")
}

// The bytes of the new file are flushed before the rename, while the name still holds the old file,
// and a flush that fails moves nothing; NoSync flushes neither them nor the folder.
//
// What it costs when this fails: a power cut after a replace leaves the name with a file whose bytes
// never reached the disk, and the old one gone.
func TestReplaceFlushesTheNewFileBeforeItMoves(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, fresh := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
	put0(t, file, "old")
	put0(t, fresh, "new")
	before := pictured(t, dir)

	failed := errors.New("no flush")
	err := Replace(file, fresh, flushFileWith(func(*os.File) error { return failed }))
	if !errors.Is(err, failed) || errors.Is(err, ErrNotDurable) {
		t.Errorf("Replace is %v, and want the flush's own error, with nothing in place", err)
	}
	if after := pictured(t, dir); after != before {
		t.Errorf("a flush that failed left\n%s\nand want what was there:\n%s", after, before)
	}

	var flushed []string
	seams := []Option{
		flushFileWith(func(f *os.File) error {
			b, err := io.ReadAll(f)
			if err != nil {
				t.Error(err)
			}
			holds(t, file, "old")
			flushed = append(flushed, "the file "+string(b))
			return nil
		}),
		syncWith(func(*os.Root, string) error {
			holds(t, file, "new")
			flushed = append(flushed, "the folder")
			return nil
		}),
	}
	if err := Replace(file, fresh, seams...); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(flushed, ", "); got != "the file new, the folder" {
		t.Errorf("flushed: %s, and want the new file, then the folder", got)
	}

	flushed = nil
	put0(t, fresh, "newer")
	if err := Replace(file, fresh, append(seams, NoSync())...); err != nil {
		t.Fatal(err)
	}
	holds(t, file, "newer")
	if flushed != nil {
		t.Errorf("NoSync flushed %v, and want nothing", flushed)
	}
}

// What it costs when this fails: a folder that could not be flushed is reported as a replace that is
// on the disk, and a power cut brings back the old file unannounced.
func TestReplaceSaysAFolderItCouldNotFlush(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, fresh := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
	put0(t, file, "old")
	put0(t, fresh, "new")
	err := Replace(file, fresh, syncWith(func(*os.Root, string) error { return errors.New("no flush") }))
	if !errors.Is(err, ErrNotDurable) {
		t.Errorf("Replace is %v, and want ErrNotDurable", err)
	}
	holds(t, file, "new")
	alone(t, dir, "app")
}

// A file put at either name once Replace has looked there is seen by its last look: another file at
// the new file's name is refused as swapped, and one at the old file's name, or bytes written to it,
// is ErrChanged under IfHolds. Nothing is moved.
//
// What it costs when this fails: a file nobody checked takes the name, or a change another program
// made while the new file was flushed is lost.
func TestReplaceRefusesAFileChangedOnceItWasLookedAt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		change func(t *testing.T, file, fresh string)
		want   error
		says   string
		left   [2]string // what the file and the new file then hold
	}{
		{"another new file", func(t *testing.T, _, fresh string) {
			t.Helper()
			another(t, fresh, "bad")
		}, nil, "swapped", [2]string{"old", "bad"}},
		{"another old file", func(t *testing.T, file, _ string) {
			t.Helper()
			another(t, file, "old")
		}, ErrChanged, "", [2]string{"old", "new"}},
		{"an old file written to", func(t *testing.T, file, _ string) {
			t.Helper()
			put0(t, file, "won")
		}, ErrChanged, "", [2]string{"won", "new"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			file, fresh := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
			put0(t, file, "old")
			put0(t, fresh, "new")
			reached := false
			err := Replace(file, fresh, IfHolds(sha256.Sum256([]byte("old"))), stepWith(func(at string) {
				if at == "flushed" {
					reached = true
					c.change(t, file, fresh)
				}
			}))
			if !reached {
				t.Fatalf("the step \"flushed\" was never reached: %v", err)
			}
			if err == nil || c.want != nil && !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("Replace is %v, and want it refused matching %v and saying %q", err, c.want, c.says)
			}
			holds(t, file, c.left[0])
			holds(t, fresh, c.left[1])
			alone(t, dir, "app", "app.new")
		})
	}
}

// A link put at the file's name while the new file was flushed is refused, with no IfHolds to see it,
// and stays, as does the file it leads to.
//
// What it costs when this fails: a program that keeps its file behind a link loses the link to a
// replace that said it takes none, and the file it led to goes stale.
func TestReplaceRefusesALinkPutAtTheNameWhileTheNewFileWasFlushed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, fresh, led := filepath.Join(dir, "app"), filepath.Join(dir, "app.new"), filepath.Join(dir, "led")
	put0(t, file, "old")
	put0(t, fresh, "new")
	put0(t, led, "led to")
	reached := false
	err := Replace(file, fresh, stepWith(func(at string) {
		if at == "flushed" {
			reached = true
			if err := errors.Join(os.Remove(file), os.Symlink("led", file)); err != nil {
				t.Error(err)
			}
		}
	}))
	if !reached || err == nil || !strings.Contains(err.Error(), "not a plain file") {
		t.Errorf("Replace, its step reached %v, is %v, and want the link refused as not a plain file", reached, err)
	}
	if to, err := os.Readlink(file); err != nil || to != "led" {
		t.Errorf("the name is a link to %q (%v), and want the link to led", to, err)
	}
	holds(t, led, "led to")
	holds(t, fresh, "new")
	alone(t, dir, "app", "app.new", "led")
}

// another puts a new file that holds body at path, over the one there, by the root's rename, which
// Windows makes over a file that is held open.
func another(t *testing.T, path, body string) {
	t.Helper()
	put0(t, path+".other", body)
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(path)
	if err := errors.Join(root.Rename(name+".other", name), root.Close()); err != nil {
		t.Fatal(err)
	}
}
