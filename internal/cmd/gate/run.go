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
}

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

// step runs the step args names with the rest of args.
func (g gate) step(args []string) int {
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
		"changelog": g.changelog,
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
