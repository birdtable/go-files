package lock

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
)

// twoSlots is the counted lock the slot helpers and their rows share: two slots below root, each
// with its note.
func twoSlots(root *os.Root) Slots {
	return Slots{Root: root, Each: []Slot{{"slot-0", "slot-0.holder"}, {"slot-1", "slot-1.holder"}}}
}

// try takes path's lock once and says "won", releasing it, or "held", on its stdout.
func try(path string) error {
	l, err := Take(path, path+".holder")
	if IsHeld(err) {
		fmt.Fprintln(os.Stdout, "held") //nolint:forbidigo // the helper process tells the test what it found on its stdout, the pipe the test reads
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "won") //nolint:forbidigo // as above
	return l.Release()
}

// slotHold waits for one of twoSlots below dir, with no deadline, or with take only tries once,
// and while it holds slot k makes in-<k> there by an exclusive create, which a second holder of
// slot k at once would find made. It notes {"by":"helper"}, says "held <k>" on its stdout, and
// holds the slot until its stdin ends; then it removes in-<k> and lets go.
func slotHold(dir string, take bool) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	slots := twoSlots(root)
	get := func() (*Lock, int, error) { return slots.Wait(context.Background()) }
	if take {
		get = slots.Take
	}
	l, k, err := get()
	if err != nil {
		return err
	}
	in := "in-" + strconv.Itoa(k)
	f, err := root.OpenFile(in, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.Join(fmt.Errorf("a second holder of slot %d: %w", k, err), l.Release())
	}
	if err := l.Note(map[string]string{"by": "helper"}); err != nil {
		return errors.Join(err, f.Close(), l.Release())
	}
	fmt.Fprintln(os.Stdout, "held", k) //nolint:forbidigo // the helper process tells the test it holds a slot on its stdout, the pipe the test reads
	_, err = io.Copy(io.Discard, os.Stdin)
	return errors.Join(err, f.Close(), root.Remove(in), l.Release())
}
