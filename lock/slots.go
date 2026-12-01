package lock

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Slots is a counted lock: as many slots as Each names, each a lock below Root as TakeIn takes
// it, so at most that many holders at once, and a slot whose holder dies, killed or not, is free
// to the next. Take and Wait hold any one slot that is free, trying them in Each's order; Probe
// says of each slot whether it is held, by whom and with what note, and holds none.
//
// It is no queue: a Wait tries the slots again until its context ends, and a slot freed goes to
// whichever try comes first, not to the waiter that came first. An order among waiters is the
// program's to keep on top of it.
type Slots struct {
	Root *os.Root // the folder the slots' lock files and notes are below
	Each []Slot   // the slots, at least one
}

// A Slot is one slot of Slots: its lock file and its note, each a local name below Slots.Root, as
// TakeIn's name and note are. Note is "" for a slot whose holder writes none.
type Slot struct {
	Name, Note string
}

// A Probed is one slot's answer to Slots.Probe: whether it is held, and, where it is, its holder
// and the raw JSON of the holder's Note as Holder reads them from the slot's note.
type Probed struct {
	Held   bool
	Holder Held
	Note   []byte
}

// Take holds the first slot of Each that is free, as TakeIn holds its lock, and is that slot's Lock,
// whose Note and Release are the slot's, and its index in Each. Where every slot is held, it is
// declined with an error that IsHeld and errors.As find each slot's Held in, and no Lock. Any
// other failure of a slot is said as it is, and no later slot is tried.
//
// A Slots with no Root or no slot, two slots whose names clean to one, or a note that cleans to a
// slot's name or another slot's note, each in any case, as a volume that ignores case reads them,
// is refused before any open, matching fs.ErrInvalid: two slots at one file would let two holders
// past the count, and one note shared would let a slot's Release remove another's note. No name
// compare sees two hard links to one file: the names in Each must be distinct files.
func (s Slots) Take() (*Lock, int, error) {
	if err := s.check(); err != nil {
		return nil, -1, err
	}
	return s.round()
}

// Wait holds a slot as Take does, but tries the slots again until ctx ends, and then fails with each
// slot's Held and the context's error, found by errors.Is and errors.As. It always tries once.
// Each round tries every slot afresh, so a waiter on a full Slots of N makes about N opens every 5 ms.
func (s Slots) Wait(ctx context.Context) (*Lock, int, error) {
	if err := s.check(); err != nil {
		return nil, -1, err
	}
	waited := waiter(ctx)
	for {
		l, i, err := s.round()
		if !IsHeld(err) {
			return l, i, err
		}
		if werr := waited(); werr != nil {
			return nil, -1, fmt.Errorf("%w: %w", err, werr)
		}
	}
}

// Probe says of each slot of Each, in its order, whether it is held, by whom and with what note,
// as ProbeIn says it, and holds none: a free slot stays free. A Take that races it may be declined
// for that instant, as Probe says. The first slot whose probe fails ends it with that error.
func (s Slots) Probe() ([]Probed, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	all := make([]Probed, len(s.Each))
	for i, slot := range s.Each {
		h, note, held, err := probeIn(s.Root, slot.Name, slot.Note)
		if err != nil {
			return nil, fmt.Errorf("slot %d: %w", i, err)
		}
		all[i] = Probed{Held: held, Holder: h, Note: note}
	}
	return all, nil
}

// round tries each slot once, in order.
func (s Slots) round() (*Lock, int, error) {
	var held []error
	for i, slot := range s.Each {
		l, err := TakeIn(s.Root, slot.Name, slot.Note)
		switch {
		case err == nil:
			return l, i, nil
		case !IsHeld(err):
			return nil, -1, fmt.Errorf("slot %d: %w", i, err)
		}
		held = append(held, fmt.Errorf("slot %d: %w", i, err))
	}
	return nil, -1, fmt.Errorf("all %d slots are held: %w", len(s.Each), errors.Join(held...))
}

// check refuses, before any open, a Slots whose slots would not count: no root, no slot, or two
// among the slots' names and notes that clean to one in any case.
func (s Slots) check() error {
	if s.Root == nil || len(s.Each) == 0 {
		return fmt.Errorf("lock: slots need a root and at least one slot: %w", fs.ErrInvalid)
	}
	seen := make([]string, 0, 2*len(s.Each))
	for _, slot := range s.Each {
		names := []string{slot.Name}
		if slot.Note != "" {
			names = append(names, slot.Note)
		}
		for _, n := range names {
			if slices.ContainsFunc(seen, func(m string) bool { return strings.EqualFold(m, filepath.Clean(n)) }) {
				return fmt.Errorf("lock: %q is a second slot's name or note: %w", n, fs.ErrInvalid)
			}
			seen = append(seen, filepath.Clean(n))
		}
	}
	return nil
}
