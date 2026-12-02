package main

import (
	"path/filepath"
	"strings"
)

// tidy is red where go.mod and go.sum, or a tool's modfile, are not what go mod tidy leaves, and
// where the module graph names no go-testkit or names go-proc.
//
// tools/hatch.mod names a module of its own, which requires the published go-files. Tidied over
// the tree, it must resolve each package the tree imports from that release, so a package the tree
// adds is red until a release holds it. It is tidied alone, as the go.mod of an empty folder, and
// holds hatch's own closure.
//
// go.mod requires testkit for the tests, and nothing it requires, however far down, is go-proc,
// out of which testkit was moved. depguard's code rows refuse testkit to every package's code.
func (g gate) tidy(_ []string) int {
	if err := g.command(nil, "go", "mod", "tidy", "-diff").Run(); err != nil {
		return g.code("tidy", err)
	}
	mods, err := filepath.Glob(filepath.Join("tools", "*.mod"))
	if err != nil {
		return g.code("tidy", err)
	}
	for _, mod := range mods {
		if filepath.Base(mod) == "hatch.mod" {
			continue
		}
		if err := g.command(nil, "go", "mod", "tidy", "-modfile="+filepath.ToSlash(mod), "-diff").Run(); err != nil {
			return g.code("tidy", err)
		}
	}
	if code := g.tidyHatch(); code != 0 {
		return code
	}
	graph, err := g.output("go", "mod", "graph")
	if err != nil {
		return g.code("tidy", err)
	}
	if !strings.Contains(graph, " github.com/birdtable/go-testkit@") {
		g.stderr.printf("tidy: go mod graph names no requirement of github.com/birdtable/go-testkit, which the tests import\n")
		return 1
	}
	if strings.Contains(graph, "github.com/birdtable/go-proc") {
		g.stderr.printf("tidy: go mod graph names go-proc:\n")
		for line := range strings.Lines(graph) {
			if strings.Contains(line, "go-proc") {
				g.stderr.printf("%s", line)
			}
		}
		return 1
	}
	return 0
}

// tidyHatch tidies tools/hatch.mod and tools/hatch.sum alone, as the go.mod and go.sum of a
// scratch folder of their own.
func (g gate) tidyHatch() (code int) {
	hatch, err := readTree("tools/hatch.mod", "tools/hatch.sum")
	if err != nil {
		return g.code("tidy", err)
	}
	s, err := newScratch("go-files-tidy-")
	if err != nil {
		return g.code("tidy", err)
	}
	defer func() { code = g.ended("tidy", s, code) }()
	for i, name := range []string{"go.mod", "go.sum"} {
		if err := s.put(name, string(hatch[i])); err != nil {
			return g.code("tidy", err)
		}
	}
	if err := g.command(nil, "go", "-C", s.dir, "mod", "tidy", "-diff").Run(); err != nil {
		g.stderr.printf("tidy: tools/hatch.mod, tidied alone, is not tidy\n")
		return 1
	}
	return 0
}
