package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// test runs the program after --, hatch tests and its arguments, with cgo on, and keeps what it
// prints on stdout, go test's JSON stream and hatch's verdict last, in a file of build/:
// build/test-<pid>.json, the gate's pid, so two runs never share one. hatch's stderr is the gate's.
// Where the program has no -race, as go-task's RACE is empty where go list -race says Go has no
// race detector for the system, it says so first. On a green it prints the file and removes it. On
// a red it keeps it: internal/cmd/testred reads it for each failed test and each test that started
// and never ended, as at a timeout, each with its output; then the file's last line, hatch's
// verdict, and where the file is kept. Its code is the program's.
//
// cgo is set on the program and not on the task: the race detector needs cgo on Linux and
// Windows, and go-task lets a value the run inherits win over a task's env:, as a tier's members
// inherit the global env's CGO_ENABLED=0.
//
// With -C the program runs in that module's folder, and the file stays in the root's build/.
func (g gate) test(args []string) int {
	set := g.flags("test")
	if set.Parse(args) != nil {
		return 2
	}
	prog, ok := g.program("test", set)
	if !ok {
		return 2
	}
	g.without("test", prog)
	if prog, ok = g.placed("test", prog); !ok {
		return 1
	}
	run, err := testFile()
	if err != nil {
		g.stderr.printf("test: %v\n", err)
		return 1
	}
	code, err := g.toFile(run, prog)
	if err != nil {
		g.stderr.printf("test: %v\n", err)
		return 1
	}
	if code == 0 {
		g.show(run)
		if err := os.Remove(run); err != nil && !errors.Is(err, fs.ErrNotExist) {
			g.stderr.printf("test: %v\n", err)
			return 1
		}
		return 0
	}
	if g.command([]string{"CGO_ENABLED=0"}, "go", "run", "./internal/cmd/testred", run).Run() != nil {
		g.stderr.printf("test: internal/cmd/testred could not read %s\n", run)
	}
	out, err := os.ReadFile(run) //nolint:gosec // G304: the run's own file, build/test-<pid>.json, that testFile names
	if err != nil {
		g.stderr.printf("test: %v\n", err)
	}
	if last := lastLine(out); last != "" {
		g.stdout.printf("%s\n", last)
	}
	g.stderr.printf("test: hatch tests exited %d; go test's json and hatch's verdict are kept in %s\n", code, run)
	return code
}

// without says, under step's name, that the run has no race detector, where argv has no -race.
func (g gate) without(step string, argv []string) {
	if slices.Contains(argv, "-race") {
		return
	}
	out, err := g.output("go", "env", "GOOS", "GOARCH")
	system := strings.Join(strings.Fields(out), "/")
	if err != nil {
		system = fmt.Sprintf("this system (go env: %v)", err)
	}
	g.stdout.printf("%s: without -race: Go has no race detector for %s, as go list -race says\n", step, system)
}

// testFile is the path, in slashes, of the run's file in build/, the folder made where it is not
// there: build/test-<pid>.json.
func testFile() (string, error) {
	dir, err := filepath.Abs("build")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join(dir, fmt.Sprintf("test-%d.json", os.Getpid()))), nil
}

// toFile runs argv with cgo on and its stdout to the file at run, and is its exit code, or an
// error where the file could not be made or closed.
func (g gate) toFile(run string, argv []string) (int, error) {
	f, err := os.Create(run) //nolint:gosec // G304: the run's own file, build/test-<pid>.json, that testFile names
	if err != nil {
		return 0, err
	}
	cmd := g.within([]string{"CGO_ENABLED=1"}, argv...)
	cmd.Stdout = f
	code := g.code("test", cmd.Run())
	if err := f.Close(); err != nil {
		return 0, err
	}
	return code, nil
}

// show prints the file at path to the gate's stdout, saying on its stderr where it cannot.
func (g gate) show(path string) {
	b, err := os.ReadFile(path) //nolint:gosec // G304: the run's own file, build/test-<pid>.json, that testFile names
	if err != nil {
		g.stderr.printf("test: %v\n", err)
		return
	}
	g.stdout.printf("%s", b)
}

// lastLine is b's last line, as tail -n 1 prints it, less its newline.
func lastLine(b []byte) string {
	s := strings.TrimSuffix(string(b), "\n")
	return s[strings.LastIndexByte(s, '\n')+1:]
}
