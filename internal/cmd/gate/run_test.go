package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// failing is a writer that takes no write.
type failing struct{}

// Write fails, writing nothing.
func (failing) Write([]byte) (int, error) { return 0, errors.New("no room") }

// TestItRefusesAStepItDoesNotHave holds the gate to 2, naming its steps, for no step and for a
// step it does not have: a task that misspells its step is red, not a step that ran nothing.
//
// What it costs when this fails: a task with a misspelt step passes having checked nothing.
func TestItRefusesAStepItDoesNotHave(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"lnt"}} {
		var stderr strings.Builder
		if code := run(t.Context(), args, func(string) string { return "" }, &strings.Builder{}, &stderr); code != 2 {
			t.Errorf("gate %q exited %d, want 2", args, code)
		}
		if !strings.Contains(stderr.String(), "changelog, changes, fmt, gragas, history, lint, measure, plants, run, systems, test, tidy, tools") {
			t.Errorf("gate %q said %q, want the steps named", args, stderr.String())
		}
	}
}

// TestAModuleIsReadByTheStepsThatTakeOneAlone holds -C to the one folder with a module of its own and
// to the steps that read one module: anything else is 2, before any step runs.
//
// What it costs when this fails: a task's line says it held the module ordered, and the step read the
// root's packages, or none, and was green.
func TestAModuleIsReadByTheStepsThatTakeOneAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"-C"}, "gate: -C wants ordered"},
		{[]string{"-C", "journal", "tidy"}, "gate: -C wants ordered"},
		{[]string{"-C", "../ordered", "tidy"}, "gate: -C wants ordered"},
		{[]string{"-C", "ordered"}, "changelog, changes, fmt"},
		{[]string{"-C", "ordered", "fmt"}, "the step fmt reads the whole tree"},
		{[]string{"-C", "ordered", "plants"}, "the step plants reads the whole tree"},
		{[]string{"-C", "ordered", "history"}, "the step history reads the whole tree"},
	} {
		var stderr strings.Builder
		if code := run(t.Context(), c.args, func(string) string { return "" }, &strings.Builder{}, &stderr); code != 2 || !strings.Contains(stderr.String(), c.says) {
			t.Errorf("gate %q exited %d saying %q, want 2 saying %q", c.args, code, stderr.String(), c.says)
		}
	}
}

// TestNeitherModuleMayRequireTheOther holds across to red for a module graph with a requirement of
// go-files or of ordered in it, and to green for one with neither.
//
// What it costs when this fails: go-files takes ordered's YAML parser into every program that
// requires it, or a tag of one module waits on a tag of the other.
func TestNeitherModuleMayRequireTheOther(t *testing.T) {
	t.Parallel()
	const own = "github.com/birdtable/go-files github.com/birdtable/go-testkit@v0.3.1\ngithub.com/birdtable/go-files/ordered go.yaml.in/yaml/v3@v3.0.6\n"
	for _, c := range []struct {
		graph string
		code  int
	}{
		{own, 0},
		{own + "github.com/birdtable/go-files github.com/birdtable/go-files/ordered@v0.1.0\n", 1},
		{own + "github.com/birdtable/go-files/ordered github.com/birdtable/go-files@v0.37.0\n", 1},
	} {
		var stderr strings.Builder
		g := gate{ctx: t.Context(), getenv: func(string) string { return "" }, stdout: &stream{w: &strings.Builder{}}, stderr: &stream{w: &stderr}}
		if code := g.across(c.graph); code != c.code || (code != 0) != strings.Contains(stderr.String(), "neither go-files nor its module ordered may require the other") {
			t.Errorf("a graph of\n%swas %d, saying %q, and want %d", c.graph, code, stderr.String(), c.code)
		}
	}
}

// TestNeitherModulesGraphNamesGoProc holds noProc to red, with the line, for a module graph that names
// go-proc however far down, and to green for one that does not.
//
// What it costs when this fails: a module of go-files takes go-proc into every program that requires
// it.
func TestNeitherModulesGraphNamesGoProc(t *testing.T) {
	t.Parallel()
	const own = "github.com/birdtable/go-files/ordered github.com/birdtable/go-testkit@v0.3.1\n"
	const proc = "github.com/birdtable/go-testkit@v0.3.1 github.com/birdtable/go-proc@v0.1.0\n"
	for graph, want := range map[string]int{own: 0, own + proc: 1} {
		var stderr strings.Builder
		g := gate{ctx: t.Context(), getenv: func(string) string { return "" }, stdout: &stream{w: &strings.Builder{}}, stderr: &stream{w: &stderr}}
		if code := g.noProc(graph); code != want || (code != 0) != strings.Contains(stderr.String(), proc) {
			t.Errorf("a graph of\n%swas %d, saying %q, and want %d", graph, code, stderr.String(), want)
		}
	}
}

