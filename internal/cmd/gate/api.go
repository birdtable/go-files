package main

// api builds apigate, go-testkit's API gate, into a folder of its own by go build -o from
// tools/apigate.mod, or takes it from GO_FILES_TOOLS as buildTool says, and runs it in the tree with
// -before-head. apigate holds three things and says each on a line that starts "api: ": that apidiff
// finds darwin, linux and windows alike but for api/systems.txt; that the breaks since the base, the
// newest v* tag that is an ancestor of the head and not the head's own, are api/breaks/<tag>.txt,
// a shallow clone red; and that go doc finds each name api/marks.txt marks, with no doc that says
// Experimental. -before-head keeps a run at a tagged head from taking that tag as its base and
// finding nothing between the tree and itself. Its code is apigate's: 0 green, 1 red, 2 a word it
// does not take.
func (g gate) api(args []string) (code int) {
	set := g.flags("api")
	if set.Parse(args) != nil {
		return 2
	}
	if set.NArg() != 0 {
		g.stderr.printf("api: takes no arguments, and was given %q\n", set.Args())
		return 2
	}
	s, err := newScratch("go-files-api-")
	if err != nil {
		return g.code("api", err)
	}
	defer func() { code = g.ended("api", s, code) }()
	bin, ok := g.buildAPIGate("api", s.dir)
	if !ok {
		return 1
	}
	return g.code("api", g.command(nil, bin, "-before-head").Run())
}
