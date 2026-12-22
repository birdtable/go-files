//go:build linux || darwin

package childtest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A run that leaves a diskimages-helper running passes on a hosted runner where the held file has
// the line this run wrote naming it as its disk's helper: the run says it spared it, and it is
// still there. The same run fails, the helper ended, where the line names another helper (a disk
// no line names), where another run wrote it, where the listing says the pid serves no disk (a
// pid another process took) or serves another disk than its line's, where the process is no
// diskimages-helper, and on a developer's Mac. The helper is this test binary copied to the name diskimages-helper, and each
// run is a child of the test, Marked. On Linux and macOS, where a process's mark is read.
//
// What it costs when this fails: a hosted macOS job whose disk storagekitd held fails on the
// image's helper, which the excused hold leaves running, though the hold itself passed; or an
// unexcused helper, or any other process the tests left, passes its package.
func TestAnExcusedDisksHelperIsSparedAndAnyOtherSurvivorFailsTheRun(t *testing.T) {
	t.Parallel()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(t.TempDir(), helperName)
	if err := os.WriteFile(helper, b, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, exe, line string
		hosted, spared  bool
	}{
		{"the helper of a disk this run excused", helper, "excused", true, true},
		{"the helper of a disk no line names", helper, "unrecorded", true, false},
		{"a helper another run's line names", helper, "other-run", true, false},
		{"a pid the listing says serves no disk, reused", helper, "reused", true, false},
		{"a helper the listing says serves another disk", helper, "other-disk", true, false},
		{"a process that is no helper", bin, "excused", true, false},
		{"a developer's Mac", helper, "excused", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			plantHelper(t, c.exe, c.line, c.hosted, c.spared)
		})
	}
}

// plantHelper runs plantHelperArg with exe and line, on a hosted runner where hosted is set, and checks
// that it passed with the process spared and still there, or failed with it ended, as spared says.
func plantHelper(t *testing.T, exe, line string, hosted, spared bool) {
	t.Helper()
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, HeldFile+"=") || strings.HasPrefix(kv, "GITHUB_ACTIONS=")
	})
	env = append(env, HeldFile+"="+filepath.Join(t.TempDir(), "held"))
	if hosted {
		env = append(env, "GITHUB_ACTIONS=true")
	}
	cmd := self(t.Context(), plantHelperArg, exe, line)
	cmd.Env = env
	Mark(t, cmd)
	out, err := cmd.CombinedOutput()
	s := string(out)
	m := regexp.MustCompile(`(?m)^helper=(\d+)$`).FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("the planted run ends %v, and names no helper:\n%s", err, s)
	}
	pid, _ := strconv.Atoi(m[1])
	there := !gone(pid)
	if there {
		t.Cleanup(func() { _ = kill(pid) }) // Mark's own check, next, finds it if it is still there
	}
	var exit *exec.ExitError
	switch {
	case spared && (err != nil || !there || !strings.Contains(s, "pid "+m[1]+" ") || !strings.Contains(s, "spared: "+HeldPrefix)):
		t.Errorf("the planted run ends %v, and says:\n%s\nwant it passed, saying the helper spared, and the helper still there", err, s)
	case !spared && (!errors.As(err, &exit) || exit.ExitCode() != 1 || there || strings.Contains(s, "spared") ||
		!strings.Contains(s, "outlived them, and were ended: pid "+m[1]+" ") || !strings.Contains(s, ", killed")):
		t.Errorf("the planted run ends %v, and says:\n%s\nwant exit 1, the helper named and killed, and nothing spared", err, s)
	}
}

// gone is whether no process carrying a mark, or not read yet, has pid within the check's grace, polled as
// settled polls: a process killed as its parent ended may be there a moment longer, until its new
// parent reaps it. A scan that fails is not gone.
func gone(pid int) bool {
	for end := time.Now().Add(grace); ; {
		seen, err := scan(func(string) bool { return true })
		if err == nil && !slices.Contains(seen.unread, pid) && !slices.ContainsFunc(seen.found, func(p proc) bool { return p.pid == pid }) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		<-time.After(20 * time.Millisecond)
	}
}