// TestAVersionIsOfOneModule holds each module to its own tags: which version is the other module's,
// and how each names a tag and a file of its own.
//
// What it costs when this fails: a release of ordered is red on the root's missing notes, or passes
// with none of its own.
func TestAVersionIsOfOneModule(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dir, version string
		others       bool
	}{
		{"", "v0.1.0", false},
		{"", "ordered/v0.1.0", true},
		{"", "ordered/v0.1", false},
		{"", "journal/v0.1.0", false},
		{"", "", false},
		{"ordered", "v0.1.0", true},
		{"ordered", "ordered/v0.1.0", false},
		{"ordered", "", false},
	} {
		if got := (gate{dir: c.dir}).others(c.version); got != c.others {
			t.Errorf("in the module %q, %q is the other's version: %v, want %v", c.dir, c.version, got, c.others)
		}
	}
	if got := (gate{}).tagged("v*") + " " + (gate{}).file("CHANGELOG.md"); got != "v* CHANGELOG.md" {
		t.Errorf("the root's tags and changelog are %s", got)
	}
	if got := (gate{dir: "ordered"}).tagged("v*") + " " + (gate{dir: "ordered"}).file("CHANGELOG.md"); got != "ordered/v* ordered/CHANGELOG.md" {
		t.Errorf("ordered's tags and changelog are %s", got)
	}
}

// TestSystemsRefusesWhatIsNoSystem holds systems to 2 where it is given no system, no program, or
// a system that is not GOOS/GOARCH, before it runs anything.
//
// What it costs when this fails: vet or build, given a list a typo broke, runs for fewer systems,
// or none, and is green.
func TestSystemsRefusesWhatIsNoSystem(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"systems", "--", "go", "vet"},
		{"systems", "linux/amd64", "--"},
		{"systems", "linux/amd64"},
		{"systems", "linux", "--", "go", "vet"},
		{"systems", "linux/", "--", "go", "vet"},
	} {
		var stderr strings.Builder
		if code := run(t.Context(), args, func(string) string { return "" }, &strings.Builder{}, &stderr); code != 2 {
			t.Errorf("gate %q exited %d, want 2; said %q", args, code, stderr.String())
		}
	}
}

