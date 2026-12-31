package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the gate starts the programs each task's line hands it (go, gofmt, git, golangci-lint, changie), as the task's shell did; the module has no runner
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// gate is one run of a step: the context and environment it runs under, and where it writes.
type gate struct {
	ctx    context.Context
	getenv func(string) string
	stdout *stream
	stderr *stream
	// dir is the folder, below the tree's root, of the module a step reads, from -C, or empty for
	// the root's own.
	dir string
}

// ordered is the one folder of the tree that holds a module of its own, with its own tags,
// ordered/v0.1.0 and on, changelog and api/, which -C may name.
const ordered = "ordered"

// run runs the step args names with the rest of args, and is its exit code. A step that is green
// but could not write all it said, to stdout or stderr, is red: what it said is the step's record.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	g := gate{ctx: ctx, getenv: getenv, stdout: &stream{w: stdout}, stderr: &stream{w: stderr}}
	return g.verdict(g.step(args))
}

// verdict is code, or 1, saying so where it still can, where code is 0 and a write to the gate's
// stdout or stderr failed.
func (g gate) verdict(code int) int {
	if err := errors.Join(g.stdout.failed(), g.stderr.failed()); err != nil && code == 0 {
		g.stderr.printf("gate: a write failed: %v\n", err)
		return 1
	}
	return code
}

// step runs the step args names with the rest of args, in the module -C names where args starts
// with it. -C is refused for a folder that is no module of its own and for a step that reads the
// whole tree, so no line says it read a module and read another.
func (g gate) step(args []string) int {
	inModule := len(args) > 0 && args[0] == "-C"
	if inModule {
		if len(args) < 2 || args[1] != ordered {
			g.stderr.printf("gate: -C wants %s, the one folder with a module of its own, and was given %q\n", ordered, args[1:])
			return 2
		}
		g.dir, args = args[1], args[2:]
	}
	steps := g.steps()
	names := strings.Join(slices.Sorted(maps.Keys(steps)), ", ")
	if len(args) == 0 {
		g.stderr.printf("gate: wants a step, one of %s\n", names)
		return 2
	}
	step, ok := steps[args[0]]
	if !ok {
		g.stderr.printf("gate: no step %q, and wants one of %s\n", args[0], names)
		return 2
	}
	if inModule && !slices.Contains([]string{"api", "changelog", "changes", "lint", "run", "systems", "test", "tidy"}, args[0]) {
		g.stderr.printf("gate: the step %s reads the whole tree, and takes no -C\n", args[0])
		return 2
	}
	return step(args[1:])
}

// steps is each step by its name.
func (g gate) steps() map[string]func([]string) int {
	return map[string]func([]string) int{
		"fmt":       g.gofmt,
		"systems":   g.systems,
		"tools":     g.tools,
		"measure":   g.measure,
		"lint":      g.lint,
		"plants":    g.plants,
		"tidy":      g.tidy,
		"history":   g.history,
		"run":       g.runs,
		"changelog": g.changelog,
		"changes":   g.changes,
		"test":      g.test,
		"api":       g.api,
		"gragas":    g.gragas,
	}
}

// flags is a flag set for step that writes its usage to the gate's stderr.
func (g gate) flags(step string) *flag.FlagSet {
	set := flag.NewFlagSet(step, flag.ContinueOnError)
	set.SetOutput(g.stderr)
	return set
}

// command is the program argv names, under the gate's context, its output the gate's own, and its
// environment the gate's with env added after, so a variable env names is env's.
func (g gate) command(env []string, argv ...string) *exec.Cmd {
	cmd := exec.CommandContext(g.ctx, argv[0], argv[1:]...) //nolint:gosec // G204: the program and words a task's line spells out in Taskfile.yml, or the gate's own; no shell reads them
	cmd.Stdout, cmd.Stderr = g.stdout, g.stderr
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	return cmd
}

// within is command, started in the folder of the module the step reads.
func (g gate) within(env []string, argv ...string) *exec.Cmd { //nolint:forbidigo // cli.process.1: command's own type; the module has no runner, and the gate starts the programs a task's line names
	cmd := g.command(nil, argv...)
	cmd.Dir = g.dir
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	return cmd
}

// placed is argv as it runs in the module's folder. At the root it is argv. In a folder below it, go
// tool -modfile=tools/<tool>.mod <tool> finds no tools/, so go tool -n, at the root, builds the tool
// and says where it is, and placed starts it from there. It is false, the failure said under step's
// name, where the tool did not build.
func (g gate) placed(step string, argv []string) ([]string, bool) {
	if g.dir == "" || len(argv) < 4 || argv[0] != "go" || argv[1] != "tool" || !strings.HasPrefix(argv[2], "-modfile=") {
		return argv, true
	}
	bin, err := g.output("go", "tool", argv[2], "-n", argv[3])
	if err != nil {
		g.code(step, err)
		return nil, false
	}
	return append([]string{strings.TrimSpace(bin)}, argv[4:]...), true
}

