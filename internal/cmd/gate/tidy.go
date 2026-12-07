package main

import (
	"path/filepath"
	"strings"
)

// tidiedAlone is whether the tool's modfile base names a module of its own, which requires the
// published go-files: hatch's and gragas's, each a program that imports go-files. Tidied over the
// tree, such a modfile must resolve each package the tree imports from that release, so a package
// the tree adds is red until a release holds it. Each is tidied alone, as the go.mod of an empty
// folder, and holds its own program's closure.
func tidiedAlone(base string) bool {
	return base == "hatch.mod" || base == "gragas.mod"
}

// tidy is red where go.mod and go.sum, or a tool's modfile, are not what go mod tidy leaves, and
// where the module graph names no go-testkit or names go-proc. A modfile tidiedAlone answers for is
// tidied alone (tidyAloneMod).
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
	var alone []string
	for _, mod := range mods {
		if base := filepath.Base(mod); tidiedAlone(base) {
			alone = append(alone, base)
			continue
		}
		if err := g.command(nil, "go", "mod", "tidy", "-modfile="+filepath.ToSlash(mod), "-diff").Run(); err != nil {
			return g.code("tidy", err)
		}
	}
	for _, base := range alone {
		if code := g.tidyAloneMod(base); code != 0 {
			return code
		}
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

// tidyAloneMod tidies tools/<base> and its .sum alone, as the go.mod and go.sum of a scratch
// folder of their own.
func (g gate) tidyAloneMod(base string) (code int) {
	mod := "tools/" + base
	files, err := readTree(mod, strings.TrimSuffix(mod, ".mod")+".sum")
	if err != nil {
		return g.code("tidy", err)
	}
	s, err := newScratch("go-files-tidy-")
	if err != nil {
		return g.code("tidy", err)
	}
	defer func() { code = g.ended("tidy", s, code) }()
	for i, name := range []string{"go.mod", "go.sum"} {
		if err := s.put(name, string(files[i])); err != nil {
			return g.code("tidy", err)
		}
	}
	if err := g.command(nil, "go", "-C", s.dir, "mod", "tidy", "-diff").Run(); err != nil {
		g.stderr.printf("tidy: %s, tidied alone, is not tidy\n", mod)
		return 1
	}
	return 0
}
