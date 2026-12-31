package main

import (
	"errors"
	"fmt"
	"maps"
	"os/exec" //nolint:depguard // cli.process.1: the gate starts golangci-lint on its plants, as the task's shell did; the module has no runner
	"path/filepath"
	"strings"
)

// The module path the test plants import from, and testkit, which the code plants import.
const (
	module  = "github.com/birdtable/go-files"
	testkit = "github.com/birdtable/go-testkit"
)

// layerPlant is one plant of a layer row: a file of a scratch module, its package clause, what it
// imports, and the depguard list the report must name for it.
type layerPlant struct{ file, pkg, imp, list string }

// layerPlants hold the layer rows of .golangci.yml. A code plant imports testkit, which no
// package's code may; a test plant imports lib, which stands for any package of the module no row
// allows. The module-cycle row's plants import go-proc and go-run, each a stub module the scratch
// module requires by a replace, so the plants load with no network.
func layerPlants() []layerPlant {
	lib := module + "/lib"
	return []layerPlant{
		{"trust/p.go", "trust", testkit, "layer-trust"},
		{"trust/p_test.go", "trust", lib, "layer-trust-tests"},
		{"confine/p.go", "confine", testkit, "layer-confine"},
		{"confine/p_windows.go", "confine", testkit, "layer-confine-windows"},
		{"confine/p_test.go", "confine", lib, "layer-confine-tests"},
		{"write/p.go", "write", testkit, "layer-write"},
		{"write/p_windows.go", "write", testkit, "layer-write-windows"},
		{"write/p_test.go", "write", lib, "layer-write-tests"},
		{"treesum/p.go", "treesum", testkit, "layer-treesum"},
		{"treesum/p_test.go", "treesum", lib, "layer-treesum-tests"},
		{"journal/p.go", "journal", testkit, "layer-journal"},
		{"journal/p_test.go", "journal", lib, "layer-journal-tests"},
		{"scratch/p.go", "scratch", testkit, "layer-scratch"},
		{"scratch/p_windows.go", "scratch", testkit, "layer-scratch-windows"},
		{"scratch/p_test.go", "scratch", lib, "layer-scratch-tests"},
		{"nowait/p.go", "nowait", testkit, "layer-nowait"},
		{"nowait/p_windows.go", "nowait", testkit, "layer-nowait-windows"},
		{"nowait/p_test.go", "nowait", lib, "layer-nowait-tests"},
		{"portable/p.go", "portable", testkit, "layer-portable"},
		{"portable/p_test.go", "portable", lib, "layer-portable-tests"},
		{"splice/p.go", "splice", testkit, "layer-splice"},
		{"splice/p_test.go", "splice", lib, "layer-splice-tests"},
		{"jsonmerge/p.go", "jsonmerge", testkit, "layer-jsonmerge"},
		{"jsonmerge/p_test.go", "jsonmerge", lib, "layer-jsonmerge-tests"},
		{"jsonl/p.go", "jsonl", testkit, "layer-jsonl"},
		{"jsonl/p_test.go", "jsonl", lib, "layer-jsonl-tests"},
		{"canon/p.go", "canon", testkit, "layer-canon"},
		{"canon/p_test.go", "canon", lib, "layer-canon-tests"},
		{"ordered/p.go", "ordered", testkit, "layer-ordered"},
		{"ordered/p_test.go", "ordered", lib, "layer-ordered-tests"},
		{"clone/p.go", "clone", testkit, "layer-clone"},
		{"clone/p_test.go", "clone", lib, "layer-clone-tests"},
		{"fileprint/p.go", "fileprint", testkit, "layer-fileprint"},
		{"fileprint/p_windows.go", "fileprint", testkit, "layer-fileprint-windows"},
		{"fileprint/p_test.go", "fileprint", lib, "layer-fileprint-tests"},
		{"keep/p.go", "keep", testkit, "layer-keep"},
		{"keep/p_test.go", "keep", lib, "layer-keep-tests"},
		{"fileid/p.go", "fileid", testkit, "layer-fileid"},
		{"fileid/p_test.go", "fileid", lib, "layer-fileid-tests"},
		{"inuse/p.go", "inuse", testkit, "layer-inuse"},
		{"inuse/p_windows.go", "inuse", testkit, "layer-inuse-windows"},
		{"inuse/p_test.go", "inuse", lib, "layer-inuse-tests"},
		{"lock/p.go", "lock", testkit, "layer-lock"},
		{"lock/p_windows.go", "lock", testkit, "layer-lock-windows"},
		{"lock/p_test.go", "lock", lib, "layer-lock-tests"},
		{"appdirs/p.go", "appdirs", testkit, "layer-appdirs"},
		{"appdirs/p_windows.go", "appdirs", testkit, "layer-appdirs-windows"},
		{"appdirs/p_test.go", "appdirs", lib, "layer-appdirs-tests"},
		{"trust/trusttest/p.go", "trusttest", testkit, "layer-trusttest"},
		{"trust/trusttest/p_test.go", "trusttest", lib, "layer-trusttest-tests"},
		{"filestest/p.go", "filestest", testkit, "layer-filestest"},
		{"filestest/p_test.go", "filestest", lib, "layer-filestest-tests"},
		{"internal/loghold/p.go", "loghold", testkit, "layer-loghold"},
		{"internal/loghold/p_windows.go", "loghold", testkit, "layer-loghold-windows"},
		{"internal/loghold/p_test.go", "loghold", lib, "layer-loghold-tests"},
		{"internal/copyhook/p.go", "copyhook", testkit, "layer-copyhook"},
		{"internal/copyhook/p_test.go", "copyhook", lib, "layer-copyhook"},
		{"internal/fileid/p.go", "fileid", testkit, "layer-internal"},
		{"internal/fileid/p_test.go", "fileid", lib, "layer-internal"},
		{"internal/cmd/measure/p.go", "measure", testkit, "layer-internal"},
		{"internal/cmd/gate/p.go", "main", testkit, "layer-internal"},
		{"internal/winapi/p.go", "winapi", testkit, "layer-winapi"},
		{"internal/winapi/p_test.go", "winapi", lib, "layer-winapi-tests"},
		{"internal/procfs/p.go", "procfs", testkit, "layer-procfs"},
		{"internal/procfs/p_test.go", "procfs", lib, "layer-procfs"},
		{"internal/testtoken/p.go", "testtoken", lib, "layer-testtoken"},
		{"internal/imagetest/p.go", "imagetest", lib, "layer-imagetest"},
		{"internal/childtest/p.go", "childtest", lib, "layer-childtest"},
		{"internal/rerun/p.go", "rerun", testkit, "layer-rerun"},
		{"internal/rerun/p_test.go", "rerun", lib, "layer-rerun-tests"},
		{"internal/fusetest/p.go", "fusetest", testkit, "layer-fusetest"},
		{"internal/fusetest/p_test.go", "fusetest", lib, "layer-fusetest-tests"},
		{"internal/secondconsumer/p_test.go", "secondconsumer", lib, "layer-second-consumer"},
		{"p_test.go", "gofiles_test", lib, "layer-no-row"},
		{"gate/p.go", "gate", "golang.org/x/sys/cpu", "layer-no-row"},
		{"lock/build/p.go", "build", "golang.org/x/sys/cpu", "layer-no-row"},
		{"internal/other/p_test.go", "other", lib, "layer-no-row"},
		{"trust/cycle.go", "trust", "github.com/birdtable/go-proc/gitrun", "module-cycle"},
		{"confine/cycle_test.go", "confine", "github.com/birdtable/go-run", "module-cycle"},
		{"cycle_test.go", "gofiles_test", "github.com/birdtable/go-proc", "module-cycle"},
		{"internal/imagetest/cycle.go", "imagetest", "github.com/birdtable/go-run", "module-cycle"},
	}
}

