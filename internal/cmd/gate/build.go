package main

import (
	"errors"
	"io"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the gate starts the programs each task's line hands it, as the task's shell did; the module has no runner
	"path/filepath"
	"strings"
)

// gofmt is red where gofmt -l . lists a file, naming each, or where gofmt fails.
func (g gate) gofmt(_ []string) int {
	out, err := g.output("gofmt", "-l", ".")
	if err != nil {
		return g.code("fmt", err)
	}
	if out = strings.TrimRight(out, "\n"); out != "" {
		g.stdout.printf("gofmt would change:\n%s\n", out)
		return 1
	}
	return 0
}

// systems runs the program after -- once for each system before it (GOOS/GOARCH), all at once,
// each with GOOS and GOARCH set, as vet's eight and build's six run: go-task's for: runs its items
// one after another. It is red where any run fails, once every run has ended.
func (g gate) systems(args []string) int {
	set := g.flags("systems")
	if set.Parse(args) != nil {
		return 2
	}
	var targets, argv []string
	for i, a := range set.Args() {
		if a == "--" {
			targets, argv = set.Args()[:i], set.Args()[i+1:]
			break
		}
	}
	if len(targets) == 0 || len(argv) == 0 {
		g.stderr.printf("gate systems: wants the systems, as linux/amd64, then -- and the program to run for each\n")
		return 2
	}
	cmds := make([]*exec.Cmd, 0, len(targets))
	for _, target := range targets {
		goos, goarch, ok := strings.Cut(target, "/")
		if !ok || goos == "" || goarch == "" {
			g.stderr.printf("gate systems: %q is not a system as GOOS/GOARCH\n", target)
			return 2
		}
		cmds = append(cmds, g.within([]string{"GOOS=" + goos, "GOARCH=" + goarch}, argv...))
	}
	return together(cmds)
}

// tools builds each tool a modfile of tools/ pins, named for the file, with go tool -n, which
// prints where, first with cgo off, as the members run the tools, then on, as test runs hatch and
// its tests run go-task; the first that fails stops the step red.
func (g gate) tools(_ []string) int {
	mods, err := filepath.Glob(filepath.Join("tools", "*.mod"))
	if err != nil {
		return g.code("tools", err)
	}
	for _, cgo := range []string{"0", "1"} {
		for _, mod := range mods {
			tool := strings.TrimSuffix(filepath.Base(mod), ".mod")
			cmd := g.command([]string{"CGO_ENABLED=" + cgo}, "go", "tool", "-modfile="+filepath.ToSlash(mod), "-n", tool)
			cmd.Stdout = io.Discard
			if err := cmd.Run(); err != nil {
				return g.code("tools", err)
			}
		}
	}
	return 0
}

// measure builds internal/cmd/measure by go run, which caches the program it links, and gives it
// no word, so it does nothing: it exits 2 and says it takes one word, and go run then exits 1. The
// step is green on that line, from a run that exited, alone, so a build that fails still fails
// warm, its output said.
func (g gate) measure(_ []string) int {
	var out strings.Builder
	cmd := g.command(nil, "go", "run", "./internal/cmd/measure")
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if _, exited := errors.AsType[*exec.ExitError](err); exited && strings.Contains(out.String(), "measure takes one word") {
		return 0
	}
	g.stdout.printf("%s", out.String())
	if err != nil {
		return g.code("measure", err)
	}
	g.stderr.printf("measure: internal/cmd/measure, given no word, exited 0\n")
	return 1
}

// golangciLint is the package golangci-lint is built from, by tools/golangci-lint.mod.
const golangciLint = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"

// apigatePkg is the package the API gate is built from, by tools/apigate.mod: go-testkit's
// cmd/apigate, which itself builds apidiff from tools/apidiff.mod by go build -o.
const apigatePkg = "github.com/birdtable/go-testkit/cmd/apigate"

// buildLinter is the path of golangci-lint for this system, built into the folder dir by go
// build -o, or taken from GO_FILES_TOOLS as buildTool says.
func (g gate) buildLinter(step, dir string) (string, bool) {
	return g.buildTool(step, dir, "golangci-lint", func(bin string) error {
		return g.command([]string{"GOOS=", "GOARCH="}, "go", "build", "-modfile=tools/golangci-lint.mod", "-o", bin, golangciLint).Run()
	})
}

