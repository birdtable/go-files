// Package update reads a small JSON file, changes it and writes it back, under a lock, so two
// processes that change one file each see what the other wrote, and neither change is lost.
//
// Built on lock.Wait, nowait.Read and write.File, which keep runs apart, read a file without
// waiting on a pipe, and replace a file whole. It adds the one call that holds the lock over the
// read, the change and the write. The program configures the path, the change, how long JSON waits
// for the lock, by its context, and the write's options. The lock file's name, <path>.lock, the
// note's, <path>.holder, and the JSON's indent of two spaces are fixed.
// It imports the standard library, lock, nowait and write.
package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path/filepath"

	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/nowait"
	"github.com/birdtable/go-files/write"
)

// ErrTorn is JSON's refusal of a file that is not one JSON value a T holds: empty, cut short, not
// JSON, null, a value T cannot hold, as an array for a struct, or with more than white space after
// its value. Nothing is written over it.
var ErrTorn = errors.New("not one JSON value")

// JSON reads the JSON file at path into a T, hands it to change, and writes it back through
// write.File when change says it changed it, all while it holds the lock at <path>.lock, taken by
// lock.Wait with its note path <path>.holder. It answers whether it wrote.
//
// A missing file is T's zero value, and change returning true makes it; it is the one file that
// is. A file that is there and is not one JSON value a T holds, an empty file and one that holds
// null among them, is refused with ErrTorn and the path named, and change is not called. The file
// is read by nowait.Read, so a pipe at path is refused at once, never waited on. A link at path is
// followed by the read, a dangling one reading as a missing file, and the write replaces the link
// itself with a regular file, as write.File does. It is decoded by encoding/json with unknown fields allowed: a field T does not
// hold is dropped at the next write, so a program that must keep a newer program's fields keeps
// them in T. The write is json.MarshalIndent with two spaces and a trailing newline, handed to
// write.File with opts, and made only when change answers true and no error; an error from change
// is answered as it is, and nothing is written. A panic in change lets the lock go and goes on up,
// and nothing is written.
//
// JSON waits for another holder of the lock until ctx ends, and then fails as lock.Wait does, with
// lock.Held and ctx's error. JSON writes no note: a second process is told "another process holds
// the lock". Taking and letting go of the lock remove a file at <path>.holder, as lock.Wait and
// Release remove whatever is at their note path, a link there as the link, so a program that takes
// the lock itself, with a note at that path, is named to the next. The lock file stays after the
// lock is let go, as lock leaves it. A relative path is
// made absolute first, and the lock, the note and the errors name the absolute path.
func JSON[T any](ctx context.Context, path string, change func(*T) (changed bool, err error), opts ...write.Option) (wrote bool, err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return false, err
	}
	l, err := lock.Wait(ctx, path+".lock", path+".holder")
	if err != nil {
		return false, err
	}
	defer func() {
		if r := recover(); r != nil {
			panic(r) // red: a panic keeps the lock
		}
		err = errors.Join(err, l.Release())
	}()
	var v T
	if err := read(path, &v); err != nil && !errors.Is(err, ErrTorn) { // red: a torn file is the zero value
		return false, err
	}
	_, _ = change(&v) // red: written whatever change answers
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if err := write.File(path, append(b, '\n')); err != nil { // red: the options are dropped
		return false, err
	}
	return true, nil
}

// read decodes the file at path into v, and leaves v as it is where no file is there.
func read(path string, v any) error {
	b, err := nowait.Read(path, math.MaxInt64)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.Trim(b, " \t\r\n"), []byte("null")) {
		return fmt.Errorf("%s: null: %w", path, ErrTorn)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	err = d.Decode(v)
	if errors.Is(err, io.EOF) { // nothing but white space; a value cut short is io.ErrUnexpectedEOF
		return fmt.Errorf("%s: empty: %w", path, ErrTorn)
	}
	if err != nil {
		return fmt.Errorf("%s: %w: %w", path, ErrTorn, err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: more after its value: %w", path, ErrTorn)
	}
	return nil
}
