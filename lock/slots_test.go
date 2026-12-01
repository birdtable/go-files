package lock

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the helpers this row lets go one at a time are this test binary again
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Five processes wait for a slot of two, each holding its slot until the test lets it go: the test
// lets the first holder go only once two hold and a Take of its own is declined, so it sees no
// instant with more than two holders, and no slot with two (each holder makes in-<slot> by an
// exclusive create); all five hold in turn and finish.
//
// What it costs when this fails: a machine that caps its heavy runs at two runs a third beside
// them, or a waiter is shut out for good.
func TestFiveHelpersShareTwoSlotsNeverMoreThanTwoAtOnceAndAllFinish(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	slots := twoSlots(openRoot(t, dir))
	type said struct {
		helper int
		line   string
		err    error
	}
	arrived := make(chan said, 5)
	cmds, ins := make([]*exec.Cmd, 5), make([]io.WriteCloser, 5)
	for i := range 5 {
		cmd, in, out, _ := startHelper(t, "slotwait", dir)
		cmds[i], ins[i] = cmd, in
		go func() {
			line, err := out.ReadString('\n')
			arrived <- said{i, line, err}
		}()
	}
	holders := map[int]string{} // helper to the slot it said it holds
	var order []int
	for came := 0; came < 5; {
		s := <-arrived
		came++
		if s.err != nil || (s.line != "held 0\n" && s.line != "held 1\n") {
			t.Fatalf("helper %d said %q, %v, and want the slot it holds", s.helper, s.line, s.err)
		}
		for h, slot := range holders {
			if slot == s.line {
				t.Errorf("helpers %d and %d both say %q", h, s.helper, s.line)
			}
		}
		holders[s.helper], order = s.line, append(order, s.helper)
		if len(holders) > 2 {
			t.Fatalf("%d holders at once: %v", len(holders), holders)
		}
		for len(holders) == 2 || came == 5 && len(holders) > 0 {
			if len(holders) == 2 {
				if l, _, err := slots.Take(); !IsHeld(err) {
					t.Errorf("a Take while two helpers hold: %v, and want Held", err)
					_ = l.Release()
				}
			}
			first := order[0]
			order = order[1:]
			if err := ins[first].Close(); err != nil {
				t.Fatal(err)
			}
			if err := cmds[first].Wait(); err != nil {
				t.Fatalf("helper %d: %v, %s", first, err, cmds[first].Stderr)
			}
			delete(holders, first)
		}
	}
	for _, in := range []string{"in-0", "in-1"} {
		if _, err := os.Lstat(filepath.Join(dir, in)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s outlived its holder: %v", in, err)
		}
	}
}

// A slot whose holder is killed (SIGKILL, TerminateProcess) is free to the next Wait, which takes
// it, while every other slot is held: a dead holder never keeps its slot.
//
// What it costs when this fails: each crashed run takes a slot away from the machine for good,
// until a person removes a file.
func TestAKilledHoldersSlotIsTakenByTheNextWait(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd, _, line := started(t, "slothold", dir)
	if line != "held 0\n" {
		t.Fatalf("the helper said %q, and want it holding slot 0", line)
	}
	slots := twoSlots(openRoot(t, dir))
	one, k, err := slots.Take()
	if err != nil || k != 1 {
		t.Fatalf("Take beside the helper: slot %d, %v, and want slot 1", k, err)
	}
	t.Cleanup(func() { _ = one.Release() }) // slot 1's own lock: Windows removes no file a handle holds open
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()                       // it was killed, so it fails
	l, k, err := slots.Wait(t.Context()) // with no deadline: Windows drops a dead process's lock a moment after it ends
	if err != nil || k != 0 {
		t.Fatalf("Wait after the holder of slot 0 was killed: slot %d, %v, and want slot 0", k, err)
	}
	if err := l.Release(); err != nil {
		t.Error(err)
	}
}

