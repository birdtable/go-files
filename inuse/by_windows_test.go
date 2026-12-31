package inuse_test

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/internal/childtest"
	"github.com/birdtable/go-files/inuse"
)

// kiln is a new file of the test's, in a folder of its own.
func kiln(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kiln.txt")
	if err := os.WriteFile(path, []byte("kiln"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// program is a copy of this test binary, in a folder of its own.
func program(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "potter.exe")
	if err := os.WriteFile(path, b, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// helper runs exe, this test binary or a copy of it, as a helper that holds the file held, or none
// where it is "", and answers its process ID once it does. It ends with the test.
func helper(t *testing.T, exe, held string) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), exe, helperArg, held) //nolint:gosec // this test binary again, with the test's own arguments
	childtest.Mark(t, cmd)
	cmd.Stderr = os.Stderr //nolint:forbidigo // the helper says why it failed on the test's own stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Wait() // the test's context has ended, and may have ended it first
	})
	if line, err := bufio.NewReader(out).ReadString('\n'); line != "ready\n" || err != nil {
		t.Fatalf("the helper said %q, %v, want ready", line, err)
	}
	return cmd.Process.Pid
}

// holder is helper of this test binary itself.
func holder(t *testing.T, held string) int {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return helper(t, exe, held)
}

// asked is By's programs for path, logged, and fails t where it cannot ask.
func asked(t *testing.T, path string) []inuse.Program {
	t.Helper()
	programs, err := inuse.By(path)
	t.Logf("native: By(%s) = %#v, %v", path, programs, err)
	if err != nil {
		t.Fatal(err)
	}
	return programs
}

// named fails t unless programs holds the process pid, with a name.
func named(t *testing.T, programs []inuse.Program, pid int) {
	t.Helper()
	for _, p := range programs {
		if p.PID == pid {
			if p.Name == "" {
				t.Errorf("process %d has no name", pid)
			}
			return
		}
	}
	t.Errorf("process %d is not among %#v", pid, programs)
}

// refused fails t unless By refuses path with no programs, ErrCannotAsk and want.
func refused(t *testing.T, path string, want error) {
	t.Helper()
	programs, err := inuse.By(path)
	t.Logf("native: By(%s) = %#v, %v", path, programs, err)
	if programs != nil || !errors.Is(err, inuse.ErrCannotAsk) || !errors.Is(err, want) {
		t.Errorf("By(%s) = %#v, %v, want none, ErrCannotAsk and %v", path, programs, err, want)
	}
}

// What it costs when this fails: a person told that a file cannot be removed is not told which
// program to close.
func TestOnWindowsAProgramThatHoldsTheFileIsNamed(t *testing.T) {
	t.Parallel()
	path := kiln(t)
	pid := holder(t, path)
	named(t, asked(t, path), pid)
}

// What it costs when this fails: an update that cannot replace a running program does not say that
// it runs.
func TestOnWindowsARunningProgramIsNamedForItsOwnFile(t *testing.T) {
	t.Parallel()
	exe := program(t)
	pid := helper(t, exe, "")
	named(t, asked(t, exe), pid)
}

// A file has one use under all its names: a program that holds it, or runs from it, by another
// hard link is named for this one.
//
// What it costs when this fails: a file that shares its data with another program's is said to be
// used by nobody while that program holds it, where a person looks last.
func TestOnWindowsAUseByAnotherHardLinkIsNamed(t *testing.T) {
	t.Parallel()
	for _, use := range []struct {
		name, path string
		start      func(other string) int
	}{
		{"held", kiln(t), func(other string) int { return holder(t, other) }},
		{"run", program(t), func(other string) int { return helper(t, other, "") }},
	} {
		other := filepath.Join(filepath.Dir(use.path), "other.exe")
		if err := os.Link(use.path, other); err != nil {
			t.Fatal(err)
		}
		pid := use.start(other)
		t.Logf("%s by its other name, by process %d", use.name, pid)
		named(t, asked(t, use.path), pid)
	}
}

// What it costs when this fails: a program that forgot to close the file itself is told that nobody
// uses it.
func TestOnWindowsTheAskingProgramIsNamedToo(t *testing.T) {
	t.Parallel()
	path := kiln(t)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	named(t, asked(t, path), os.Getpid())
}

// What it costs when this fails: a program that holds nothing is blamed, or a caller cannot tell
// "nobody" from "could not ask".
func TestOnWindowsAFileNobodyHoldsNamesNobody(t *testing.T) {
	t.Parallel()
	if programs := asked(t, kiln(t)); programs == nil || len(programs) != 0 {
		t.Errorf("a file nobody holds: %#v, want an empty list", programs)
	}
}

// A program of another account is named too: services.exe, which Windows itself runs, for its own
// file, asked with no right a plain account has not.
//
// What it costs when this fails: the doc promises a service's name for a file it holds, and the
// caller is told that nobody does.
func TestOnWindowsAProgramOfAnotherAccountIsNamed(t *testing.T) {
	t.Parallel()
	programs := asked(t, filepath.Join(os.Getenv("SystemRoot"), "System32", "services.exe"))
	if len(programs) == 0 || programs[0].PID == os.Getpid() || programs[0].Name == "" {
		t.Errorf("services.exe is used by %#v, want the system's own process, named", programs)
	}
}