// pipePlant is one plant of the pipe-by-path row: a file Windows builds, with no suffix or with one
// Go reads no system in (_unix, _passwd, _other), its package clause, and the plant's function.
type pipePlant struct{ file, pkg, fn string }

// pipePlants hold the pipe-by-path row: each calls os.ReadFile, and forbidigo's report for windows
// must name each with the row. An exclusion by such a suffix, or the row dropped, leaves a plant
// unreported.
func pipePlants() []pipePlant {
	return []pipePlant{
		{"confine/p.go", "confine", "Plain"},
		{"confine/p_unix.go", "confine", "Unix"},
		{"appdirs/p_passwd.go", "appdirs", "Passwd"},
		{"trust/p_unix.go", "trust", "Unix"},
		{"trust/p_other.go", "trust", "Other"},
		{"lock/p.go", "lock", "Plain"},
		{"lock/p_unix.go", "lock", "Unix"},
		{"write/p.go", "write", "Plain"},
		{"write/p_unix.go", "write", "Unix"},
		{"fileprint/p.go", "fileprint", "Plain"},
		{"fileprint/p_unix.go", "fileprint", "Unix"},
		{"keep/p.go", "keep", "Plain"},
		{"keep/p_unix.go", "keep", "Unix"},
	}
}

// procPlant is one plant of the DLL-proc row: its file, its package clause, a line its var block starts
// with, "" for none, and the line the report must name.
type procPlant struct{ file, pkg, with, line string }