// Probe lists each slot in order: one another process holds, with its holder and the raw JSON of
// its note, and one free, whose lock file it does not make. It holds no slot: the free one is the
// next Take's, and a probe then lists that holder, with no note where it wrote none.
//
// What it costs when this fails: a status command cannot say who holds a slot, or takes a free
// slot from the run about to start.
func TestSlotsProbeListsEachHolderWithItsNoteAndTakesNoSlot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd, _, line := started(t, "slothold", dir)
	if line != "held 0\n" {
		t.Fatalf("the helper said %q, and want it holding slot 0", line)
	}
	slots := twoSlots(openRoot(t, dir))
	all, err := slots.Probe()
	if err != nil || len(all) != 2 {
		t.Fatalf("Probe: %v, %v", all, err)
	}
	if !all[0].Held || all[0].Holder.By != cmd.Process.Pid || string(all[0].Note) != `{"by":"helper"}` {
		t.Errorf("slot 0: %#v, and want the helper %d and its note", all[0], cmd.Process.Pid)
	}
	if all[1].Held || all[1].Holder != (Held{}) || all[1].Note != nil {
		t.Errorf("slot 1: %#v, and want it free", all[1])
	}
	if _, err := os.Lstat(filepath.Join(dir, "slot-1")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Probe made the free slot's lock file: %v", err)
	}
	l, k, err := slots.Take()
	if err != nil || k != 1 {
		t.Fatalf("Take after the probe: slot %d, %v, and want slot 1", k, err)
	}
	t.Cleanup(func() { _ = l.Release() })
	all, err = slots.Probe()
	if err != nil || len(all) != 2 || !all[1].Held || all[1].Holder != (Held{}) || all[1].Note != nil {
		t.Errorf("Probe after the Take: %#v, %v, and want slot 1 held, with no note", all, err)
	}
}

// With every slot held, Take is declined at once and Wait at its deadline, each with every slot's
// Held and no Lock, and Wait with the context's error too.
//
// What it costs when this fails: a run told the machine is full cannot tell a full machine from a
// broken lock, or waits past its deadline.
func TestEverySlotHeldDeclinesTakeAndWaitToItsDeadline(t *testing.T) {
	t.Parallel()
	slots := twoSlots(openRoot(t, t.TempDir()))
	for want := range 2 {
		l, k, err := slots.Take()
		if err != nil || k != want {
			t.Fatalf("Take %d: slot %d, %v", want, k, err)
		}
		t.Cleanup(func() { _ = l.Release() })
	}
	l, k, err := slots.Take()
	if l != nil || k != -1 || !IsHeld(err) || !strings.Contains(err.Error(), "slot 0") || !strings.Contains(err.Error(), "slot 1") {
		t.Errorf("Take of a full Slots: %v, %d, %v, and want each slot's Held", l, k, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	l, k, err = slots.Wait(ctx)
	if l != nil || k != -1 || !IsHeld(err) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Wait on a full Slots: %v, %d, %v, and want Held and the deadline", l, k, err)
	}
}

// A Slots that would not count is refused by Take, Wait and Probe before any open, matching
// fs.ErrInvalid, and nothing is made: no root, no slot, two slots at one name, a note at a slot's
// name, two slots sharing a note, and a note at another slot's name in another case.
//
// What it costs when this fails: two holders take one file as two slots and run past the count,
// or one slot's Release removes another holder's note.
func TestASlotsThatWouldNotCountIsRefusedBeforeAnyOpen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := openRoot(t, dir)
	for _, s := range []Slots{
		{Each: []Slot{{"a", ""}}},
		{Root: root},
		{Root: root, Each: []Slot{{"a", ""}, {"./a", ""}}},
		{Root: root, Each: []Slot{{"a", "a"}}},
		{Root: root, Each: []Slot{{"a", "b"}, {"b", ""}}},
		{Root: root, Each: []Slot{{"a", "n"}, {"b", "n"}}},
		{Root: root, Each: []Slot{{"a", ""}, {"b", "A"}}}, // one file where case is ignored: b's Take would remove a's lock file
	} {
		if l, k, err := s.Take(); l != nil || k != -1 || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Take of %+v: %v, %d, %v, and want fs.ErrInvalid", s.Each, l, k, err)
			_ = l.Release() // a slot taken in error, let go so the Wait that follows is its own
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second) // a refusal comes before any try; a Wait let through ends
		l, k, err := s.Wait(ctx)
		cancel()
		if l != nil || k != -1 || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Wait of %+v: %v, %d, %v, and want fs.ErrInvalid", s.Each, l, k, err)
			_ = l.Release()
		}
		if all, err := s.Probe(); all != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Probe of %+v: %v, %v, and want fs.ErrInvalid", s.Each, all, err)
		}
	}
	if names, err := os.ReadDir(dir); err != nil || len(names) != 0 {
		t.Errorf("the folder after the refusals holds %v, %v, and want nothing", names, err)
	}
}
