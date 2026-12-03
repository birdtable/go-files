package secondconsumer_test

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/journal"
	"github.com/birdtable/go-files/trust"
)

// The watcher's own values for a change of firing: its run ids, what it records of each, and the
// four files a change of firing touches beneath its state folder.
const (
	firingRun   = "firing-0042"
	nextProfile = "profiles/cone-6.ramp"
	lastProfile = "profiles/cone-5.ramp"
	journalDir  = "firing-journal"
)

// firing is what the watcher records of a change of firing, as a run's extra.
type firing struct {
	Kiln  string `json:"kiln"`
	Cone  int    `json:"cone"`
	ByWho string `json:"by"`
}

// A change of firing moves the watcher to its next profile as one: the settings rewritten
// keeping their group-readable mode, the log appended to, the last profile removed and the next
// one written. Called off, it is taken back from the journal's record by its run id, found by
// what the watcher recorded with it, and then forgotten.
//
// What it costs when this fails: the watcher is left with the settings of one firing and the
// profile of another, or cannot take a firing back once it was said done, or a value of its own,
// its run ids, its names or what it records with a run, is one journal decides.
func TestTheWatchersChangeOfFiringIsMadeAndTakenBackAsOne(t *testing.T) {
	t.Parallel()
	top, err := os.OpenRoot(t.TempDir())
	must(t, err)
	defer top.Close()
	state, err := confine.MkdirPrivate(top, "state")
	must(t, err)
	defer state.Close()
	dir, err := confine.MkdirPrivate(top, journalDir)
	must(t, err)
	defer dir.Close()
	must(t, state.Mkdir("profiles", 0o700))
	old := map[string]string{settingsName: "cone = 5\n", logName: "fired cone 5\n", lastProfile: "ramp 100/h to 1186\n"}
	for name, body := range old {
		must(t, state.WriteFile(name, []byte(body), 0o600))
	}
	if modes {
		must(t, state.Chmod(settingsName, settingsMode))
	}

	j, err := journal.Open(dir, trust.Who{})
	must(t, err)
	extra, err := json.Marshal(firing{Kiln: "east", Cone: 6, ByWho: "night shift"})
	must(t, err)
	c, err := j.Begin(firingRun, state, extra)
	must(t, err)
	must(t, errors.Join(
		c.Replace(settingsName, []byte("cone = 6\n"), journal.KeepMode(), journal.IfHolds(sha256.Sum256([]byte(old[settingsName])))),
		c.Append(logName, []byte("fired cone 6\n")),
		c.Remove(lastProfile),
		c.Replace(nextProfile, []byte("ramp 80/h to 1222\n")),
	))
	must(t, c.Done())
	if modes {
		st, err := state.Stat(settingsName)
		must(t, err)
		if st.Mode().Perm() != settingsMode {
			t.Errorf("the settings were rewritten with mode %v, and want theirs, %v", st.Mode().Perm(), os.FileMode(settingsMode))
		}
	}

	runs, err := j.Runs()
	must(t, err)
	var called string
	for _, r := range runs {
		var f firing
		if json.Unmarshal(r.Extra, &f) == nil && f.Kiln == "east" && f.Cone == 6 && r.Outcome == "done" {
			called = r.ID
		}
	}
	if called != firingRun {
		t.Fatalf("the watcher found the firing as %q in %+v, and want its own id, %q", called, runs, firingRun)
	}
	must(t, j.Undo(called, state))
	for name, body := range old {
		if b, err := state.ReadFile(name); err != nil || string(b) != body {
			t.Errorf("%s holds %q (%v) after the firing was called off, and want %q", name, b, err, body)
		}
	}
	if _, err := state.Stat(nextProfile); err == nil {
		t.Errorf("the next profile is still there after the firing was called off")
	}
	must(t, j.Forget(called))
	if runs, err := j.Runs(); err != nil || len(runs) != 0 {
		t.Errorf("the journal holds %+v, %v after the firing was forgotten", runs, err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