// procPlants hold the exclusion of Restart Manager's lines from the DLL-proc row to its one file and
// its five lines: a proc more in that file, one of the lines in another file of its folder, and one
// in a file of its name in another folder, or in a folder of its name further down.
func procPlants() []procPlant {
	const load = `rstrtmgr = windows.NewLazySystemDLL("rstrtmgr.dll")`
	return []procPlant{
		{"internal/winapi/restartmanager_windows.go", "winapi", load, `procRmShutdown = rstrtmgr.NewProc("RmShutdown")`},
		{"internal/winapi/p_windows.go", "winapi", "", `procRmGetList = rstrtmgr.NewProc("RmGetList")`},
		{"inuse/restartmanager_windows.go", "inuse", "", load},
		{"lib/internal/winapi/restartmanager_windows.go", "winapi", "", load},
	}
}

// source is the plant's file, and the number of the line the report must name.
func (p procPlant) source() (body string, at int) {
	head := "package " + p.pkg + "\n\n"
	if strings.Contains(p.with+p.line, "windows.") {
		head += "import \"golang.org/x/sys/windows\"\n\n"
	}
	head += "var (\n"
	if p.with != "" {
		head += "\t" + p.with + "\n"
	}
	return head + "\t" + p.line + "\n)\n", strings.Count(head, "\n") + 1
}

// plants holds the layer rows, the pipe-by-path row and the DLL-proc row's exclusion of Restart
// Manager's lines in .golangci.yml by plants. For each, a
// scratch module beside the linter, a copy of go.mod, go.sum and .golangci.yml, has one file for
// each plant, and the linter's report, for windows, the one system that builds every plant, the
// _windows.go ones among them, must name each plant with its row. A row loosened, dropped or
// matching no file leaves its plant unreported, and the step is red, naming each such plant and
// printing the report. The report says a path with the system's separator, read as /.
func (g gate) plants(_ []string) (code int) {
	s, err := newScratch("go-files-plants-")
	if err != nil {
		return g.code("lint", err)
	}
	defer func() { code = g.ended("lint", s, code) }()
	bin, ok := g.buildLinter("lint", s.dir)
	if !ok {
		return 1
	}
	tree, err := readTree("go.mod", "go.sum", ".golangci.yml")
	if err != nil {
		return g.code("lint", err)
	}
	layers, pipe, procs := layerFiles(tree[0]), pipeFiles(), procFiles()
	for _, run := range []struct {
		work, linter string
		files        map[string]string
		missed       func(string) []string
	}{
		{"layers", "depguard", layers, layerMissed},
		{"pipe", "forbidigo", pipe, pipeMissed},
		{"procs", "forbidigo", procs, procMissed},
	} {
		files := map[string]string{"go.mod": string(tree[0]), "go.sum": string(tree[1]), ".golangci.yml": string(tree[2])}
		maps.Copy(files, run.files)
		report, err := g.plantRun(s, bin, run.work, run.linter, files)
		if err != nil {
			return g.code("lint", err)
		}
		if missed := run.missed(report); len(missed) > 0 {
			g.stderr.printf("%s\n%s", strings.Join(missed, "\n"), report)
			code = 1
		}
	}
	return code
}