// runs runs the program after -- in the module's folder.
func (g gate) runs(args []string) int {
	set := g.flags("run")
	if set.Parse(args) != nil {
		return 2
	}
	argv, ok := g.program("run", set)
	if !ok {
		return 2
	}
	if argv, ok = g.placed("run", argv); !ok {
		return 1
	}
	return g.code("run", g.within(nil, argv...).Run())
}

// output is what the program argv names writes to its stdout, its stderr the gate's own.
func (g gate) output(argv ...string) (string, error) {
	var out bytes.Buffer
	cmd := g.command(nil, argv...)
	cmd.Stdout = &out
	err := cmd.Run()
	return out.String(), err
}

// quiet runs the program argv names with its stdout and stderr discarded, and is its error.
func (g gate) quiet(argv ...string) error {
	cmd := g.command(nil, argv...)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	return cmd.Run()
}

// together runs each of cmds at once, and is red, once every one has ended, where any failed.
func together(cmds []*exec.Cmd) int {
	failed := make([]bool, len(cmds))
	var wait sync.WaitGroup
	for i, cmd := range cmds {
		wait.Go(func() { failed[i] = cmd.Run() != nil })
	}
	wait.Wait()
	if slices.Contains(failed, true) {
		return 1
	}
	return 0
}

// code is the exit code err stands for: 0 for none, the program's own where it ran and exited
// non-zero, and 1, saying why under step's name, where it could not start or was ended by a
// signal.
func (g gate) code(step string, err error) int {
	if err == nil {
		return 0
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() > 0 {
		return exit.ExitCode()
	}
	g.stderr.printf("%s: %v\n", step, err)
	return 1
}

// program is the program and its arguments given after the flags, or a line to stderr and false
// where none is.
func (g gate) program(step string, set *flag.FlagSet) ([]string, bool) {
	if set.NArg() == 0 {
		g.stderr.printf("gate %s: wants the program to run after --\n", step)
		return nil, false
	}
	return set.Args(), true
}

// stream is w, written by one writer at a time, which keeps the first write that failed, so a
// step's runs at once share it and a step that could not say all it said is not green.
type stream struct {
	mu  sync.Mutex
	w   io.Writer
	err error
}

// Write writes p to w, keeping the error of the first write that fails.
func (s *stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.w.Write(p)
	if err != nil && s.err == nil {
		s.err = err
	}
	return n, err
}

// printf writes the text format and a make, as fmt.Fprintf does; a write that fails is kept, and
// the gate's run reads it.
func (s *stream) printf(format string, a ...any) {
	if _, err := fmt.Fprintf(s, format, a...); err != nil {
		return // Write kept it
	}
}

// failed is the first write that failed, or nil.
func (s *stream) failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// scratch is a folder os.MkdirTemp made in the account's temporary folder, held as a root, so a
// file written there by a name stays inside it.
type scratch struct {
	dir  string
	root *os.Root
}

// newScratch makes a scratch folder named for pattern.
func newScratch(pattern string) (*scratch, error) {
	dir, err := os.MkdirTemp("", pattern)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	return &scratch{dir: dir, root: root}, nil
}

// put writes body to the file name (slash-separated) names in the scratch folder, making its
// folders.
func (s *scratch) put(name, body string) error {
	name = filepath.FromSlash(name)
	if err := s.root.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		return err
	}
	return s.root.WriteFile(name, []byte(body), 0o600)
}

// ended closes the scratch folder's root and removes the folder, and is code, or 1, saying why
// under step's name, where code was 0 and the folder stays.
func (g gate) ended(step string, s *scratch, code int) int {
	if err := errors.Join(s.root.Close(), os.RemoveAll(s.dir)); err != nil {
		g.stderr.printf("%s: %v\n", step, err)
		if code == 0 {
			return 1
		}
	}
	return code
}

// readTree is the files names names (slash-separated), in the current folder, the tree's root,
// each read through a root, so no name leads out of the tree.
func readTree(names ...string) ([][]byte, error) {
	here, err := os.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	bodies := make([][]byte, 0, len(names))
	for _, name := range names {
		b, err := here.ReadFile(filepath.FromSlash(name))
		if err != nil {
			return nil, errors.Join(err, here.Close())
		}
		bodies = append(bodies, b)
	}
	return bodies, here.Close()
}
