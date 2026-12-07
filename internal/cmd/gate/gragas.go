package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// gragasPkg is the package gragas is built from, by tools/gragas.mod.
const gragasPkg = "github.com/birdtable/gragas/cmd/gragas"

// buildGragas is the path of gragas for this system, built into the folder dir by go build -o, or
// taken from GO_FILES_TOOLS as buildTool says. tools/gragas.mod names a module of its own, as
// tools/hatch.mod does: gragas imports go-files, and is built against the release it requires.
func (g gate) buildGragas(step, dir string) (string, bool) {
	return g.buildTool(step, dir, "gragas", func(bin string) error {
		return g.command([]string{"GOOS=", "GOARCH="}, "go", "build", "-modfile=tools/gragas.mod", "-o", bin, gragasPkg).Run()
	})
}

// gragasState is the file gragas fetch writes in the project, which the step removes where it was
// not there before the step ran.
const gragasState = ".gragas/state.yaml"

// gragas holds the tree to the rulebook .gragas/pin.yaml names: gragas fetch --apply, then gragas
// check, each in the tree, with a settings file, a state folder and a cache folder of the step's
// own, so nothing of the account's gragas is read or written. The settings name git, which the
// fetch reads the release through, and golangci-lint at the version tools/golangci-lint.mod pins,
// for this tree's root alone: gragas check asks that linter for its linters, and a pinned find
// passes over a program at or below the root, so the linter is the one buildLinter gives, in the
// step's folder or GO_FILES_TOOLS, never one in the tree. check ends done with its findings listed,
// and red only where it is not ready: no --fail-on, since adopting the pin measures before it fixes.
// The state and cache folders follow XDG on every system gragas runs this step on, which is Linux,
// in CI's checks job.
func (g gate) gragas(args []string) (code int) {
	if g.flags("gragas").Parse(args) != nil {
		return 2
	}
	s, err := newScratch("go-files-gragas-")
	if err != nil {
		return g.code("gragas", err)
	}
	defer func() { code = g.ended("gragas", s, code) }()
	bin, ok := g.buildGragas("gragas", s.dir)
	if !ok {
		return 1
	}
	linter, ok := g.buildLinter("gragas", s.dir)
	if !ok {
		return 1
	}
	env, err := g.gragasRun(s, linter)
	if err != nil {
		return g.code("gragas", err)
	}
	if _, err := os.Lstat(gragasState); errors.Is(err, os.ErrNotExist) {
		defer func() {
			if err := os.Remove(gragasState); err != nil && !errors.Is(err, os.ErrNotExist) && code == 0 {
				code = g.code("gragas", err)
			}
		}()
	}
	if code := g.code("gragas", g.command(env, bin, "fetch", "--apply").Run()); code != 0 {
		return code
	}
	return g.code("gragas", g.command(env, bin, "check").Run())
}

// gragasRun writes the settings file and makes the state and cache folders in s, and is the
// environment that names them to gragas.
// gragasRun writes the settings file and makes the state and cache folders in s, and is the
// environment that names them to gragas.
func (g gate) gragasRun(s *scratch, linter string) ([]string, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("the tree's root: %w", err)
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return nil, fmt.Errorf("the tree's root, its links followed: %w", err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("git, which the settings name: %w", err)
	}
	if git, err = filepath.Abs(git); err != nil {
		return nil, fmt.Errorf("git's absolute path: %w", err)
	}
	version, err := g.output("go", "list", "-modfile=tools/golangci-lint.mod", "-m", "-f", "{{.Version}}", "github.com/golangci/golangci-lint/v2")
	if err != nil {
		return nil, err
	}
	tool := "golangci-lint@" + strings.TrimPrefix(strings.TrimSpace(version), "v")
	settings := "version: 1\n" +
		"programs:\n  git: " + strconv.Quote(git) + "\n" +
		"tool-paths:\n  " + strconv.Quote(root) + ":\n    " + strconv.Quote(tool) + ": " + strconv.Quote(linter) + "\n"
	if err := s.put("settings.yaml", settings); err != nil {
		return nil, err
	}
	for _, dir := range []string{"state", "cache"} {
		if err := s.root.Mkdir(dir, 0o700); err != nil {
			return nil, fmt.Errorf("gragas's %s folder: %w", dir, err)
		}
	}
	g.stdout.printf("gragas: %s is %s, for %s\n", tool, linter, root)
	return []string{
		"GRAGAS_CONFIG=" + filepath.Join(s.dir, "settings.yaml"),
		"XDG_STATE_HOME=" + filepath.Join(s.dir, "state"),
		"XDG_CACHE_HOME=" + filepath.Join(s.dir, "cache"),
	}, nil
}