// buildAPIGate is the path of apigate for this system, built into the folder dir by go build -o,
// or taken from GO_FILES_TOOLS as buildTool says. cgo is off, as apigate builds apidiff.
func (g gate) buildAPIGate(step, dir string) (string, bool) {
	return g.buildTool(step, dir, "apigate", func(bin string) error {
		return g.command([]string{"GOOS=", "GOARCH=", "CGO_ENABLED=0"}, "go", "build", "-modfile=tools/apigate.mod", "-o", bin, apigatePkg).Run()
	})
}

// buildTool is the path of the tool name for this system (with GOEXE), built into the folder dir
// by build, which a caller makes a go build -o of the tool's tools/*.mod, or taken from the folder
// GO_FILES_TOOLS names where that holds one, and then built by nobody here. go tool, with -n or
// without, names the program it keeps in the build cache, in a folder of its own that holds the one
// file. Two go commands that link it at once on a cold cache both make that folder, and the one
// whose make fails goes on and names the folder before the other has written the file in it: "DO
// NOT USE - invalid binary cache entry". Two clones' lint, or lint and lint-here, share that cache.
// go build -o keeps no program in the cache, only packages, whose writes at once are safe. GOOS and
// GOARCH are left out of the build, so a run for another system still starts here.
//
// CI builds tools into GO_FILES_TOOLS once, from their tools/*.mod, before the steps that run them:
// ci-checks.sh golangci-lint and apigate, and release-prepare.sh apigate alone, as no job it prepares
// runs lint. So a cold build of the linter, which on a three-core macOS runner under the release
// tier's other members took lint past its 10 m timeout, is not timed as lint (go-files' run
// 46765442913). With GO_FILES_TOOLS unset, as on a contributor's machine and in CI's release whole,
// or naming no such tool, the step builds its own. Whoever sets GO_FILES_TOOLS vouches that what it
// holds was built from this tree's tools/*.mod.
func (g gate) buildTool(step, dir, tool string, build func(bin string) error) (string, bool) {
	exe, err := g.output("go", "env", "GOEXE")
	if err != nil {
		g.code(step, err)
		return "", false
	}
	name := tool + strings.TrimSpace(exe)
	if tools := g.getenv("GO_FILES_TOOLS"); tools != "" {
		// The path is GO_FILES_TOOLS as given, then /, then the name, and not cleaned by
		// filepath.Join: the line says the very path CI set.
		bin := tools + "/" + name
		if info, err := os.Stat(bin); err == nil && info.Mode().IsRegular() {
			g.stdout.printf("%s: %s is %s, built before the tier\n", step, tool, bin)
			return bin, true
		}
	}
	bin := filepath.Join(dir, name)
	if err := build(bin); err != nil {
		g.code(step, err)
		return "", false
	}
	return bin, true
}

// lintFrom is the commit lint measures from, by --new-from-rev: lint reports only what it finds on
// lines changed since, and an older line is held when it changes. go-files took gragas
// v0.1.0-rc.2's golangci-lint preset at 38d06d7580dd16c88efe6bef2319f3b0ffc6e6d2, where its first
// run over the tree found 1,178 findings. Every line main took after it was linted under the
// preset as it landed, but nowait.Read's identification-only open (go-files#146), whose 14
// findings were fixed in a later pull request. lintFrom is main at that pull request's base, so it
// holds at most the 1,178 and no other. It is a flag, not a key of .golangci.yml,
// since the plants step copies that file into a module with no history to diff.
const lintFrom = "86c01a35cf9ae9d43f451c2eaac990686326114b"

// lint builds golangci-lint into a folder of its own and runs it with .golangci.yml for each GOOS
// args names, all at once, each linting the files that system builds: --allow-parallel-runners
// lets the runs, and another clone's, share the linter's cache instead of refusing. With no GOOS
// it runs once, for this system (lint-here). It is red where any run fails. With -C it lints that
// module, under the same .golangci.yml, which golangci-lint finds in the folder above.
func (g gate) lint(args []string) (code int) {
	set := g.flags("lint")
	if set.Parse(args) != nil {
		return 2
	}
	s, err := newScratch("go-files-lint-")
	if err != nil {
		return g.code("lint", err)
	}
	defer func() { code = g.ended("lint", s, code) }()
	bin, ok := g.buildLinter("lint", s.dir)
	if !ok {
		return 1
	}
	if set.NArg() == 0 {
		return g.code("lint", g.within(nil, bin, "run", "--new-from-rev="+lintFrom, "./...").Run())
	}
	cmds := make([]*exec.Cmd, 0, set.NArg())
	for _, goos := range set.Args() {
		cmds = append(cmds, g.within([]string{"GOOS=" + goos}, bin, "run", "--allow-parallel-runners", "--new-from-rev="+lintFrom, "./..."))
	}
	return together(cmds)
}
