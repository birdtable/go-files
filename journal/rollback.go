package journal

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/write"
)

// Recover rolls back the run left open in the journal, if there is one, on root, as RollBack does,
// and ends it rolled back; with none open it does nothing. It takes the journal's lock, not
// waiting. The caller names the root the run was begun on: the journal does not say which root it
// serves. A Recover that fails leaves the run open, to be tried again.
func (j *Journal) Recover(root *os.Root) error {
	return j.locked(func(b *book) error {
		if r := b.openRun(); r != nil {
			return j.rollBack(r, root)
		}
		return nil
	})
}

// Undo rolls back run id, ended done, on root, as RollBack rolls back an open run: each of its
// files must hold its old bytes or what one of the run's steps left, so a file a later run or
// another hand changed refuses the whole Undo with ErrChanged and nothing is touched. It takes the
// journal's lock, not waiting, and refuses with ErrOpen while a run is open. A run that is not in
// the journal is refused matching fs.ErrNotExist, and one that was rolled back already matching
// fs.ErrInvalid. An Undo that fails leaves the run open, for Recover to finish.
func (j *Journal) Undo(id string, root *os.Root) error {
	return j.locked(func(b *book) error {
		r := b.find(id)
		switch {
		case r == nil:
			return fmt.Errorf("journal: no run %q: %w", id, fs.ErrNotExist)
		case b.openRun() != nil:
			return ErrOpen
		case r.outcome != outcomeDone:
			return fmt.Errorf("journal: run %q was rolled back already: %w", id, fs.ErrInvalid)
		}
		return j.rollBack(r, root)
	})
}

// rollBack is the one roll back, of RollBack, Recover and Undo, read from the journal under the
// lock. First every file of r must hold its old bytes or what one of r's steps left, or nothing is
// touched and it is ErrChanged. Then, newest first, each file that does not hold its old bytes is
// put back from its copy, checked against its kept digest first, with the step journalled before
// it and the file read back after. Then the run is ended rolled back.
func (j *Journal) rollBack(r *run, root *os.Root) error {
	now := make([]sum, len(r.files))
	for i, f := range r.files {
		s, err := digest(root, f.Name)
		if err != nil {
			return err
		}
		if s != f.Before && !slices.Contains(f.sums, s) {
			return fmt.Errorf("journal: %s holds what run %q never wrote: %w", f.Name, r.id, ErrChanged)
		}
		now[i] = s
	}
	for i, f := range slices.Backward(r.files) {
		if now[i] == f.Before {
			continue
		}
		if err := j.putBack(r, f, root, now[i]); err != nil {
			return err
		}
	}
	return j.add(record{Kind: kindEnd, Run: r.id, Outcome: outcomeRolledBack})
}

// putBack puts f back from its copy, on root, where it holds now.
func (j *Journal) putBack(r *run, f *file, root *os.Root, now sum) error {
	copied, _, _, err := readHeld(func() (*os.File, error) {
		return confine.Open(j.dir, filepath.FromSlash(f.Copy), os.O_RDONLY, 0)
	}, true)
	if err == nil && (f.Existed && sha256.Sum256(copied) != f.Before || !f.Existed && len(copied) != 0) {
		err = fmt.Errorf("%w: the copy %s does not hold what its kept record says", ErrJournal, f.Copy)
	}
	if err != nil {
		return err
	}
	if err := j.add(record{Kind: kindStep, Run: r.id, Name: f.Name, Op: opPutBack, After: sumText(f.Before), Shared: f.shared}); err != nil {
		return err
	}
	at("before put-back")
	name := filepath.FromSlash(f.Name)
	switch {
	case !f.Existed:
		err = write.RemoveIn(root, name, now)
	case now == (sum{}):
		err = write.FileIn(root, name, copied, append(putMode(f), write.NoReplace())...)
	default:
		err = write.FileIn(root, name, copied, append(putMode(f), write.IfHolds(now))...)
	}
	if err = changed(err); err != nil {
		return err
	}
	at("after put-back")
	if got, err := digest(root, f.Name); err != nil || got != f.Before {
		return fmt.Errorf("journal: %s does not read back as put back: %w", f.Name, errors.Join(err, ErrChanged))
	}
	return nil
}

// putMode is the mode a file is put back with: on Unix the permission bits kept; on Windows, where
// a file has a list and no mode, write's private list, or Shared where the run's last operation on
// it was Shared.
func putMode(f *file) []write.Option {
	switch {
	case runtime.GOOS != "windows":
		return []write.Option{write.Mode(f.mode)}
	case f.shared:
		return []write.Option{write.Shared()}
	}
	return nil
}