// TestAStepThatCouldNotSayWhatItSaidIsRed holds the gate to 1 where a step was done but a write
// to its stream failed: what it says is the run's record.
//
// What it costs when this fails: a step whose stdout is gone passes, its verdict unread.
func TestAStepThatCouldNotSayWhatItSaidIsRed(t *testing.T) {
	t.Parallel()
	var stderr strings.Builder
	g := gate{ctx: t.Context(), getenv: func(string) string { return "" }, stdout: &stream{w: failing{}}, stderr: &stream{w: &stderr}}
	if code := g.verdict(0); code != 0 {
		t.Fatalf("a step that wrote nothing is %d, want 0", code)
	}
	g.stdout.printf("the notes of %s\n", "v0.1.0")
	if code := g.verdict(0); code != 1 {
		t.Errorf("a green step whose stdout took no write is %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "gate: a write failed: no room") {
		t.Errorf("the gate said %q, want the failed write", stderr.String())
	}
	if code := g.verdict(3); code != 3 {
		t.Errorf("a red step whose stdout took no write is %d, want its own 3", code)
	}
}

// TestIsVersionTakesOneTagAlone holds the version check to the shell's grep -x: v, then three
// numbers with no leading zero, the whole value.
//
// What it costs when this fails: a release is tagged with a name Go's module proxy does not read
// as a version, or with a second line pasted in.
func TestIsVersionTakesOneTagAlone(t *testing.T) {
	t.Parallel()
	for v, want := range map[string]bool{
		"v0.1.0": true, "v1.20.3": true, "v10.0.0": true,
		"": false, "0.1.0": false, "v0.1": false, "v0.1.0.1": false, "v01.1.0": false, "v0.1.0-rc1": false,
		"v0.1.0\nv0.2.0": false, "v0..0": false, "V0.1.0": false, "v0.1.0 ": false,
	} {
		if got := isVersion(v); got != want {
			t.Errorf("isVersion(%q) = %t, want %t", v, got, want)
		}
	}
}

// TestFirstDifferenceSaysTheLine holds the changelog's red to the first line where changie merge
// and CHANGELOG.md differ, or to which ends first.
//
// What it costs when this fails: a red changelog says nothing of where, and the reader diffs by hand.
func TestFirstDifferenceSaysTheLine(t *testing.T) {
	t.Parallel()
	if got, want := firstDifference("a\nb\n", "a\nc\n"), "line 2:\n- changie merge: b\n+ CHANGELOG.md:  c\n"; got != want {
		t.Errorf("firstDifference = %q, want %q", got, want)
	}
	if got, want := firstDifference("a\nb\n", "a\nb\nc\n"), "changie merge writes 2 lines, and CHANGELOG.md holds 3\n"; got != want {
		t.Errorf("firstDifference = %q, want %q", got, want)
	}
	if got, want := firstDifference("a\nb\n", "a\nb"), "line 2: the two differ by its newline at the end of the text\n"; got != want {
		t.Errorf("firstDifference = %q, want %q", got, want)
	}
}

// TestEachPlantUnreportedIsNamed holds the plants to their lines: a report that names a plant with
// another row, or on another file, or not at all, leaves that plant named red, and a report that
// names each with its own row leaves none.
//
// What it costs when this fails: a loosened row passes lint, its plant unread.
func TestEachPlantUnreportedIsNamed(t *testing.T) {
	t.Parallel()
	var full strings.Builder
	for _, p := range layerPlants() {
		full.WriteString(p.file + ":3:8: import '" + p.imp + "' is not allowed from list '" + p.list + "' (depguard)\n")
	}
	if missed := layerMissed(full.String()); len(missed) != 0 {
		t.Errorf("a report naming every layer plant left %q", missed)
	}
	report := strings.Replace(full.String(), "from list 'layer-trust'", "from list 'layer-no-row'", 1)
	report = strings.Replace(report, "lock/p_windows.go:", "lock/q_windows.go:", 1)
	want := []string{
		"lint: the plant trust/p.go (" + testkit + ") is not refused by layer-trust",
		"lint: the plant lock/p_windows.go (" + testkit + ") is not refused by layer-lock-windows",
	}
	if missed := layerMissed(report); strings.Join(missed, "\n") != strings.Join(want, "\n") {
		t.Errorf("layerMissed = %q, want %q", missed, want)
	}
	var pipe strings.Builder
	for _, p := range pipePlants()[1:] {
		pipe.WriteString(p.file + ":5:47: use of `os.ReadFile` forbidden because \"register (pipe-by-path): ...\" (forbidigo)\n")
	}
	want = []string{"lint: the plant confine/p.go (os.ReadFile) is not refused by the pipe-by-path row"}
	if missed := pipeMissed(pipe.String()); strings.Join(missed, "\n") != strings.Join(want, "\n") {
		t.Errorf("pipeMissed = %q, want %q", missed, want)
	}
	report = ""
	for i, p := range procPlants() {
		_, at := p.source()
		if i == 0 {
			at-- // the line before the plant's own, which the exclusion holds
		}
		report += fmt.Sprintf("%s:%d:9: use of `windows.LazyDLL.NewProc` forbidden because \"register: no DLL's proc is acquired in any file ...\" (forbidigo)\n", p.file, at)
	}
	want = []string{"lint: the plant internal/winapi/restartmanager_windows.go (procRmShutdown = rstrtmgr.NewProc(\"RmShutdown\")) is not refused by the DLL-proc row"}
	if missed := procMissed(report); strings.Join(missed, "\n") != strings.Join(want, "\n") {
		t.Errorf("procMissed = %q, want %q", missed, want)
	}
}

// TestTheLayerPlantsAreEachAFileOfTheirOwn holds the layer table to one plant per file, and the
// scratch module's go.mod to a require and a replace for each stub.
//
// What it costs when this fails: two plants share a file, one overwrites the other, and its row goes
// unheld.
func TestTheLayerPlantsAreEachAFileOfTheirOwn(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, p := range layerPlants() {
		if seen[p.file] {
			t.Errorf("two layer plants are %s", p.file)
		}
		seen[p.file] = true
	}
	files := layerFiles([]byte("module github.com/birdtable/go-files\n"))
	for _, m := range []string{"go-proc", "go-run"} {
		for _, line := range []string{"require github.com/birdtable/" + m + " v0.0.0", "replace github.com/birdtable/" + m + " => ./stub/" + m} {
			if !strings.Contains(files["go.mod"], line+"\n") {
				t.Errorf("the scratch go.mod holds no %q:\n%s", line, files["go.mod"])
			}
		}
	}
	if len(files) != len(layerPlants())+8 {
		t.Errorf("the layer scratch module has %d files, want the %d plants, lib, go.mod and three of each stub", len(files), len(layerPlants()))
	}
}