// plantRun writes files, by their slash-separated names, into the folder work of the scratch
// folder s, and runs the linter bin there for windows with linter alone enabled, every issue
// reported. Its report is given with each \ read as /; the linter exits 1 on what it reports, and
// the plants decide, so only a linter that did not run is an error.
func (g gate) plantRun(s *scratch, bin, work, linter string, files map[string]string) (string, error) {
	for name, body := range files {
		if err := s.put(work+"/"+name, body); err != nil {
			return "", err
		}
	}
	var out strings.Builder
	cmd := g.command([]string{"GOOS=windows"}, bin, "run", "--allow-parallel-runners", "--default", "none", "--enable", linter, "--max-issues-per-linter", "0", "--max-same-issues", "0", "./...")
	cmd.Dir = filepath.Join(s.dir, work)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if _, exited := errors.AsType[*exec.ExitError](err); !exited {
			return "", err
		}
	}
	return strings.ReplaceAll(out.String(), `\`, "/"), nil
}

// layerFiles is the layer plants, by name, with lib, the stand-in for any package of the module,
// the go-proc and go-run stubs the module-cycle plants import, and go.mod, mod, requiring each
// stub by a replace.
func layerFiles(mod []byte) map[string]string {
	files := map[string]string{"lib/stub.go": "package lib\n"}
	var req strings.Builder
	req.Write(mod)
	for _, m := range []string{"go-proc", "go-run"} {
		stub := "stub/" + m
		files[stub+"/go.mod"] = fmt.Sprintf("module github.com/birdtable/%s\n\ngo 1.27.4\n", m)
		files[stub+"/stub.go"] = "package stub\n"
		files[stub+"/gitrun/stub.go"] = "package gitrun\n"
		fmt.Fprintf(&req, "\nrequire github.com/birdtable/%s v0.0.0\n\nreplace github.com/birdtable/%s => ./stub/%s\n", m, m, m)
	}
	files["go.mod"] = req.String()
	for _, p := range layerPlants() {
		files[p.file] = fmt.Sprintf("package %s\n\nimport _ %q\n", p.pkg, p.imp)
	}
	return files
}

// pipeFiles is the pipe-by-path plants, by name.
func pipeFiles() map[string]string {
	files := map[string]string{}
	for _, p := range pipePlants() {
		files[p.file] = fmt.Sprintf("package %s\n\nimport \"os\"\n\n// %s reads a file by name.\nfunc %s() ([]byte, error) { return os.ReadFile(\"p\") }\n", p.pkg, p.fn, p.fn)
	}
	return files
}

// procFiles is the DLL-proc plants, by name.
func procFiles() map[string]string {
	files := map[string]string{}
	for _, p := range procPlants() {
		files[p.file], _ = p.source()
	}
	return files
}

// layerMissed is a line for each layer plant report does not name with its list.
func layerMissed(report string) []string {
	var missed []string
	for _, p := range layerPlants() {
		if !reported(report, p.file, "from list '"+p.list+"'") {
			missed = append(missed, fmt.Sprintf("lint: the plant %s (%s) is not refused by %s", p.file, p.imp, p.list))
		}
	}
	return missed
}

// pipeMissed is a line for each pipe-by-path plant report does not name with the row.
func pipeMissed(report string) []string {
	var missed []string
	for _, p := range pipePlants() {
		if !reported(report, p.file, "register (pipe-by-path):") {
			missed = append(missed, fmt.Sprintf("lint: the plant %s (os.ReadFile) is not refused by the pipe-by-path row", p.file))
		}
	}
	return missed
}

// procMissed is a line for each DLL-proc plant whose own line report does not name with the row.
func procMissed(report string) []string {
	var missed []string
	for _, p := range procPlants() {
		if _, at := p.source(); !reported(report, fmt.Sprintf("%s:%d", p.file, at), "register: no DLL's proc is acquired") {
			missed = append(missed, fmt.Sprintf("lint: the plant %s (%s) is not refused by the DLL-proc row", p.file, p.line))
		}
	}
	return missed
}

// reported is whether a line of report starts with file and a colon and holds what after it.
func reported(report, file, what string) bool {
	for line := range strings.Lines(report) {
		if rest, ok := strings.CutPrefix(line, file+":"); ok && strings.Contains(rest, what) {
			return true
		}
	}
	return false
}