// A question about something else than a file is never answered, and a file that is gone is told
// from the rest by fs.ErrNotExist.
//
// What it costs when this fails: "nobody" is said of a folder, a link or a file that is not there,
// and a caller believes it.
func TestOnWindowsAQuestionAboutNoFileIsRefused(t *testing.T) {
	t.Parallel()
	path := kiln(t)
	dir := filepath.Dir(path)
	link, folderLink := filepath.Join(dir, "link"), filepath.Join(dir, "folder")
	for name, target := range map[string]string{link: path, folderLink: t.TempDir()} {
		if err := os.Symlink(target, name); err != nil {
			t.Fatal(err)
		}
	}
	volume := filepath.VolumeName(dir)
	for _, p := range []string{
		"", "kiln.txt", `.\kiln.txt`, volume + "kiln.txt", path[len(volume):], // not full
		dir, dir + `\`, volume + `\`, dir + `\.`, dir + `\..`, // a folder
		link, folderLink,
		filepath.Join(dir, "kiln.*"), filepath.Join(dir, "kil?.txt"), filepath.Join(dir, "kiln<"), // a wildcard
		filepath.Join(dir, "NUL"), path + ":stream",
		`\\.\pipe\kiln`, `\\?\pipe\kiln`, `\\.\` + path, `\\localhost\pipe\kiln`, `\\127.0.0.1\IPC$\kiln`,
	} {
		refused(t, p, fs.ErrInvalid)
	}
	refused(t, filepath.Join(dir, "gone"), fs.ErrNotExist)
	refused(t, filepath.Join(dir, "gone", "kiln.txt"), fs.ErrNotExist)
}

// A file on a host that is not there cannot be asked about, and is not said to be gone. The name
// ends in .invalid, which no host may have.
//
// What it costs when this fails: a caller told fs.ErrNotExist takes a file for removed that is still
// on its server.
func TestOnWindowsAHostThatIsNotReachedIsNoMissingFile(t *testing.T) {
	t.Parallel()
	programs, err := inuse.By(`\\kiln.invalid\share\kiln.txt`)
	t.Logf("native: By of a file on no host = %#v, %v", programs, err)
	if programs != nil || !errors.Is(err, inuse.ErrCannotAsk) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("By of a file on no host = %#v, %v, want none, ErrCannotAsk and not fs.ErrNotExist", programs, err)
	}
}

// A path longer than Restart Manager takes is refused, and not told as a file nobody uses.
//
// What it costs when this fails: "nobody" is said of a file that is held, by how deep it lies.
func TestOnWindowsAPathLongerThanTheSystemTakesCannotBeAsked(t *testing.T) {
	t.Parallel()
	deep := filepath.Join(t.TempDir(), strings.Repeat("clay", 30), strings.Repeat("glaze", 30))
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	long := filepath.Join(deep, "kiln.txt")
	if err := os.WriteFile(long, []byte("kiln"), 0o600); err != nil {
		t.Fatal(err)
	}
	holder(t, long)
	refused(t, long, inuse.ErrCannotAsk)
}

// For a file on a share the system lists only the programs that reached it by the share. One that
// did is named, and a list with nobody on it is no answer, as a program that holds the file by its
// local name is not there.
//
// What it costs when this fails: "nobody" is said of a file on a share that a program holds.
func TestOnWindowsNobodyNamedOnAShareIsNoAnswer(t *testing.T) {
	t.Parallel()
	share := func(path string) string {
		volume := filepath.VolumeName(path)
		return `\\localhost\` + strings.Replace(volume, ":", "$", 1) + path[len(volume):]
	}
	local, remote := kiln(t), kiln(t)
	holder(t, local)
	refused(t, share(local), inuse.ErrCannotAsk)
	refused(t, share(kiln(t)), inuse.ErrCannotAsk)
	pid := holder(t, share(remote))
	named(t, asked(t, share(remote)), pid)
}

// Each way to write a full path to a file that is held names its holder: with slashes, with a step
// up, in the \\?\ form, and in upper case.
//
// What it costs when this fails: "nobody" is said of a file that is held, by how its path was
// written.
func TestOnWindowsEachSpellingOfAHeldFilesPathNamesItsHolder(t *testing.T) {
	t.Parallel()
	path := kiln(t)
	pid := holder(t, path)
	dir, name := filepath.Split(path)
	for _, p := range []string{filepath.ToSlash(path), dir + `gone\..\` + name, `\\?\` + path, strings.ToUpper(path)} {
		t.Run(p, func(t *testing.T) {
			t.Parallel()
			named(t, asked(t, p), pid)
		})
	}
}

// How long one call takes, printed for the doc and held to nothing.
//
// What it costs when this fails: the doc's word on when to ask rests on no measure.
func TestOnWindowsHowLongOneCallTakes(t *testing.T) { //nolint:paralleltest // serial: another test's asks would count in the time it prints
	path := kiln(t)
	pid := holder(t, path)
	for i := range 5 {
		start := time.Now()
		programs, err := inuse.By(path)
		t.Logf("native: call %d took %v", i+1, time.Since(start))
		if err != nil {
			t.Fatal(err)
		}
		named(t, programs, pid)
	}
}
