package gofiles_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec" //nolint:depguard // cli.process.1: the test runs the secrets task, and git to lay out its trees, as a person runs them; the module has no runner
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// noHistory is the start of the line the secrets task says when it fails for want of history.
const noHistory = "secrets: no history to scan: "

// TestSecretsFailsWhereTheTreeHasNoHistoryOfItsOwn runs the secrets task, as Taskfile.yml has
// it, in copies of this tree: one with no .git (as a tree taken from a tarball), one inside a
// folder that is a repository with a commit of its own, one in a repository with no commit, and
// one in a repository with the tree committed. gitleaks git passes the first three having
// scanned no commit of the tree's own; the task must fail them, saying why, and pass the last.
// It runs silent, so a line in what it says is the task's own and not a command it echoes.
func TestSecretsFailsWhereTheTreeHasNoHistoryOfItsOwn(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		// make lays the tree out under root, and says the folder the task runs in.
		make func(t *testing.T, root string) string
		pass bool
	}{
		{"a tree with no .git", func(t *testing.T, root string) string {
			t.Helper()
			copyTree(t, root)
			return root
		}, false},
		{"a tree inside a folder that is a repository with a commit", func(t *testing.T, root string) string {
			t.Helper()
			git(t, root, exec.CommandContext(t.Context(), "git", "init", "-q"))
			git(t, root, exec.CommandContext(t.Context(), "git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "the folder's"))
			tree := filepath.Join(root, "tree")
			copyTree(t, tree)
			return tree
		}, false},
		{"a tree in a repository with no commit", func(t *testing.T, root string) string {
			t.Helper()
			copyTree(t, root)
			git(t, root, exec.CommandContext(t.Context(), "git", "init", "-q"))
			return root
		}, false},
		{"a tree committed in a repository of its own", func(t *testing.T, root string) string {
			t.Helper()
			copyTree(t, root)
			git(t, root, exec.CommandContext(t.Context(), "git", "init", "-q"))
			git(t, root, exec.CommandContext(t.Context(), "git", "add", "-A"))
			git(t, root, exec.CommandContext(t.Context(), "git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "the tree"))
			return root
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := c.make(t, t.TempDir())
			cmd := taskCmd(t, "--silent", "secrets")
			cmd.Dir = dir
			isolate(cmd)
			out, err := cmd.CombinedOutput()
			said := saysNoHistory(out)
			switch {
			case c.pass && (err != nil || said):
				t.Fatalf("%s: task secrets: %v, and want it to pass:\n%s", c.name, err, out)
			case !c.pass && (err == nil || !said):
				t.Fatalf("%s: task secrets: %v, and want it to fail with %q:\n%s", c.name, err, noHistory, out)
			}
		})
	}
}

// upToDate is the line go-task says when it skips fmt.
const upToDate = `task: Task "fmt" is up to date`

// TestAMemberKilledBeforeItsStampRunsAgain runs fmt, as Taskfile.yml has it, in a module that holds
// this tree's Taskfile and one package (taskModule): a second run skips it, as its inputs are what
// they were at its pass. go-task writes a
// member's checksum before the member runs, so a run killed mid-member leaves the checksum and no
// stamp; the test leaves the tree so, the checksum kept and the stamp removed, and fmt must run.
// The stamp is named by the Go version, so a stamp another Go wrote is no stamp: fmt, its stamp
// renamed to an older Go's, runs again.
func TestAMemberKilledBeforeItsStampRunsAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	taskModule(t, dir, map[string]string{"doc.go": "// Package planted is fmt's to read.\npackage planted\n"})
	v, err := exec.CommandContext(t.Context(), "go", "env", "GOVERSION").Output()
	if err != nil {
		t.Fatalf("go env GOVERSION, which names the stamp: %v", err)
	}
	stamp := filepath.Join(dir, ".task", "pass", "fmt-"+strings.TrimSpace(string(v)))
	run := func() string {
		t.Helper()
		cmd := taskCmd(t, "fmt")
		cmd.Dir = dir
		isolate(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("task fmt: %v:\n%s", err, out)
		}
		return string(out)
	}
	if out := run(); strings.Contains(out, upToDate) {
		t.Fatalf("the first run of fmt skipped it:\n%s", out)
	}
	if out := run(); !strings.Contains(out, upToDate) {
		t.Fatalf("the second run of fmt, its inputs unchanged, ran it:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".task", "checksum", "fmt")); err != nil {
		t.Fatalf("fmt's checksum, which a killed run leaves: %v", err)
	}
	if err := os.Remove(stamp); err != nil {
		t.Fatalf("removing fmt's stamp: %v", err)
	}
	if out := run(); strings.Contains(out, upToDate) {
		t.Fatalf("fmt, its checksum kept and its stamp gone, as a killed run leaves it, skipped:\n%s", out)
	}
	if err := os.Rename(stamp, filepath.Join(dir, ".task", "pass", "fmt-go1.0")); err != nil {
		t.Fatalf("renaming fmt's stamp to an older Go's: %v", err)
	}
	if out := run(); strings.Contains(out, upToDate) {
		t.Fatalf("fmt, its stamp one an older Go wrote, skipped:\n%s", out)
	}
}

// TestVetAndBuildFailWhereOneSystemFails runs vet and build, as Taskfile.yml has them, each in a
// module that holds this tree's Taskfile, go.mod, go.sum and task's modfile, and one package planted
// with a fault one system alone reads: a Printf vet refuses, on darwin/amd64, and a line that does
// not compile, on windows/amd64. Each member runs its systems together, vet's eight and build's
// six, and waits for every one, so the one fault fails it, whichever system it is on
// and in whatever order they end. The module holds no other package but the gate the members run,
// so the runs read the planted one and the gate alone.
func TestVetAndBuildFailWhereOneSystemFails(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		member, file, body string
		// task is the member's run, its words spelled here.
		task func(t *testing.T) *exec.Cmd
	}{
		{"vet", "planted_darwin_amd64.go", "package planted\n\nimport \"fmt\"\n\n// F prints.\nfunc F() { fmt.Printf(\"%d\\n\", \"x\") }\n", func(t *testing.T) *exec.Cmd {
			t.Helper()
			return taskCmd(t, "vet")
		}},
		{"build", "planted_windows_amd64.go", "package planted\n\nvar v int = \"x\"\n", func(t *testing.T) *exec.Cmd {
			t.Helper()
			return taskCmd(t, "build")
		}},
	} {
		t.Run(c.member, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			taskModule(t, dir, map[string]string{"doc.go": "// Package planted holds a fault one system reads.\npackage planted\n", c.file: c.body})
			cmd := c.task(t)
			cmd.Dir = dir
			isolate(cmd)
			out, err := cmd.CombinedOutput()
			if err == nil || !bytes.Contains(out, []byte(c.file)) {
				t.Fatalf("task %s with a fault in planted/%s: %v, and want it to fail naming the file:\n%s", c.member, c.file, err, out)
			}
		})
	}
}

// tidy tidies each tool's modfile over the tree but tools/hatch.mod, which names a module of its
// own and is tidied alone, as the go.mod of an empty folder. The gate's tidy step globs the
// modfiles with the system's separator, so on Windows its loop sees tools\hatch.mod, and its skip
// must know that spelling too; the planted module holds a copy of the gate, which go run builds
// there. The planted hatch.mod requires a module, and no proxy is asked for it, so any tidy of it
// fails: the loop passes it by, and the tidy alone is the one that fails, with its line.
//
// What it costs when this fails: on Windows the loop tidies hatch.mod over the tree, which
// resolves the tree's own packages from the published go-files, and the release tier is red there
// for a modfile that is tidy (go-files' first release-tier run, at 246bccce, windows-latest).
func TestTidyLeavesHatchsModfileToItsTidyAloneOnEverySystem(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "tools"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := copyFile("Taskfile.yml", filepath.Join(dir, "Taskfile.yml")); err != nil {
		t.Fatalf("copying Taskfile.yml: %v", err)
	}
	for name, body := range map[string]string{
		"go.mod":                            "module planted\n\ngo 1.27.4\n",
		"doc.go":                            "// Package planted is a module tidy reads.\npackage planted\n",
		filepath.Join("tools", "hatch.mod"): "module planted/tools\n\ngo 1.27.4\n\nrequire example.invalid/held v1.0.0\n",
		filepath.Join("tools", "hatch.sum"): "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	copyGate(t, dir)
	cmd := taskCmd(t, "tidy")
	cmd.Dir = dir
	isolate(cmd)
	cmd.Env = append(cmd.Env, "GOPROXY=off", "GOFLAGS=", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err == nil || !bytes.Contains(out, []byte("tidy: tools/hatch.mod, tidied alone, is not tidy")) {
		t.Fatalf("task tidy with a hatch.mod no tidy passes: %v, and want it red at the tidy alone, the loop having passed it by:\n%s", err, out)
	}
}

// taskModule makes, in dir, a module go-task runs a member in: this tree's Taskfile, go.mod, go.sum
// and task's modfile, internal/cmd/gate's code (its tests left out), which a task's line runs by go
// run, and the package planted, which holds files, each name's body. A member then reads planted
// and the gate, not the whole tree, so its run is short.
func taskModule(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for _, d := range []string{"tools", "planted"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"Taskfile.yml", "go.mod", "go.sum", filepath.Join("tools", "task.mod"), filepath.Join("tools", "task.sum")} {
		if err := copyFile(p, filepath.Join(dir, p)); err != nil {
			t.Fatalf("copying %s: %v", p, err)
		}
	}
	copyGate(t, dir)
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, "planted", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// copyGate copies internal/cmd/gate's code, its tests left out, into the module at dir, where a
// task's line runs it by go run. It imports the standard library alone, so it builds in any
// module.
func copyGate(t *testing.T, dir string) {
	t.Helper()
	gate := filepath.Join("internal", "cmd", "gate")
	if err := os.MkdirAll(filepath.Join(dir, gate), 0o700); err != nil {
		t.Fatal(err)
	}
	code, err := filepath.Glob(filepath.Join(gate, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range code {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		if err := copyFile(p, filepath.Join(dir, p)); err != nil {
			t.Fatalf("copying %s: %v", p, err)
		}
	}
}

// copyTree copies this tree, every file but .git's and go-task's .task's (the checksums and stamps
// of this clone's runs), to dst.
func copyTree(t *testing.T, dst string) {
	t.Helper()
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.Name() == ".git" || d.Name() == ".task":
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case d.IsDir():
			return os.MkdirAll(filepath.Join(dst, p), 0o700)
		case !d.Type().IsRegular():
			return nil
		}
		return copyFile(p, filepath.Join(dst, p))
	})
	if err != nil {
		t.Fatalf("copying the tree to %s: %v", dst, err)
	}
}

// copyFile copies the plain file src to dst, which it makes.
func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { err = joinClose(err, in) }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = joinClose(err, out) }()
	_, err = io.Copy(out, in)
	return err
}

// joinClose is err, or the error closing c when err is nil.
func joinClose(err error, c io.Closer) error {
	if cerr := c.Close(); err == nil {
		return cerr
	}
	return err
}

// taskProgram is the path of the task program tools/task.mod pins, as go tool -n names it once it
// has built it. Each run of go tool has the go command load task's packages before it starts task,
// most of a second each, and the tests here run task some forty times at once. The
// test binary asks once, in the first test to want it, and every test runs the program itself: an
// ask of each test's own cost two seconds of CPU on a Mac, some ten at once, the most of any
// step of a push's root package. What go tool names is held to one absolute path of
// a plain file, and a failed ask fails every test that wants the program.
func taskProgram(t *testing.T) string {
	t.Helper()
	askTaskOnce(t)
	if asked.err != nil {
		t.Fatal(asked.err)
	}
	return asked.path
}

// taskCmd is a run of the task program with words, and the one place a test here builds one. It
// starts task with --color=false: Task colours what it writes wherever CI is set, with a terminal
// or none, as a hosted runner sets it, and the tests here read whole lines. The flag
// outranks CI, FORCE_COLOR and NO_COLOR, so a test reads the same line on every host. No test
// strips a colour code from what it reads. The caller sets the run's folder, and then isolates it.
func taskCmd(t *testing.T, words ...string) *exec.Cmd {
	t.Helper()
	return exec.CommandContext(t.Context(), taskProgram(t), append([]string{"--color=false"}, words...)...) //nolint:gosec // G204: the task program go tool named, and the words a test spells out; no shell reads them
}

// TestATaskATestStartsWritesNoColourWhateverTheEnvironmentSays starts task as every test here
// does, through taskCmd, with CI=true and FORCE_COLOR=1 in its environment, as a hosted runner
// sets the first, and reads what a dry run of warm writes: it must hold each command's line and
// no escape. Then it reads this package's test files and holds every use of taskProgram to
// taskCmd's one, so no test builds a run of task the flag is not on.
//
// What it costs when this fails: on a host that sets CI every line task writes starts with a colour
// code, and each test that reads a whole line is red there and green on a Mac, as the hosted
// release run was from 18 Nov; or a test starts task its own way, and is the one
// the flag misses.
func TestATaskATestStartsWritesNoColourWhateverTheEnvironmentSays(t *testing.T) {
	t.Parallel()
	cmd := taskCmd(t, "--dry", "warm")
	isolate(cmd)
	cmd.Env = append(cmd.Env, "CI=true", "FORCE_COLOR=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("task --dry warm: %v:\n%s", err, out)
	}
	if !saysLine(out, regexp.MustCompile(`^task: \[warm\] `)) {
		t.Fatalf("task --dry warm said no line of a command, so the test read nothing:\n%q", out)
	}
	if i := bytes.IndexByte(out, 0x1b); i >= 0 {
		t.Errorf("task --dry warm, started with CI=true and FORCE_COLOR=1, wrote an escape at byte %d of what it said:\n%q", i, out)
	}
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	uses := 0
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				fn = &ast.FuncDecl{Name: ast.NewIdent("a declaration outside any function")}
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && id.Name == "taskProgram" && id != fn.Name {
					uses++
					if fn.Name.Name != "taskCmd" {
						t.Errorf("%s: %s names taskProgram, and only taskCmd may: a run of task built anywhere else is started without --color=false", name, fn.Name.Name)
					}
				}
				return true
			})
		}
	}
	if len(files) < 2 || uses != 1 {
		t.Fatalf("read %d test files and found %d uses of taskProgram, and want taskCmd's one", len(files), uses)
	}
}

// asked is what taskProgram's one ask found: the tests' own, set once, and no library state.
var asked struct { //nolint:gochecknoglobals // the test binary asks go tool for task's path once, for every test that runs it
	once sync.Once
	path string
	err  error
}

// askTaskOnce runs askTask once in the test binary, in the context of the test that asks first,
// and keeps what it found in asked.
func askTaskOnce(t *testing.T) {
	t.Helper()
	asked.once.Do(func() { asked.path, asked.err = askTask(t) })
}

// askTask asks go tool -n for the task program's path, in the context of the test that asks first,
// which waits in taskProgram until the ask is done.
func askTask(t *testing.T) (string, error) {
	t.Helper()
	cmd := taskProgramBuild().ask(t.Context())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go tool -n task: %w: %s", err, stderr.String())
	}
	p := strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r")
	fi, err := os.Stat(p)
	if err != nil {
		return "", fmt.Errorf("go tool -n task named %q, and want the absolute path of one plain file: %w", out, err)
	}
	if !filepath.IsAbs(p) || strings.ContainsAny(p, "\r\n") || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("go tool -n task named %q, and want the absolute path of one plain file", out)
	}
	return p, nil
}

// git runs cmd, a git command the caller spells out, in dir, isolated, and fails the test if it
// fails.
func git(t *testing.T, dir string, cmd *exec.Cmd) {
	t.Helper()
	cmd.Dir = dir
	isolate(cmd)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s in %s: %v:\n%s", strings.Join(cmd.Args, " "), dir, err, out.String())
	}
}

// TestNoTaskStateIsTracked fails when git tracks a file under .task/, in the index or in a commit.
// go-task keeps there the checksum and the stamp that let a member skip, and a skip exits 0, so a
// tracked .task/ comes with every checkout and reports a check that never ran on it as passed.
// .gitignore leaves .task/ out, so only a forced add brings one in. Where git reads no repository
// here, a tree from the module cache or a tarball, nothing is tracked, and it passes.
//
// What it costs when this fails: a pull request that forces a .task/ in turns lint, vuln and the
// other members that skip into passes for code they never read, wherever a member is not forced.
func TestNoTaskStateIsTracked(t *testing.T) {
	t.Parallel()
	repo := exec.CommandContext(t.Context(), "git", "rev-parse", "--git-dir")
	isolate(repo)
	if out, err := repo.CombinedOutput(); err != nil {
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			t.Logf("git reads no repository here, so it tracks nothing: %s", bytes.TrimSpace(out))
			return
		}
		t.Fatalf("git rev-parse --git-dir: %v", err)
	}
	ls := exec.CommandContext(t.Context(), "git", "ls-files", "--", ".task")
	isolate(ls)
	out, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files -- .task: %v", err)
	}
	if len(bytes.TrimSpace(out)) > 0 {
		t.Fatalf("git tracks go-task's state under .task/, which only a run may write: a stamp in a checkout makes a member skip and pass unrun. Take it out of the index with git rm --cached:\n%s", out)
	}
}

// isolate gives cmd the environment it would have, as exec.Cmd.Environ says it, less every GIT_
// variable, which a hook running the tests may set to this clone's repository, and with no
// global or system git config read.
func isolate(cmd *exec.Cmd) {
	var env []string
	for _, kv := range cmd.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
}

// saysNoHistory says whether a line of out starts with noHistory: the task's own line, not the
// script that says it.
func saysNoHistory(out []byte) bool {
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, noHistory) {
			return true
		}
	}
	return false
}

// testBudget is the seconds the test's budgets file gives each tier, far over what a run of budget
// takes, so a tier started now is within it at any load.
const testBudget = 300

// offline is the environment a run of hatch gets in these tests: no module proxy, so hatch runs from
// what is in the module cache, as a tier must. It warms the tools first, through the proxy the test
// was started with, so the cache holds hatch's whole module graph whatever ran before: no step
// before go test fills it, and in shuffled order a test that runs hatch offline may be the first to
// want it (windows-11-arm, go-files' run 46668172700).
func offline(t *testing.T) string {
	t.Helper()
	warmPushTools(t)
	return "GOPROXY=off"
}

// offRunner is the environment of a budget run that is to see the rows of gate/budgets.yaml: it
// says no hosted runner, whatever the test's own environment says, since budget gives a hosted
// runner (GITHUB_ACTIONS set, as in CI) no budget on any kind of host. budget reads an empty value
// as unset, and exec.Cmd takes the last value of a name.
const offRunner = "GITHUB_ACTIONS="

// onRunner is the environment of a budget run on a hosted runner, as GitHub Actions sets it.
const onRunner = "GITHUB_ACTIONS=true"

// budgetDir makes a folder budget runs in: gate/budget.sh as the tree has it, a gate/budgets.yaml
// that names this host with testBudget for each tier's wall budget, or with the rows files gives it
// at gate/budgets.yaml (under their own host line, if they start with one), go.mod and hatch's and
// go-task's modfiles, which go tool reads their pins from, and the files named in files, relative
// to it.
func budgetDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	// budget reads the host's kind from uname -sm, its space a dash, so the test's file names it so.
	kind, err := exec.CommandContext(t.Context(), "uname", "-sm").Output()
	if err != nil {
		t.Fatalf("uname -sm, which budget reads the host's kind from: %v", err)
	}
	host := strings.ReplaceAll(strings.TrimSpace(string(kind)), " ", "-")
	rows := fmt.Sprintf("pre-commit-budget: %d\nrelease-budget: %d\n", testBudget, testBudget)
	if given, ok := files["gate/budgets.yaml"]; ok {
		rows = given
	}
	// Rows that name a host of their own keep it: the test runs a tier on a kind of host the file
	// has no row for.
	if !strings.HasPrefix(rows, "host: ") {
		rows = "host: " + host + "\n" + rows
	}
	files["gate/budgets.yaml"] = rows
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "tools"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join("gate", "budget.sh"), "go.mod", filepath.Join("tools", "hatch.mod"), filepath.Join("tools", "hatch.sum"), filepath.Join("tools", "task.mod"), filepath.Join("tools", "task.sum")} {
		if err := copyFile(p, filepath.Join(dir, p)); err != nil {
			t.Fatalf("copying %s: %v", p, err)
		}
	}
	return dir
}

// endTaskfile writes the start and load the environment's STATE gives to the file a tier's start
// step writes, unless NOSTATE is set, and runs budget's end step for the tier the environment's T
// names, in one run of go-task, so both have its pid: the test's way in, as a tier names its own in
// literal words.
const endTaskfile = `version: "3"
tasks:
  end:
    silent: true
    cmds:
      - if [ -z "$NOSTATE" ]; then mkdir -p .task/budget && printf '%s\n' "$STATE" > ".task/budget/$T.$$"; fi
      - tier="$T"; step=end; . ./gate/budget.sh
`

// TestBudgetFailsALateTierButACommitStartedAboveLoad15 runs budget's end step, as gate/budget.sh has
// it, on the start and load a tier's start step wrote, against a budgets file that names this host,
// with hatch budget offline: a tier within its budget passes; past it, a release fails at any load,
// and a commit fails unless the load at its start was above 15, where it passes with the line that
// says so. pre-push, the leak tier, has no budget, and is refused as a tier budget does not hold.
// A tier, start or load that is not a plain name or number is
// refused, so no spelling a number parser reads (1e9, 0x20) passes for a load; so are a missing
// start, one after now, and a field more.
func TestBudgetFailsALateTierButACommitStartedAboveLoad15(t *testing.T) {
	t.Parallel()
	// A row's start is stamped in its own subtest, after it waits for a slot: one stamped here
	// would age by the wait, and a row within its budget would read as past it.
	const late, inTime, ahead = "{late}", "{now}", "{ahead}"
	past := func(tier string) string {
		return fmt.Sprintf(`^hatch budget: %s is over its budget: a tier over its budget is a speed bug`, tier)
	}
	within := func(tier string) string {
		return fmt.Sprintf(`^budget: %s took \d+ s of %d s$`, tier, testBudget)
	}
	pd58 := func(tier, load string) string {
		return fmt.Sprintf(`^budget: %s is over budget, passed at the load it started at: load %s before %s, above the limit of 15$`, tier, load, tier)
	}
	const none = "\x00" // a row whose tier's start step wrote no file
	for _, c := range []struct {
		name, tier, state string // state: what the tier's start step wrote, or none
		pass              bool
		line              string // a line of what budget says, as a regular expression
	}{
		{"a commit past its budget at load 16 passes, saying so", "pre-commit", late + " 16", true, pd58("pre-commit", "16")},
		{"a commit past its budget at load 15.01 passes, saying so", "pre-commit", late + " 15.01", true, pd58("pre-commit", "15")},
		{"a commit past its budget at load 15 fails", "pre-commit", late + " 15", false, past("pre-commit")},
		{"a commit past its budget with no load read fails", "pre-commit", late + " ", false, past("pre-commit")},
		{"a release past its budget at load 16 fails", "release", late + " 16", false, past("release")},
		{"a release past its budget at load 90 fails", "release", late + " 90", false, past("release")},
		{"a commit within its budget passes", "pre-commit", inTime + " ", true, within("pre-commit")},
		{"a commit within its budget at load 16 passes", "pre-commit", inTime + " 16", true, within("pre-commit")},
		{"a release within its budget passes", "release", inTime + " ", true, within("release")},
		{"a load read at the start is handed to hatch", "pre-commit", inTime + " 16.25", true, handedLoadLine},
		{"a load a number parser reads as 1e9 is refused", "pre-commit", late + " 1e9", false, `gives the load as '1e9', and wants`},
		{"a load a number parser reads as 0x20 is refused", "pre-commit", late + " 0x20", false, `gives the load as '0x20', and wants`},
		{"a load of two dots is refused", "pre-commit", late + " 16.0.1", false, `gives the load as '16.0.1', and wants`},
		{"a start that is not whole seconds is refused", "pre-commit", "1; 16", false, `gives the start as '1;', and wants`},
		{"a start with a leading 0 is refused", "pre-commit", "0" + late + " 16", false, `gives the start as '0\d+', and wants`},
		{"a field after the load is refused", "pre-commit", late + " 16 0", false, `has '0' after the start and the load`},
		{"a start after now is refused", "pre-commit", ahead + " 16", false, `^budget: pre-commit started at \d+, after now, so its time would be -\d+s$`},
		{"a tier with no start is refused", "pre-commit", none, false, `^budget: \.task/budget/pre-commit\.\d+ is missing, so pre-commit has no start to time from$`},
		{"a tier budget does not hold is refused", "pre-pushy", late + " 16", false, `^budget: the tier is 'pre-pushy', and wants`},
		{"a push is refused, as pre-push has no budget", "pre-push", inTime + " 16", false, `^budget: the tier is 'pre-push', and wants pre-commit or release$`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			now := time.Now().Unix()
			state := strings.NewReplacer(late, strconv.FormatInt(now-10*testBudget, 10), inTime, strconv.FormatInt(now, 10), ahead, strconv.FormatInt(now+10*testBudget, 10)).Replace(c.state)
			dir := budgetDir(t, map[string]string{"Taskfile.yml": endTaskfile})
			cmd := taskCmd(t, "-d", dir, "end")
			isolate(cmd)
			cmd.Env = append(cmd.Env, "T="+c.tier, offline(t), offRunner)
			if c.state == none {
				cmd.Env = append(cmd.Env, "NOSTATE=1")
			} else {
				cmd.Env = append(cmd.Env, "STATE="+state)
			}
			out, err := cmd.CombinedOutput()
			switch {
			case c.pass && err != nil:
				t.Fatalf("budget: %v, and want it to pass:\n%s", err, out)
			case !c.pass && err == nil:
				t.Fatalf("budget passed, and want it to fail:\n%s", out)
			case !c.pass && bytes.Contains(out, []byte("passed at the load it started at")):
				t.Fatalf("budget failed with the line that says a tier passed:\n%s", out)
			}
			if !saysLine(out, regexp.MustCompile(c.line)) {
				t.Fatalf("budget said no line matching %s:\n%s", c.line, out)
			}
			// A tier the end step holds has its file read once and removed; one it does not is
			// refused before any path is made of its name, so its file is left as it was.
			if c.tier != "pre-commit" && c.tier != "release" {
				return
			}
			if left := startsLeft(t, dir); len(left) != 0 {
				t.Fatalf("budget left %v behind in .task/budget, and want its file read once and removed", left)
			}
		})
	}
}

// hostedLine is what budget says of a tier on a hosted runner, as a regular expression.
func hostedLine(tier string) string {
	return fmt.Sprintf(`^%s took \d+s( at load [0-9.]+)?; no budget on a hosted runner \(GITHUB_ACTIONS set; its job's timeout holds it\), so none applies$`, tier)
}

// TestAHostedRunnerHasNoBudgetOnAnyHost runs each tier's budget step with GITHUB_ACTIONS set, as
// on a GitHub-hosted runner, against a budgets file whose host line names this host, as
// gate/budgets.yaml names Darwin-arm64, which macos-latest is: a release and a commit started long
// past their budget pass, each saying no budget applies on a hosted runner. The same rows off a
// hosted runner fail (the end step's test), so it is GITHUB_ACTIONS, read before the host, that
// takes the row away. pre-push, the leak tier, has no budget anywhere.
//
// What it costs when this fails: a release-tier run on macos-latest is held to the Mac's 20 s
// budget, which a cold runner cannot meet, and a tag waits on a red run with nothing wrong.
func TestAHostedRunnerHasNoBudgetOnAnyHost(t *testing.T) {
	t.Parallel()
	late := strconv.FormatInt(time.Now().Unix()-10*testBudget, 10)
	for _, c := range []struct{ tier, state string }{
		{"release", late + " "},
		{"release", late + " 16"},
		{"pre-commit", late + " 1"},
	} {
		t.Run(c.tier+" at "+c.state, func(t *testing.T) {
			t.Parallel()
			dir := budgetDir(t, map[string]string{"Taskfile.yml": endTaskfile})
			cmd := taskCmd(t, "-d", dir, "end")
			isolate(cmd)
			cmd.Env = append(cmd.Env, "T="+c.tier, "STATE="+c.state, offline(t), onRunner)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("budget on a hosted runner: %v, and want it to pass with no budget:\n%s", err, out)
			}
			if !saysLine(out, regexp.MustCompile(hostedLine(c.tier))) {
				t.Fatalf("budget on a hosted runner said no line matching %s:\n%s", hostedLine(c.tier), out)
			}
			if left := startsLeft(t, dir); len(left) != 0 {
				t.Fatalf("budget left %v behind in .task/budget, and want its file read once and removed", left)
			}
		})
	}
}

// startsLeft is the files in dir's .task/budget, where a tier's start step writes.
func startsLeft(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(filepath.Join(dir, ".task", "budget"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return names
}

// members is each timed tier's members task in Taskfile.yml, its deps line to be put by a command
// that does nothing. pre-push, the leak tier, has none: its one command is hatch leak.
var members = regexp.MustCompile(`(?m)^(  (?:pre-commit|release)-members:\n(?:    internal: true\n)?)    deps: \[[^\]\n]*\]$`)

// tidyThenVerify is the two steps of release, and of release-module, before the members.
const tidyThenVerify = "      - task: tidy\n      - task: verify\n"

// stubTiers is Taskfile.yml with each tier's members put by the one command cmd, a line of YAML,
// and with no tidy and no verify before release's, which would read and download every module.
func stubTiers(t *testing.T, cmd string) string {
	t.Helper()
	b, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(members.FindAllIndex(b, -1)); n != 2 {
		t.Fatalf("Taskfile.yml has %d members tasks of the shape the test stubs, and want 2: pre-commit-members and release-members", n)
	}
	b = bytes.ReplaceAll(b, []byte(tidyThenVerify), nil)
	return string(members.ReplaceAll(b, []byte("${1}    cmds: ["+strings.ReplaceAll(cmd, "$", "$$")+"]")))
}

// TestATierTimesItselfWhateverTheEnvironmentSays runs each tier of Taskfile.yml, its members put by
// a command that does nothing, with LOAD, START=1, another tier's TIER, and the script's own tier
// and step exported, as `LOAD=16 git push` hands them to the hook. None of these may reach budget:
// the tier is timed from its own start, at the load it read, under its own name.
//
// The LOAD it gives is fakeLoad, which budget's own check of a load passes and no host reads: a
// load average counts tasks, and Linux holds at most 2^22 of them, so a load the host read can
// never be taken for the environment's (go-files#21, where LOAD=16 met a host at 16.0).
func TestATierTimesItselfWhateverTheEnvironmentSays(t *testing.T) {
	const fakeLoad = "99999999"
	t.Parallel()
	warmPushTools(t)
	stubbed := stubTiers(t, `"true"`)
	for _, c := range []struct{ tier, other string }{
		{"pre-commit", "release"},
		{"release", "pre-commit"},
	} {
		t.Run(c.tier, func(t *testing.T) {
			t.Parallel()
			dir := budgetDir(t, map[string]string{"Taskfile.yml": stubbed})
			cmd := taskCmd(t, "-d", dir, c.tier)
			isolate(cmd)
			cmd.Env = append(cmd.Env, "LOAD="+fakeLoad, "START=1", "TIER="+c.other, "tier="+c.other, "step=end", offline(t), offRunner)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("task %s: %v, and want it to pass within its budget:\n%s", c.tier, err, out)
			}
			line := fmt.Sprintf(`^budget: %s took \d+ s of %d s$`, c.tier, testBudget)
			if !saysLine(out, regexp.MustCompile(line)) {
				t.Fatalf("task %s said no line matching %s, so a start or tier came from the environment:\n%s", c.tier, line, out)
			}
			// A load the host has is said with one decimal, and where it has none, hatch says it
			// is unknown; fakeLoad, in any line, came from the environment.
			if saysLine(out, regexp.MustCompile(`\bload `+fakeLoad+`\b`)) {
				t.Fatalf("task %s said the load was %s, as the environment did:\n%s", c.tier, fakeLoad, out)
			}
		})
	}
}

// TestTwoRunsOfATierInOneTreeEachTimeThemselves runs pre-commit, as Taskfile.yml has it, twice at
// once in one tree, its members put by a command that says it started and then reads a line. The
// test reads each run's word before it lets either go on, so both start steps are done before
// either end step, and lets the second go on only once the first has ended. Each run must time
// itself from its own start and pass: a start kept under the tier's name alone is written twice
// and read once, and the second run to end finds none.
func TestTwoRunsOfATierInOneTreeEachTimeThemselves(t *testing.T) {
	t.Parallel()
	dir := budgetDir(t, map[string]string{"Taskfile.yml": stubTiers(t, `"echo started; read -r line"`)})
	type run struct {
		cmd        *exec.Cmd
		in         io.WriteCloser
		out        *bufio.Reader
		said, errs bytes.Buffer
	}
	var runs [2]*run
	for i := range runs {
		r := &run{cmd: taskCmd(t, "-d", dir, "pre-commit")}
		isolate(r.cmd)
		r.cmd.Env = append(r.cmd.Env, offline(t), offRunner)
		r.cmd.Stderr = &r.errs
		in, err := r.cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		r.in, r.out = in, bufio.NewReader(out)
		if err := r.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		runs[i] = r
	}
	// Each run's members say started only after its start step wrote its start; a run that ends
	// first says something else, and its end of output is a failure here.
	for _, r := range runs {
		for {
			line, err := r.out.ReadString('\n')
			r.said.WriteString(line)
			if strings.TrimSpace(line) == "started" {
				break
			}
			if err != nil {
				for _, r := range runs {
					_ = r.in.Close()
				}
				t.Fatalf("a run of pre-commit ended before its members started: %v\n%s%s", err, r.said.String(), r.errs.String())
			}
		}
	}
	// One run is let go and ends, end step and all, before the other is let go: two end steps at
	// once could each read a shared start before either removed it.
	for _, r := range runs {
		if _, err := io.WriteString(r.in, "go on\n"); err != nil {
			t.Fatal(err)
		}
		if err := r.in.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(&r.said, r.out); err != nil {
			t.Fatal(err)
		}
		// Wait is done copying the run's stderr when it returns, so errs is read after it.
		err := r.cmd.Wait()
		out := append(r.said.Bytes(), r.errs.Bytes()...)
		if err != nil {
			t.Errorf("one of two runs of pre-commit at once: %v, and want each to pass on its own start:\n%s", err, out)
			continue
		}
		if line := fmt.Sprintf(`^budget: pre-commit took \d+ s of %d s$`, testBudget); !saysLine(out, regexp.MustCompile(line)) {
			t.Errorf("one of two runs of pre-commit at once said no line matching %s:\n%s", line, out)
		}
	}
	if left := startsLeft(t, dir); len(left) != 0 {
		t.Fatalf("two runs of pre-commit left %v in .task/budget, and want each run's start read and removed", left)
	}
}

// pushTools is hatch, gitleaks and go-task built once as pre-push's step runs them: with cgo off, as
// Taskfile.yml's env has every cmd, where taskProgram's task is built with cgo on. A run of
// pre-push whose step builds either counts that build in its CPU time, and on a cold build cache,
// with tests building it at once, runs past a hang guard of 10 s.
var pushTools struct { //nolint:gochecknoglobals // the test binary builds pre-push's tools once, for every test that runs pre-push
	once sync.Once
	err  error
}

// toolBuild is one build of a tool from its modfile in tools/.
type toolBuild struct {
	tool   string
	cgoOff bool // false leaves cgo as the environment has it
}

// taskProgramBuild is the build taskProgram asks for: the task the tests here start themselves.
func taskProgramBuild() toolBuild { return toolBuild{tool: "task"} }

// pushToolBuilds is every build warmPushTools asks for, and the one list of them:
// .github/ci/prepare.sh makes the same calls in the same order before a job's tests start, and
// TestThePrepareScriptBuildsWhatTheTestsWarm is red where the two differ. gitleaks is here for
// hatch leak, which builds it with the cgo it inherits, from a copy of tools/gitleaks.mod in a
// module of its own: it finds the packages built, and may link the program again.
func pushToolBuilds() []toolBuild {
	return []toolBuild{
		{tool: "hatch", cgoOff: true}, {tool: "gitleaks", cgoOff: true}, {tool: "task", cgoOff: true}, taskProgramBuild(),
	}
}

// ask is the run of go tool -n that builds b and names the program, in an isolated environment.
func (b toolBuild) ask(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", "tool", "-modfile=tools/"+b.tool+".mod", "-n", b.tool) //nolint:gosec // G204: go tool and a name pushToolBuilds spells out; no shell reads them
	isolate(cmd)
	if b.cgoOff {
		cmd.Env = append(cmd.Env, "CGO_ENABLED=0")
	}
	return cmd
}

// warmPushTools builds pushTools once, as Taskfile.yml's warm does, and fails the test where a
// build fails. It asks for taskProgram beside them, so the four runs of go tool -n go at once:
// one after another they were near a second on a loaded Mac, all of it before the hang guard's
// tier could start (go-files#34).
func warmPushTools(t *testing.T) {
	t.Helper()
	pushTools.once.Do(func() {
		var wg sync.WaitGroup
		builds := pushToolBuilds()
		errs := make([]error, len(builds))
		for i, b := range builds {
			wg.Go(func() {
				if b == taskProgramBuild() {
					// taskProgram's own ask, which returns its error rather than failing t, so it may
					// run here; taskProgram fails the test that wants the program where it failed.
					askTaskOnce(t)
					return
				}
				if out, err := b.ask(t.Context()).CombinedOutput(); err != nil {
					errs[i] = fmt.Errorf("go tool -n %s, cgo off %t: %w: %s", b.tool, b.cgoOff, err, out)
				}
			})
		}
		wg.Wait()
		pushTools.err = errors.Join(errs...)
	})
	if pushTools.err != nil {
		t.Fatal(pushTools.err)
	}
}

// TestATestSkippedIsRed runs Taskfile.yml's test member, as pre-push calls it, on a planted module:
// one passing test is green; a test skipped, a test that fails, and a module with no test are each
// red, with hatch's words for why. The test member rests each red on its own word in --red-when
// (any-skipped, failed, none-ran), and a word left out never makes a run red (hatch's usage), so
// each has its row. A skip on one system is a test
// that system never ran, so no tier passes with one. On a red the member keeps go test's JSON in
// build/ and internal/cmd/testred, planted beside the tests, names from it the test that failed,
// with its output; on a green it keeps nothing.
//
// What it costs when this fails: a tier passes with a test a system never ran; or a red run names
// no test, as windows-latest's did in go-files' run 46584294988, and is read again on a rerun; or
// build/ fills with the stream of every green run.
func TestATestSkippedIsRed(t *testing.T) {
	t.Parallel()
	taskfile, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	const head = "package planted\n\nimport \"testing\"\n\n"
	const passes = head + "func TestPasses(t *testing.T) {}\n"
	for _, c := range []struct {
		name  string
		tests map[string]string // the module's test files, by name
		green bool
		line  string // hatch's verdict line, as a regular expression
		named string // what testred names on a red, as a regular expression over the output
	}{
		{"one passing test is green", map[string]string{"passes_test.go": passes}, true,
			`^hatch tests: 1 passed, 0 failed, 0 skipped: green$`, ``},
		{"a test skipped is red", map[string]string{"passes_test.go": passes, "skips_test.go": head + "func TestSkips(t *testing.T) { t.Skip(\"planted\") }\n"}, false,
			`^hatch tests: 1 passed, 0 failed, 1 skipped: red, 1 skipped: example\.com/planted\.TestSkips$`,
			`(?m)^testred: the stream names no failed test`},
		{"a test that fails is red", map[string]string{"passes_test.go": passes, "fails_test.go": head + "func TestFails(t *testing.T) { t.Fatal(\"the fuser is cold\") }\n"}, false,
			`^hatch tests: 1 passed, 1 failed, 0 skipped: red, tests failed$`,
			`(?m)^testred: FAIL example\.com/planted TestFails\r?\n(?:    .*\r?\n)*?    .*fails_test\.go:\d+: the fuser is cold\r?$`},
		{"a module with no test is red", map[string]string{"planted.go": "package planted\n"}, false,
			`^hatch tests: 0 passed, 0 failed, 0 skipped: red, no tests ran$`,
			`(?m)^testred: the stream names no failed test`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			files := map[string]string{
				"Taskfile.yml": string(taskfile),
				"go.mod":       "module example.com/planted\n\ngo 1.27.1\n",
			}
			maps.Copy(files, c.tests)
			for name, body := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			reader := filepath.Join("internal", "cmd", "testred")
			for _, d := range []string{"tools", reader} {
				if err := os.MkdirAll(filepath.Join(dir, d), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			for _, p := range []string{filepath.Join("tools", "hatch.mod"), filepath.Join("tools", "hatch.sum"), filepath.Join(reader, "main.go"), filepath.Join(reader, "run.go")} {
				if err := copyFile(p, filepath.Join(dir, p)); err != nil {
					t.Fatalf("copying %s: %v", p, err)
				}
			}
			copyGate(t, dir)
			cmd := taskCmd(t, "-d", dir, "test")
			isolate(cmd)
			cmd.Env = append(cmd.Env, offline(t))
			out, err := cmd.CombinedOutput()
			switch {
			case c.green && err != nil:
				t.Fatalf("task test: %v, and want it green:\n%s", err, out)
			case !c.green && err == nil:
				t.Fatalf("task test passed, and want it red:\n%s", out)
			case !saysLine(out, regexp.MustCompile(c.line)):
				t.Fatalf("task test said no verdict matching %s:\n%s", c.line, out)
			case c.named != "" && !regexp.MustCompile(c.named).Match(out):
				t.Fatalf("task test's red names nothing matching %s:\n%s", c.named, out)
			}
			kept, err := filepath.Glob(filepath.Join(dir, "build", "test-*.json"))
			if err != nil {
				t.Fatal(err)
			}
			if want := map[bool]int{true: 0, false: 1}[c.green]; len(kept) != want {
				t.Fatalf("task test keeps %d streams in build/, and want %d:\n%s", len(kept), want, out)
			}
		})
	}
}

// TestTheTestMemberRunsWithCgoWhateverItInherits runs Taskfile.yml's test member, as pre-push
// calls it, on a planted module, with CGO_ENABLED=0 in its environment, as pre-push's members
// inherit it from the global env through gate/budget.sh: the member still runs its race tests,
// and the planted test, which reads CGO_ENABLED, finds 1. go-task lets an inherited value win
// over a task's own env:, so only the gate's test step, which starts hatch, can set it.
//
// What it costs when this fails: on Linux every push stops at "-race requires cgo" with no test
// run, and a push gets past it only by setting cgo in the shell,
// which changes what vet, lint and build check; on a Mac, where the race detector needs no cgo,
// the tests run, and the gap is not seen.
func TestTheTestMemberRunsWithCgoWhateverItInherits(t *testing.T) {
	t.Parallel()
	taskfile, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, body := range map[string]string{
		"Taskfile.yml": string(taskfile),
		"go.mod":       "module example.com/planted\n\ngo 1.27.1\n",
		"cgo_test.go": "package planted\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
			"func TestCgoIsOn(t *testing.T) {\n\tif got := os.Getenv(\"CGO_ENABLED\"); got != \"1\" {\n\t\tt.Fatalf(\"CGO_ENABLED is %q, and want 1\", got)\n\t}\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "tools"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{filepath.Join("tools", "hatch.mod"), filepath.Join("tools", "hatch.sum")} {
		if err := copyFile(p, filepath.Join(dir, p)); err != nil {
			t.Fatalf("copying %s: %v", p, err)
		}
	}
	copyGate(t, dir)
	cmd := taskCmd(t, "-d", dir, "test")
	isolate(cmd)
	cmd.Env = append(cmd.Env, offline(t), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("task test with CGO_ENABLED=0 inherited: %v, and want it green:\n%s", err, out)
	}
	if line := `^hatch tests: 1 passed, 0 failed, 0 skipped: green$`; !saysLine(out, regexp.MustCompile(line)) {
		t.Fatalf("task test said no verdict matching %s:\n%s", line, out)
	}
}

// TestTheBudgetFileHoldsEachTiersBudgetAndFloor reads gate/budgets.yaml: on the kind of host its
// host line names, a tier's budget is commit 2 s and release 20 s, and 60 s for release on Linux or
// Windows amd64 outside a hosted runner. Each tier's floor, the least time measured, is written
// beside its budget as a time above 0, and is not held to be under its budget. pre-push, the leak
// tier, has no row: a budget row for it would be read by no step.
func TestTheBudgetFileHoldsEachTiersBudgetAndFloor(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("gate", "budgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ": ")
		if !ok {
			t.Fatalf("gate/budgets.yaml: %q is no comment and no key, a colon, a space and a value, the shape hatch's row and budget's awk read", line)
		}
		got[k] = v
	}
	for k, want := range map[string]string{"host": "Darwin-arm64", "pre-commit-budget": "2", "release-budget": "20", "release-session-budget": "60"} {
		if got[k] != want {
			t.Errorf("gate/budgets.yaml: %s is %q, and want %q", k, got[k], want)
		}
	}
	for _, tier := range []string{"pre-commit", "release"} {
		floor, err := strconv.ParseFloat(got[tier+"-floor"], 64)
		if err != nil {
			t.Errorf("gate/budgets.yaml: %s-floor is %q, and wants the seconds measured: %v", tier, got[tier+"-floor"], err)
			continue
		}
		if floor <= 0 {
			t.Errorf("gate/budgets.yaml: %s-floor is %v, and wants a time above 0", tier, floor)
		}
	}
	for k := range got {
		if strings.HasPrefix(k, "pre-push-") {
			t.Errorf("gate/budgets.yaml has the row %s, and pre-push, the leak tier, has no budget", k)
		}
	}
}

// What it costs when this fails: task api goes into pre-commit and slows every commit, or leaves
// release, and no local run holds the exported surface before a tag. pre-push, the leak tier, runs
// no member at all (TestThePushTierIsTheLeakTierAlone).
func TestTheAPIGateRunsInReleaseAndNotInPrePush(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	api := regexp.MustCompile(`[\[ ]api[,\]]`)
	found := map[string]bool{}
	for _, m := range members.FindAllSubmatch(b, -1) {
		tier := strings.TrimSuffix(strings.TrimSpace(strings.SplitN(string(m[1]), ":", 2)[0]), "-members")
		found[tier] = api.Match(m[0][len(m[1]):])
	}
	for tier, want := range map[string]bool{"pre-commit": false, "release": true} {
		if has, ok := found[tier]; !ok {
			t.Errorf("Taskfile.yml has no %s-members task of the shape members reads", tier)
		} else if has != want {
			t.Errorf("Taskfile.yml: api is a member of %s: %v, and want %v", tier, has, want)
		}
	}
}

// TestThePromiseIndexGateRunsInPreCommit reads Taskfile.yml: contract is a member of pre-commit,
// its command is go test -count=1 of ./internal/contract/, and it names no sources:, so no checksum
// of the tree skips it. pre-push and release run that package in test, with every other.
//
// What it costs when this fails: a commit lands a line of api/contract.txt whose test is gone or
// can skip on a system the line names, and no run says so before the push; or the commit tier
// skips the gate on a tree it passed before a new tag moved the base of its removed-line check.
func TestThePromiseIndexGateRunsInPreCommit(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	contract := regexp.MustCompile(`[\[ ]contract[,\]]`)
	found := false
	for _, m := range members.FindAllSubmatch(b, -1) {
		if strings.HasPrefix(string(m[1]), "  pre-commit-members:") {
			found = contract.Match(m[0][len(m[1]):])
		}
	}
	if !found {
		t.Error("Taskfile.yml: contract is not a member of pre-commit")
	}
	block := taskBlock(t, string(b), "contract")
	if !strings.Contains(block, "      - cmd: CGO_ENABLED=0 go test -count=1 ./internal/contract/\n") {
		t.Errorf("Taskfile.yml: task contract does not run go test -count=1 ./internal/contract/:\n%s", block)
	}
	if strings.Contains(block, "sources:") {
		t.Errorf("Taskfile.yml: task contract names sources:, so a checksum skips it:\n%s", block)
	}
}

// TestTheAPIGateAtATaggedHeadHoldsTheBreaksSinceTheTagBefore runs task api in a scratch repository
// whose head is tagged v0.2.0 over v0.1.0 and removes an exported name v0.1.0 had: with no line in
// api/breaks/v0.1.0.txt it is red, and with apidiff's line there it is green.
//
// What it costs when this fails: the gate runs in the release tier alone, and a run at a tagged head
// takes that tag as its base, finds nothing between the tree and itself, and is green, so a break no
// earlier release-tier run saw reaches the tag unheld.
func TestTheAPIGateAtATaggedHeadHoldsTheBreaksSinceTheTagBefore(t *testing.T) {
	t.Parallel()
	const (
		doc  = "// Package planted holds the names the gate reads.\npackage planted\n"
		kept = "\n// Kept is in both tags.\nfunc Kept() {}\n"
		gone = "\n// Gone is in v0.1.0 alone.\nfunc Gone() {}\n"
		line = "- ./planted.Gone: removed\n"
	)
	for _, c := range []struct {
		name, breaks string
		green        bool
		says         string
	}{
		{"no line for the removed name is red", "", false, "api: the breaks since v0.1.0 are not api/breaks/v0.1.0.txt"},
		{"apidiff's line for it is green", line, true, "api: the breaks since v0.1.0 are the 1 lines of api/breaks/v0.1.0.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			taskModule(t, dir, map[string]string{"doc.go": doc, "planted.go": "package planted\n" + kept + gone})
			for _, d := range []string{"api", filepath.Join("api", "breaks")} {
				if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for _, p := range []string{filepath.Join("tools", "apigate.mod"), filepath.Join("tools", "apigate.sum"), filepath.Join("tools", "apidiff.mod"), filepath.Join("tools", "apidiff.sum")} {
				if err := copyFile(p, filepath.Join(dir, p)); err != nil {
					t.Fatalf("copying %s: %v", p, err)
				}
			}
			write := func(p, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(filepath.Join("api", "systems.txt"), "")
			write(filepath.Join("api", "marks.txt"), "")
			commit := func(tag string) {
				t.Helper()
				git(t, dir, exec.CommandContext(t.Context(), "git", "add", "-A"))
				git(t, dir, exec.CommandContext(t.Context(), "git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", tag)) //nolint:gosec // G204: git, and the tag this test spells out as the message; no shell reads it

				git(t, dir, exec.CommandContext(t.Context(), "git", "tag", tag)) //nolint:gosec // G204: git, and a tag this test spells out; no shell reads it
			}
			git(t, dir, exec.CommandContext(t.Context(), "git", "init", "-q"))
			commit("v0.1.0")
			write(filepath.Join("planted", "planted.go"), "package planted\n"+kept)
			if c.breaks != "" {
				write(filepath.Join("api", "breaks", "v0.1.0.txt"), c.breaks)
			}
			commit("v0.2.0")
			cmd := taskCmd(t, "api")
			cmd.Dir = dir
			// A folder that holds no apigate, so the gate's api step builds its own from
			// tools/apigate.mod even where the run's own GO_FILES_TOOLS holds one; apigate
			// builds apidiff from tools/apidiff.mod.
			cmd.Env = append(cmd.Environ(), "GO_FILES_TOOLS="+t.TempDir())
			isolate(cmd)
			out, err := cmd.CombinedOutput()
			if (err == nil) != c.green || !bytes.Contains(out, []byte(c.says)) {
				t.Fatalf("task api at v0.2.0, Gone removed since v0.1.0, api/breaks/v0.1.0.txt %q: %v, and want green %v saying %q:\n%s", c.breaks, err, c.green, c.says, out)
			}
		})
	}
}

// TestTheAPITaskRunsTheGatesAPIStepAndNoGoTool reads Taskfile.yml, its # lines left out, and holds
// task api to one command, the gate's api step, which builds apigate by go build -o from
// tools/apigate.mod into a folder that step made, or takes the one GO_FILES_TOOLS holds; and holds
// every task but warm, which builds each tool one after another and runs none, to no line that
// names apigate through go tool or go run. Those two keep the program they link in the build cache,
// in a folder that holds the one file, and of two go commands that link it at once on a cold cache,
// the one whose make of that folder fails names it while it is still empty: "DO NOT USE - invalid
// binary cache entry". internal/cmd/gate's TestTheToolsAreBuiltByGoBuildOAndNeverByGoTool holds
// the step to the build; apigate builds apidiff by go build -o in turn.
//
// What it costs when this fails: the API gate's row is red some of the time, with nothing held and
// no break in the tree, where the tests run two gates at once on a cold cache, as main's run
// 46644022511 was on windows-latest.
func TestTheAPITaskRunsTheGatesAPIStepAndNoGoTool(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ReplaceAll(string(raw), "\r\n", "\n")
	want := []string{"- cmd: go run ./internal/cmd/gate api"}
	runs := regexp.MustCompile(`\bgo (?:tool|run)\b.*\bapigate\b`)
	for _, m := range regexp.MustCompile(`\n  ([a-z-]+):\n`).FindAllStringSubmatch(file, -1) {
		if m[1] == "warm" {
			continue
		}
		var cmds []string
		for line := range strings.Lines(taskBlock(t, file, m[1])) {
			l := strings.TrimSpace(line)
			switch {
			case l == "" || strings.HasPrefix(l, "#"):
				continue
			case runs.MatchString(l):
				t.Errorf("task %s runs apigate through go tool or go run, whose program a second go command linking it at once may name while its cache entry is empty:\n%s", m[1], l)
			case strings.HasPrefix(l, "- "):
				cmds = append(cmds, l)
			}
		}
		if m[1] == "api" && !slices.Equal(cmds, want) {
			t.Errorf("task api runs %q, and want %q: the gate's api step, which builds apigate by go build -o", cmds, want)
		}
	}
}

// TestTheLintStepsBuildTheirOwnGolangciLintAndRunNoGoTool reads Taskfile.yml, its # lines left
// out, and holds each command of lint and lint-here that runs golangci-lint to the gate's step that
// builds it by go build -o into a folder that step made, as the gate's api step builds apigate
// (TestTheAPITaskRunsTheGatesAPIStepAndNoGoTool says why), or takes the one GO_FILES_TOOLS
// holds where it holds one: lint-here's one line, the gate's lint step for this system, and lint's
// two, the lint step for the five systems and the plants step, and ordered-lint's one, the lint step
// for the same five in ordered/. No task but warm, which builds each
// tool one after another and runs none, names golangci-lint through go tool or go run, or names it
// at all: the gate's lint and plants steps are the one way a task runs it.
// internal/cmd/gate's TestTheToolsAreBuiltByGoBuildOAndNeverByGoTool holds the step to the build.
//
// What it costs when this fails: lint, run in two clones at once or beside lint-here on a cold
// cache, runs "DO NOT USE - invalid binary cache entry" as the linter some of the time, and its row
// is red with no line of the tree linted.
func TestTheLintStepsBuildTheirOwnGolangciLintAndRunNoGoTool(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ReplaceAll(string(raw), "\r\n", "\n")
	want := map[string][]string{
		"lint-here": {"- cmd: go run ./internal/cmd/gate lint"},
		"lint": {
			"- cmd: go run ./internal/cmd/gate lint linux darwin windows freebsd netbsd",
			"- cmd: go run ./internal/cmd/gate plants",
		},
		"ordered-lint": {"- cmd: go run ./internal/cmd/gate -C ordered lint linux darwin windows freebsd netbsd"},
	}
	runs := regexp.MustCompile(`\bgo (?:tool|run)\b.*golangci-lint`)
	steps := regexp.MustCompile(`^- cmd: go run \./internal/cmd/gate (?:-C ordered )?(?:lint|plants)\b`)
	for _, m := range regexp.MustCompile(`\n  ([a-z-]+):\n`).FindAllStringSubmatch(file, -1) {
		if m[1] == "warm" {
			continue
		}
		var got []string
		for line := range strings.Lines(taskBlock(t, file, m[1])) {
			l := strings.TrimSpace(line)
			switch {
			case l == "" || strings.HasPrefix(l, "#"):
				continue
			case runs.MatchString(l):
				t.Errorf("task %s runs golangci-lint through go tool or go run, whose program a second go command linking it at once may name while its cache entry is empty:\n%s", m[1], l)
			case strings.Contains(l, "golangci-lint") && !strings.HasPrefix(l, "sources:") && !strings.HasPrefix(l, "desc:"):
				t.Errorf("task %s names golangci-lint outside the gate's lint and plants steps, which build it by go build -o:\n%s", m[1], l)
			case steps.MatchString(l):
				got = append(got, l)
			}
		}
		if !slices.Equal(got, want[m[1]]) {
			t.Errorf("task %s runs the gate's lint and plants steps by %q, and want %q", m[1], got, want[m[1]])
		}
	}
}

// TestLintAndTheAPIGateTakeTheToolsGOFILESTOOLSHolds builds a stand-in program, which says the name
// it was started by and exits 3, as golangci-lint and as apigate into one folder. It then runs task
// lint and task api in a scratch module that holds neither tools/golangci-lint.mod nor
// tools/apigate.mod to build from, with GO_FILES_TOOLS naming that folder: each must say it took
// its tool from there, run the stand-in, and be red at its exit.
//
// What it costs when this fails: CI builds a tool once before the step that runs it (ci-checks.sh
// both, release-prepare.sh apigate), and lint and the API gate build them again regardless, cold and
// inside their timeouts. Beside every other member of the release tier, on macOS's three cores, that
// took lint past its 10-minute timeout, and the tier was red with no line of the tree wrong (run
// 46765442913).
func TestLintAndTheAPIGateTakeTheToolsGOFILESTOOLSHolds(t *testing.T) {
	t.Parallel()
	src := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":  "module standin\n\ngo 1.22\n",
		"main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"path/filepath\"\n)\n\nfunc main() {\n\tfmt.Println(\"the stand-in for \" + filepath.Base(os.Args[0]) + \" ran\")\n\tos.Exit(3)\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	goexe, err := exec.CommandContext(t.Context(), "go", "env", "GOEXE").Output()
	if err != nil {
		t.Fatalf("go env GOEXE, which lint and the API gate add to the tool's name: %v", err)
	}
	exe := strings.TrimSpace(string(goexe))
	tools := t.TempDir()
	for _, tool := range []string{"golangci-lint", "apigate"} {
		build := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(tools, tool+exe), ".") //nolint:gosec // G204: go, and a folder this test made; no shell reads them
		build.Dir = src
		build.Env = append(build.Environ(), "CGO_ENABLED=0", "GOWORK=off")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("building the stand-in for %s: %v\n%s", tool, err, out)
		}
	}
	for _, c := range []struct{ task, tool, says string }{
		{"lint", "golangci-lint", "lint: golangci-lint is "},
		{"api", "apigate", "api: apigate is "},
	} {
		t.Run(c.task, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			taskModule(t, dir, map[string]string{"doc.go": "// Package planted is a package for the tools to read.\npackage planted\n"})
			cmd := taskCmd(t, "--force", c.task)
			cmd.Dir = dir
			cmd.Env = append(cmd.Environ(), "GO_FILES_TOOLS="+tools)
			isolate(cmd)
			out, err := cmd.CombinedOutput()
			took := c.says + tools + "/" + c.tool + exe + ", built before the tier"
			ran := "the stand-in for " + c.tool + exe + " ran"
			if err == nil || !bytes.Contains(out, []byte(took)) || !bytes.Contains(out, []byte(ran)) {
				t.Errorf("task %s with GO_FILES_TOOLS=%s: %v, and want red, saying %q and %q:\n%s", c.task, tools, err, took, ran, out)
			}
		})
	}
}

// saysLine says whether a line of out, its line end trimmed, matches re.
func saysLine(out []byte, re *regexp.Regexp) bool {
	for line := range strings.Lines(string(out)) {
		if re.MatchString(strings.TrimRight(line, "\r\n")) {
			return true
		}
	}
	return false
}

// TestTheReleaseTierAndCIHoldTheSize reads release's commands as go-task would run them, every
// member forced so none is left out as up to date (--dry runs nothing), and wants measure's size
// among them; and the test workflow runs the size member on every pull request: the count is held
// to its ceiling before a pull request lands, not first at the tag. pre-push, the leak tier, holds
// no size.
//
// What it costs when this fails: a pull request takes the module past its ceiling and no gate
// sees it until the release, as main once sat 613 lines past a written ceiling.
func TestTheReleaseTierAndCIHoldTheSize(t *testing.T) {
	t.Parallel()
	cmd := taskCmd(t, "--dry", "--force", "release", "VERSION=v0.0.1")
	isolate(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("task --dry --force release: %v\n%s", err, out)
	}
	if !bytes.Contains(out, []byte("go run ./internal/cmd/measure size")) {
		t.Errorf("task --dry --force release does not run measure size, so a tag can pass a tree past the ceiling:\n%s", out)
	}
	wf, err := os.ReadFile(filepath.Join(".github", "workflows", "test.yml"))
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(".github", "ci", "ci-checks.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(script, []byte("result size member size\n")) ||
		!bytes.Contains(wf, []byte("\"task\":\"ci-checks\"")) {
		t.Error("test.yml hands go-lib no ci-checks extra check, or .github/ci/ci-checks.sh runs no size member, so a pull request lands past the ceiling unseen")
	}
}

// TestAPullRequestHoldsTheChangelogAndAReleaseItsVersion reads Taskfile.yml, its # lines left out,
// and holds changes to the gate's changes step and changelog to its changelog step, each its one
// command, with VERSION given to changelog alone and nothing by which either is skipped or passes a
// red; ci-checks.sh, which test.yml runs on every pull request, to changes; and release-members and
// release-module-members to changelog.
//
// What it costs when this fails: a CHANGELOG.md that changie merge would not write lands, and the
// release tier is red on it at the tag, as v0.41.0's was on one blank line; or a release passes with
// no version named.
func TestAPullRequestHoldsTheChangelogAndAReleaseItsVersion(t *testing.T) {
	t.Parallel()
	read := func(p ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(p...))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	file := read("Taskfile.yml")
	const step, changie = "- cmd: go run ./internal/cmd/gate ", " -- go tool -modfile=tools/changie.mod changie"
	for name, want := range map[string][]string{
		"changes":   {"cmds:", step + "changes" + changie, "timeout: 5m"},
		"changelog": {"env:", `VERSION: "{{.VERSION}}"`, "cmds:", step + "changelog" + changie, "timeout: 10m"},
	} {
		var got []string
		for line := range strings.Lines(taskBlock(t, file, name)) {
			if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, "desc:") {
				got = append(got, l)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("task %s is %q, and want %q", name, got, want)
		}
	}
	if !strings.Contains(read(".github", "ci", "ci-checks.sh"), "\nresult changes member changes\n") ||
		!strings.Contains(read(".github", "workflows", "test.yml"), `"task":"ci-checks"`) {
		t.Error("test.yml hands go-lib no ci-checks extra check, or .github/ci/ci-checks.sh runs no changes member, so a CHANGELOG.md changie would not write lands unseen")
	}
	for _, name := range []string{"release-members", "release-module-members"} {
		deps := regexp.MustCompile(`(?m)^    deps: \[(.*)\]$`).FindStringSubmatch(taskBlock(t, file, name))
		if deps == nil || !slices.Contains(strings.Split(deps[1], ", "), "changelog") {
			t.Errorf("%s has no changelog among its deps %q, so a release goes out with its notes unread", name, deps)
		}
	}
}

// shimSum is the SHA-256 of the pre-push shim of hatch v0.19.3, as that release's `hatch hook shim`
// prints it and its release notes give it. The shim is kept on purpose while tools/hatch.mod pins a
// later hatch: it runs whatever release is pinned. hooks/pre-push and this sum move together, in a
// change of the hook's own.
const shimSum = "a8ce21b0bc10b03e761dc07300efbdcf3705c892cf6a90e576c08858178dd4ea"

// TestThePushTierIsTheLeakTierAlone reads Taskfile.yml and hooks/pre-push: pre-push runs hatch
// leak, with the private-names list named by GRAGAS_NAMES_FILE, then gofmt -l, the two checks the
// shim's hatch runs at a push, and it has no deps, so no test, lint or other member runs. The gofmt
// line is held by its exact text: it prints the files gofmt would change, and keeps gofmt's exit 2
// on a file that does not parse, which test -z of the list alone would pass. And the hook is
// hatch's shim byte for byte, which runs the published hatch release the checked-out tree's
// tools/hatch.mod pins and no other code of the tree's. A branch's pin is its own, so CONTRIBUTING
// has its tools/hatch.mod and tools/hatch.sum read before it is checked out.
// TestThePrePushHookPassesGitsArgumentsAsValues runs the shim.
//
// What it costs when this fails: a push runs the tests again on the pusher's machine, as the tier
// did before CI held them, or a push runs a hook script of the branch's own and not the pinned
// hatch's check.
func TestThePushTierIsTheLeakTierAlone(t *testing.T) {
	t.Parallel()
	tf, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	block := taskBlock(t, string(tf), "pre-push")
	if strings.Contains(block, "deps:") {
		t.Errorf("pre-push has deps, and want hatch leak and gofmt -l alone:\n%s", block)
	}
	var cmds []string
	for line := range strings.Lines(block) {
		if c, ok := strings.CutPrefix(strings.TrimSpace(line), "- cmd: "); ok {
			cmds = append(cmds, c)
		}
	}
	want := []string{
		"go tool -modfile=tools/hatch.mod hatch leak --names-list-env GRAGAS_NAMES_FILE",
		`l=$(gofmt -l .) && { [ -z "$l" ] || { echo "gofmt would change:"; echo "$l"; exit 1; }; }`,
	}
	if !slices.Equal(cmds, want) {
		t.Errorf("pre-push runs %q, and want %q, in that order:\n%s", cmds, want, block)
	}
	hook, err := os.ReadFile(filepath.Join("hooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(hook); hex.EncodeToString(sum[:]) != shimSum {
		t.Errorf("hooks/pre-push has SHA-256 %x, and want hatch's shim, %s", sum, shimSum)
	}
}

// TestWarmBuildsAndRunsNothing holds warm, the named, untimed step before a timed Tag run,
// to building and no test. go-task's dry run of it runs no task but warm, so no
// member, gate or budget step. Its go commands are these and no other, each a set number of
// times: go list -export, which compiles and runs nothing it builds, once for each system vet's
// and build's gate systems lines name and once for each GOOS lint's gate lint line names; go vet
// and go build, once for each system of vet's line and of build's, as those members run them,
// and once more for build's packages on wasip1; go test -c, once, the race build, which builds and
// vets the test binaries and runs none; and go run of the gate's measure step, which links measure
// and gives it no word, so it does nothing, and of its tools step, which builds each tool by go
// tool -n and runs none. No other task names warm, so no tier runs it and none of its time is a
// tier's.
//
// What it costs when this fails: the untimed step runs a test or a gate, so a host's first run of
// the tier, the one that is timed, goes untimed under another name, or a tier pays for the warm-up
// inside its budget. Or warm leaves out a system a member reads, and the timed run builds it.
func TestWarmBuildsAndRunsNothing(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	file := string(raw)
	for _, m := range regexp.MustCompile(`\n  ([a-z-]+):\n`).FindAllStringSubmatch(file, -1) {
		if m[1] == "warm" {
			continue
		}
		for line := range strings.Lines(taskBlock(t, file, m[1])) {
			if l := strings.TrimSpace(line); !strings.HasPrefix(l, "#") && strings.Contains(l, "warm") {
				t.Errorf("task %s names warm: %s", m[1], l)
			}
		}
	}
	vet, build, lint := gateSystems(t, file, "vet", "systems"), gateSystems(t, file, "build", "systems"), gateSystems(t, file, "lint", "lint")
	// Each line warm starts a command with, and how many times, by the systems the members read.
	lines := map[string]int{
		"rm -rf .task/warm": 2,
		"CGO_ENABLED=1 go test -race -c -o .task/warm/ ./...": 1,
	}
	for _, s := range append(append([]string{}, vet...), build...) {
		goos, goarch, _ := strings.Cut(s, "/")
		lines[fmt.Sprintf("GOOS=%s GOARCH=%s go list -export -test -deps ./... > /dev/null", goos, goarch)] = 1
	}
	for _, s := range vet {
		goos, goarch, _ := strings.Cut(s, "/")
		lines[fmt.Sprintf("GOOS=%s GOARCH=%s go vet ./...", goos, goarch)]++
	}
	for _, s := range build {
		goos, goarch, _ := strings.Cut(s, "/")
		lines[fmt.Sprintf("GOOS=%s GOARCH=%s go build ./...", goos, goarch)]++
	}
	wasm := wasmBuild(t, file)
	lines["GOOS=wasip1 GOARCH=wasm "+wasm] = 1
	for _, goos := range lint {
		lines[fmt.Sprintf("GOOS=%s go list -export -test -deps ./... > /dev/null", goos)]++
	}
	listed := 0
	for l := range lines {
		if strings.Contains(l, "go list") {
			listed++
		}
	}
	// Each go command warm may run, whole, and how many times.
	allowed := map[string]int{
		"go list -export -test -deps ./... > /dev/null": listed,
		"go vet ./...":                          len(vet),
		"go build ./...":                        len(build),
		wasm:                                    1,
		"go test -race -c -o .task/warm/ ./...": 1,
		"go run ./internal/cmd/gate measure":    1,
		"go run ./internal/cmd/gate tools":      1,
	}
	cmd := taskCmd(t, "--dry", "warm")
	isolate(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("task --dry warm: %v:\n%s", err, out)
	}
	starts, runs := map[string]int{}, map[string]int{}
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, "task: [") {
			l, ok := strings.CutPrefix(strings.TrimSpace(line), "task: [warm] ")
			if !ok {
				t.Errorf("warm runs another task: %s", line)
			}
			starts[l]++
		}
		for _, g := range regexp.MustCompile(`\bgo [a-z]+.*`).FindAllString(line, -1) {
			if _, ok := allowed[g]; !ok {
				t.Errorf("warm runs %q, which is none of the builds it may run", g)
			}
			runs[g]++
		}
	}
	for l, want := range lines {
		if starts[l] != want {
			t.Errorf("warm starts a command with %q %d times, want %d:\n%s", l, starts[l], want, out)
		}
	}
	for g, want := range allowed {
		if runs[g] != want {
			t.Errorf("warm runs %q %d times, want %d:\n%s", g, runs[g], want, out)
		}
	}
}

// TestBuildNamesThePackagesTheReadmeSaysAreBuiltForWebAssembly holds the WebAssembly row of
// README.md's Platforms to build's go build line for wasip1: the same packages, in its order, and
// the row says they are built, not tested.
//
// What it costs when this fails: the README promises a WebAssembly build of a package that no run
// builds, and the first to see it broken is a program that took it.
func TestBuildNamesThePackagesTheReadmeSaysAreBuiltForWebAssembly(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile("(?m)^\\| WebAssembly \\(`wasip1`\\) \\| wasm \\| (.*): built, not tested \\|$").FindSubmatch(readme)
	if row == nil {
		t.Fatal("README.md's Platforms has no WebAssembly row that says its packages are built, not tested")
	}
	var said []string
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllSubmatch(row[1], -1) {
		said = append(said, "./"+string(m[1]))
	}
	if built := strings.Fields(strings.TrimPrefix(wasmBuild(t, string(file)), "go build ")); !slices.Equal(said, built) {
		t.Errorf("README.md says %q are built for WebAssembly, and task build builds %q", said, built)
	}
}

// wasmBuild is the go build command of the one line of task build that builds for wasip1 on wasm.
func wasmBuild(t *testing.T, file string) string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^ +- cmd: GOOS=wasip1 GOARCH=wasm (go build [^\n]+)$`).FindAllStringSubmatch(taskBlock(t, file, "build"), -1)
	if len(m) != 1 {
		t.Fatalf("task build has %d lines that build for wasip1, and want one", len(m))
	}
	return m[0][1]
}

// gateSystems is the systems of the task's one line that runs the gate's step: what follows
// `go run ./internal/cmd/gate <step>`, up to -- where the line hands the gate a program to run for
// each. vet's and build's are GOOS/GOARCH, by the systems step; lint's are GOOS, by the lint step.
func gateSystems(t *testing.T, file, task, step string) []string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^ +- cmd: go run \./internal/cmd/gate ` + regexp.QuoteMeta(step) + ` ([^\n]+?)(?: -- [^\n]*)?$`)
	m := re.FindAllStringSubmatch(taskBlock(t, file, task), -1)
	if len(m) != 1 {
		t.Fatalf("task %s has %d lines that run the gate's %s step for a list of systems, and want one", task, len(m), step)
	}
	return strings.Fields(m[0][1])
}

// taskBlock is the task name's lines in file, Taskfile.yml's text: from "  <name>:" to the
// next task's line.
func taskBlock(t *testing.T, file, name string) string {
	t.Helper()
	_, rest, ok := strings.Cut(file, "\n  "+name+":\n")
	if !ok {
		t.Fatalf("Taskfile.yml has no task %s", name)
	}
	if i := regexp.MustCompile(`\n  [a-z-]+:\n`).FindStringIndex(rest); i != nil {
		rest = rest[:i[0]+1]
	}
	return rest
}

// releaseTestRuns is the hatch tests lines of release's commands as go-task would run them (--dry
// runs nothing), --force making it run every member, with env added to the environment; and the
// whole dry run, for what else it runs.
func releaseTestRuns(t *testing.T, env ...string) (runs []string, out []byte) {
	t.Helper()
	return taskTestRuns(t, "release", env...)
}

// taskTestRuns is releaseTestRuns for any task.
func taskTestRuns(t *testing.T, task string, env ...string) (runs []string, out []byte) {
	t.Helper()
	cmd := taskCmd(t, "--dry", "--force", task, "VERSION=v0.0.1")
	isolate(cmd)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("task --dry --force %s: %v\n%s", task, err, out)
	}
	for line := range strings.Lines(string(out)) {
		if strings.Contains(line, "hatch tests --timeout") {
			runs = append(runs, line)
		}
	}
	return runs, out
}

// TestTheReleaseTierRunsEveryTestUncachedAndShuffled reads release's commands as go-task would run
// them, with TEST_CACHE=used and RACE_EXIT_SLEEP=none in the environment, as a caller could set
// them: release runs the tests once, every test, in a random order and never from go test's cache,
// with no -skip or -run and the race detector's exit sleep as it is, and runs govulncheck. It reads
// it for linux/amd64, which has a race detector, and for windows/arm64, which has none, so it finds
// the run by hatch's own line and not by -race. No tier runs the tests otherwise: pre-push is the
// leak tier and runs none.
//
// What it costs when this fails: release reports a package from the cache, or in one order, or
// leaves a test out, and a tag ships a test that passes only once or only in the order it was
// written; or a race only a goroutine left running after its test makes goes unseen; or release
// drops the vulnerability check; or the test goes red on windows-11-arm for a run it cannot find.
func TestTheReleaseTierRunsEveryTestUncachedAndShuffled(t *testing.T) {
	t.Parallel()
	for _, system := range []string{"linux/amd64", "windows/arm64"} {
		goos, goarch, _ := strings.Cut(system, "/")
		t.Run(system, func(t *testing.T) {
			t.Parallel()
			runs, out := releaseTestRuns(t, "TEST_CACHE=used", "RACE_EXIT_SLEEP=none", "GOOS="+goos, "GOARCH="+goarch)
			if len(runs) != 1 {
				t.Fatalf("task --dry --force release names %d test runs, and want its test member's one:\n%s", len(runs), out)
			}
			run := runs[0]
			for _, want := range []string{"-shuffle=on", "-count=1"} {
				if !strings.Contains(run, want) {
					t.Errorf("release runs the tests without %s:\n%s", want, run)
				}
			}
			for f := range strings.FieldsSeq(run) {
				for _, not := range []string{"-skip", "-run", "-test.skip", "-test.run", "--skip", "--run"} {
					if f == not || strings.HasPrefix(f, not+"=") {
						t.Errorf("release runs the tests with %s, and want every test:\n%s", f, run)
					}
				}
			}
			if bytes.Contains(out, []byte("atexit_sleep_ms=0")) {
				t.Errorf("release runs the tests with no race exit sleep:\n%s", out)
			}
			if !bytes.Contains(out, []byte("govulncheck ./...")) {
				t.Errorf("task --dry --force release does not run govulncheck:\n%s", out)
			}
		})
	}
}

// buildsOrFetches marks a command of Taskfile.yml that builds a tool or the module, builds for a
// system, or downloads modules: a go command that does, and changie through go build.
var buildsOrFetches = regexp.MustCompile(`\bgo (?:tool|run|build|vet|test|list|mod)\b|\bgo -C\b`)

// TestAReleaseCommandThatBuildsOrFetchesHasATimeoutThatGuardsAHang holds every command of each
// release member, of tidy and verify, which run before them, and release's start step, that builds a
// tool, builds for a system or downloads modules to a timeout of 10 minutes or more. The members are
// read from release-members' deps, so a member added there is held too, and each must have at least one
// such command with a timeout. A cold CI runner builds each tool and fetches the module graph from
// nothing, and go-socket's first release-tier run failed its API check on a timeout of 2 minutes
// there; the Mac's budget, in gate/budgets.yaml, judges speed.
//
// What it costs when this fails: a release-tier run fails a member on a cold runner for being
// slow, with nothing hung, and a tag waits on a rerun.
func TestAReleaseCommandThatBuildsOrFetchesHasATimeoutThatGuardsAHang(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ReplaceAll(string(raw), "\r\n", "\n")
	deps := regexp.MustCompile(`(?m)^  release-members:\n    internal: true\n    deps: \[(.*)\]$`).FindStringSubmatch(file)
	if deps == nil {
		t.Fatal("Taskfile.yml has no release-members with a deps line of the shape the test reads")
	}
	// A dep with vars, as {task: test, vars: {...}}, stands for its task.
	list := regexp.MustCompile(`\{task: ([a-z-]+), vars: \{[^}]*\}\}`).ReplaceAllString(deps[1], "$1")
	names := strings.Split(list, ", ")
	if len(names) < 10 {
		t.Fatalf("release-members' deps read as %q, and want every member", names)
	}
	timeout := regexp.MustCompile(`\n\s+timeout: (\d+)(m|s)\n?`)
	// buildsNothing is each release member none of whose commands builds or fetches, and why. None
	// is now: fmt and secrets, which once ran gofmt and git alone, run the gate's step by go run,
	// which builds it.
	buildsNothing := map[string]string{}
	for _, name := range append(names, "tidy", "verify", "release") {
		if !regexp.MustCompile(`^[a-z-]+$`).MatchString(name) {
			t.Fatalf("release-members' deps hold %q, which the test cannot read as a task", name)
		}
		held := 0
		// Each item of the task's list (a cmd, a for:, a task:) runs one command.
		for item := range strings.SplitSeq(taskBlock(t, file, name), "\n      - ") {
			m := timeout.FindStringSubmatch(item)
			if m == nil || !buildsOrFetches.MatchString(item) && !strings.Contains(item, "step=start") {
				continue
			}
			held++
			if n, _ := strconv.Atoi(m[1]); m[2] != "m" || n < 10 {
				t.Errorf("%s has a command with a timeout of %s%s, and want 10m or more: it guards a hang, not speed:\n%s", name, m[1], m[2], strings.TrimSpace(item))
			}
		}
		why, exempt := buildsNothing[name]
		switch {
		case held == 0 && !exempt:
			t.Errorf("%s has no command with a timeout that builds or fetches, and want one", name)
		case held != 0 && exempt:
			t.Errorf("%s is listed as building nothing (%s), and has a command that builds or fetches", name, why)
		}
	}
}

// TestTheReleaseSplitIsReleasesMembers holds the split release-tier.yml runs on ubuntu-latest,
// Windows and macOS to the tier it stands for: test, release-static's members and release-module's
// members are exactly release-members' but lint, each once; test-part-1's packages and test-part-2's
// are release's, each once; ubuntu-24.04-arm runs release whole and no part of it, and no other system
// runs release; and each of the other four runs test (or both its parts), release-static and
// release-module, each once. lint lints every system it names, which answers the same on any host,
// so it runs once, in release whole, and in no part. A job that runs test, a part of it or release
// has prepare.sh, never release-prepare.sh, which tells prepare.sh to build none of the tests' tools.
// Beside them each system runs ordered, once, and ubuntu-latest ordered-lint: the checks of the module
// in ordered/, which none of release's members enters.
//
// What it costs when this fails: a member added to release runs on ubuntu-24.04-arm alone, or a
// system loses a part of the tier, or a package added to the module is not tested on Windows, and a
// tag is released on a tier that did not run there; or lint runs in release-static again, which
// on macos-latest ran past CI's 10-minute cap (run 49787041711), or lint runs nowhere; or release
// runs whole on ubuntu-latest again, 30 s short of that cap (run 51189018020); or the tests build
// their tools inside a test, beside every other test's load.
func TestTheReleaseSplitIsReleasesMembers(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ReplaceAll(string(raw), "\r\n", "\n")
	deps := func(name string) []string {
		m := regexp.MustCompile(`(?m)^  ` + name + `:\n    internal: true\n    deps: \[([a-z, -]*)\]$`).FindStringSubmatch(file)
		if m == nil {
			t.Fatalf("Taskfile.yml has no %s with a deps line of the shape the test reads", name)
		}
		return strings.Split(m[1], ", ")
	}
	want := deps("release-members")
	got := append([]string{"test"}, deps("release-static-members")...)
	got = append(got, deps("release-module-members")...)
	if slices.Contains(got, "lint") {
		t.Errorf("a part runs lint, which runs once, in release whole")
	}
	got = append(got, "lint")
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("test, release-static, release-module and lint run %q, and want release's members %q, each once", got, want)
	}

	wf, err := os.ReadFile(filepath.Join(".github", "workflows", "release-tier.yml"))
	if err != nil {
		t.Fatal(err)
	}
	// Each job of the workflow (proof, and tests) has its prepare line and, after it, its
	// extra-checks line; the systems' tasks are read across them all.
	lines := regexp.MustCompile(`(?m)^      (prepare|extra-checks): '?(.*?)'?\r?$`).FindAllSubmatch(wf, -1)
	runs := map[string][]string{}
	prepare := ""
	for _, line := range lines {
		if string(line[1]) == "prepare" {
			prepare = string(line[2])
			continue
		}
		var checks []struct {
			Task    string   `json:"task"`
			Systems []string `json:"systems"`
		}
		if err := json.Unmarshal(line[2], &checks); err != nil {
			t.Fatalf("release-tier.yml's extra-checks %s: %v", line[2], err)
		}
		for _, c := range checks {
			script := ".github/ci/prepare.sh"
			if c.Task == "release-static" || c.Task == "release-module" {
				script = ".github/ci/release-prepare.sh"
			}
			if prepare != script {
				t.Errorf("release-tier.yml runs %s after %q, and wants %s", c.Task, prepare, script)
			}
			for _, s := range c.Systems {
				runs[s] = append(runs[s], c.Task)
			}
		}
		prepare = "" // the next job's extra-checks line has its own
	}
	systems := []string{"ubuntu-latest", "ubuntu-24.04-arm", "windows-latest", "windows-11-arm", "macos-latest"}
	for s, tasks := range runs {
		if !slices.Contains(systems, s) {
			t.Errorf("release-tier.yml runs %q on %s, and want the tier on %q alone", tasks, s, systems)
		}
	}
	for _, s := range systems {
		tasks := slices.Sorted(slices.Values(runs[s]))
		if s == "ubuntu-24.04-arm" {
			if !slices.Equal(tasks, []string{"ordered", "release"}) {
				t.Errorf("release-tier.yml runs %q on %s, and want ordered and release whole, the one task of the root's that runs lint", tasks, s)
			}
			continue
		}
		ordered := []string{"ordered"}
		if s == "ubuntu-latest" {
			ordered = append(ordered, "ordered-lint")
		}
		if !slices.Equal(tasks, append(slices.Clone(ordered), "release-module", "release-static", "test")) &&
			!slices.Equal(tasks, append(slices.Clone(ordered), "release-module", "release-static", "test-part-1", "test-part-2")) {
			t.Errorf("release-tier.yml runs %q on %s, and want test (or test-part-1 and test-part-2), release-static, release-module and %q, each once", tasks, s, ordered)
		}
	}

	// The packages each run names, as go list expands them.
	packages := func(task string) []string {
		runs, out := taskTestRuns(t, task)
		if len(runs) != 1 {
			t.Fatalf("task --dry --force %s runs hatch tests %d times, and want once:\n%s", task, len(runs), out)
		}
		_, pats, ok := strings.Cut(strings.TrimSpace(runs[0]), " -timeout=18m ")
		if !ok {
			t.Fatalf("task %s runs hatch tests with no -timeout=18m before its packages:\n%s", task, runs[0])
		}
		cmd := exec.CommandContext(t.Context(), "go", append([]string{"list"}, strings.Fields(pats)...)...) //nolint:gosec // G204: go list, and the patterns the Taskfile spells out; no shell reads them
		// Apart from the list: with a module not in the cache, go says there that it downloads it.
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		list, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list %s, for task %s: %v\n%s", pats, task, err, stderr.String())
		}
		return strings.Fields(string(list))
	}
	want = packages("release")
	got = append(packages("test-part-1"), packages("test-part-2")...)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("test-part-1 and test-part-2 test %q, and want release's packages %q, each once", got, want)
	}
}

// TestTheOrderedModuleHasEachCheckAndCIRunsThem reads Taskfile.yml's tasks for the module in ordered/,
// their # lines left out, and holds each to its one command, the gate's step with -C ordered, vet, build
// and lint for the systems the root's name; ordered to tidy, then every member; none to sources:, so none
// skips; and test.yml to ordered and to both modules, ci-checks.sh to ordered-lint, and daily.yml to
// the module. TestTheReleaseSplitIsReleasesMembers holds the release tier's runs.
//
// What it costs when this fails: ./... at the root enters no module below it, so a check of ordered
// that is dropped, or that reads the root instead, leaves its packages held by nothing, and green.
func TestTheOrderedModuleHasEachCheckAndCIRunsThem(t *testing.T) {
	t.Parallel()
	read := func(p ...string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(p...))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	file := read("Taskfile.yml")
	const step = "- cmd: go run ./internal/cmd/gate -C ordered "
	want := map[string][]string{
		"ordered":           {step + "tidy", "- task: ordered-members"},
		"ordered-members":   nil,
		"ordered-vet":       {step + "systems " + strings.Join(gateSystems(t, file, "vet", "systems"), " ") + " -- go vet ./..."},
		"ordered-build":     {step + "systems " + strings.Join(gateSystems(t, file, "build", "systems"), " ") + " -- go build ./..."},
		"ordered-test":      {step + "test -- go tool -modfile=tools/hatch.mod hatch tests --timeout 8m30s --red-when failed,none-ran,any-skipped --green-word green --red-word red {{.RACE}} -shuffle=on -count=1 -timeout=8m ./..."},
		"ordered-api":       {step + "api"},
		"ordered-vuln":      {step + "run -- go tool -modfile=tools/govulncheck.mod govulncheck ./..."},
		"ordered-licenses":  {step + "run -- go tool -modfile=tools/go-licenses.mod go-licenses check ./... --allowed_licenses=Apache-2.0,BSD-2-Clause,BSD-3-Clause,MIT"},
		"ordered-changelog": {step + "changelog -- go tool -modfile=tools/changie.mod changie"},
		"ordered-lint":      {step + "lint " + strings.Join(gateSystems(t, file, "lint", "lint"), " ")},
	}
	var members []string
	for name, lines := range want {
		if name != "ordered" && name != "ordered-members" && name != "ordered-lint" {
			members = append(members, name)
		}
		var got []string
		for line := range strings.Lines(taskBlock(t, file, name)) {
			switch l := strings.TrimSpace(line); {
			case strings.HasPrefix(l, "- "):
				got = append(got, l)
			case strings.HasPrefix(l, "sources:"), strings.HasPrefix(l, "status:"), strings.HasPrefix(l, "if:"), strings.HasPrefix(l, "ignore_error:"):
				t.Errorf("task %s holds %q, by which it can skip or pass a red", name, l)
			}
		}
		if !slices.Equal(got, lines) {
			t.Errorf("task %s runs %q, and want %q", name, got, lines)
		}
	}
	for _, m := range regexp.MustCompile(`\n  (ordered[a-z-]*):\n`).FindAllStringSubmatch(file, -1) {
		if _, ok := want[m[1]]; !ok {
			t.Errorf("Taskfile.yml has the task %s, which this test does not hold", m[1])
		}
	}
	deps := regexp.MustCompile(`(?m)^    deps: \[(.*)\]$`).FindStringSubmatch(taskBlock(t, file, "ordered-members"))
	if deps == nil {
		t.Fatal("ordered-members has no deps line of the shape the test reads")
	}
	got := strings.Split(deps[1], ", ")
	slices.Sort(got)
	slices.Sort(members)
	if !slices.Equal(got, members) {
		t.Errorf("ordered-members runs %q, and want each of %q", got, members)
	}

	for _, c := range []struct{ file, line string }{
		{"workflows/test.yml", "\n      modules: '[\".\", \"ordered\"]'\n"},
		{"workflows/test.yml", "{\"task\":\"ordered\",\"timeout\":10,\"paths\":[\"**\"]}"},
		{"workflows/release-tier.yml", "\n      modules: '[\".\", \"ordered\"]'\n"},
		{"workflows/daily.yml", "\n      modules: '[\".\", \"ordered\", \"tools/taskfile\"]'\n"},
		{"ci/ci-checks.sh", "\nresult ordered-lint member ordered-lint\n"},
	} {
		if !strings.Contains(read(".github", filepath.FromSlash(c.file)), c.line) {
			t.Errorf(".github/%s does not hold %q, so a run there leaves out the module in ordered/", c.file, strings.TrimSpace(c.line))
		}
	}
}

// TestVerifyRunsAloneAfterTidyAndItsDownloads holds tidy, then verify, to one place each in release
// and in release-module, the two steps before their members, and to no list of deps, so nothing runs
// beside either; and verify's lines after its desc to the list of tools/'s modfiles, go mod download,
// the same for each of that list, then go mod verify, with nothing more, so no status:, sources: or
// ignore_error: skips or softens it.
//
// What it costs when this fails: go mod verify runs beside a member that downloads modules, and on
// Windows fails on a zip that member holds, so a release tier is red with nothing wrong; or it runs
// before the download, finds an empty cache, and passes having checked nothing; or tidy runs after
// the download, which repairs go.mod, go.sum and the modfiles in place, and passes on files the
// commit does not hold.
func TestVerifyRunsAloneAfterTidyAndItsDownloads(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, name := range []string{"release", "release-module"} {
		if want := tidyThenVerify + "      - task: " + name + "-members\n"; !strings.Contains(taskBlock(t, file, name), want) {
			t.Errorf("%s does not run tidy, then verify, in the two steps before its members, and want:\n%s", name, want)
		}
	}
	for _, name := range []string{"tidy", "verify"} {
		if n := len(regexp.MustCompile(`\btask: `+name+`\b`).FindAllString(file, -1)); n != 2 {
			t.Errorf("Taskfile.yml calls %s %d times, and want 2, release's and release-module's", name, n)
		}
	}
	for _, line := range regexp.MustCompile(`(?m)^    deps: .*\b(?:tidy|verify)\b.*$`).FindAllString(file, -1) {
		t.Errorf("tidy or verify is among deps, which run side by side: %s", strings.TrimSpace(line))
	}

	want := `    vars:
      MODFILES:
        sh: printf '%s ' tools/*.mod
    cmds:
      - cmd: go mod download
        timeout: 10m
      - for: { var: MODFILES }
        cmd: go mod download -modfile='{{.ITEM}}'
        timeout: 10m
      - cmd: go mod verify
        timeout: 10m`
	desc, got, _ := strings.Cut(taskBlock(t, file, "verify"), "\n")
	got, _, _ = strings.Cut(got, "\n\n")
	if !strings.HasPrefix(desc, "    desc: ") || got != want {
		t.Errorf("verify is\n%s\n%s\nand want its desc, then these lines alone, the download first and every modfile of tools/ in it:\n%s", desc, got, want)
	}
}

// TestTheTestRunHasItsLimits reads the test member's one cmd in Taskfile.yml, and release's run of
// hatch tests as go-task would run it. The member has one cmd, with no if:, and release runs
// hatch tests once, with go test's -timeout at 18m, hatch's --timeout at 18m30s and the cmd's
// timeout: at 20m: go test's limit under hatch's and hatch's under the cmd's, so a hang is
// reported by go test, with every goroutine's stack, before either kills the run.
//
// What it costs when this fails: a release-tier run on a hosted runner is killed with nothing hung,
// as windows-latest's was at 9m30s in go-files' run 46584294988, and a tag waits on a rerun; or
// hatch kills a hung run before go test names the test.
func TestTheTestRunHasItsLimits(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ReplaceAll(string(raw), "\r\n", "\n")
	timeout := regexp.MustCompile(`\n\s+timeout: (\S+)\n?`)
	var limits []string
	for item := range strings.SplitSeq(taskBlock(t, file, "test"), "\n      - ") {
		if !strings.HasPrefix(item, "cmd:") {
			continue
		}
		if strings.Contains(item, "\n        if: ") {
			t.Errorf("the test member has a cmd with an if:, and want its one cmd to run always:\n%s", item)
		}
		m := timeout.FindStringSubmatch(item)
		if m == nil {
			t.Fatalf("the test member has a cmd with no timeout:, and want one:\n%s", item)
		}
		limits = append(limits, m[1])
	}
	if len(limits) != 1 {
		t.Fatalf("the test member has %d cmds with the timeouts %v, and want one", len(limits), limits)
	}
	runs, out := releaseTestRuns(t)
	if len(runs) != 1 {
		t.Fatalf("task --dry --force release runs hatch tests %d times, and want once:\n%s", len(runs), out)
	}
	h := regexp.MustCompile(`hatch tests --timeout (\S+) `).FindStringSubmatch(runs[0])
	g := regexp.MustCompile(` -timeout=(\S+) `).FindStringSubmatch(runs[0])
	if h == nil || g == nil {
		t.Fatalf("release runs hatch tests with no --timeout or no -timeout= the test reads:\n%s", runs[0])
	}
	got := [3]string{g[1], h[1], limits[0]}
	if want := [3]string{"18m", "18m30s", "20m"}; got != want {
		t.Errorf("the test run has go test's -timeout %s, hatch's --timeout %s and its cmd's timeout: %s, and want %s, %s and %s, each under the next", got[0], got[1], got[2], want[0], want[1], want[2])
	}
}

// TestTheTestsRaceWhereGoHasARaceDetector holds the test member's race flag, in release, to Go's
// own answer, from go-task's dry run, which runs nothing: for a system with a race detector,
// linux/amd64, the run has -race; for one with none, windows/arm64, the run has no -race; and go
// list failing for any other reason, a bad GOFLAGS here, stops the task with what go said, never
// dropping -race. That run is for linux/amd64, which has a race detector: for a system with none,
// go list says so before it reads GOFLAGS. The run is the gate's test step, which a dry run does
// not start, so the line a run without -race says, and why, is held by internal/cmd/gate's
// TestTheTestStepSaysWhereItRunsWithoutRace.
//
// What it costs when this fails: release goes red at every run on windows-11-arm, where go test
// refuses -race, and every pull request's CI run with it; a run without the race detector says
// nothing of it; or a broken toolchain drops the race detector on a system that has one.
func TestTheTestsRaceWhereGoHasARaceDetector(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		goos, goarch string
		race         bool
	}{
		{"linux", "amd64", true},
		{"windows", "arm64", false},
	} {
		t.Run(c.goos+"/"+c.goarch, func(t *testing.T) {
			t.Parallel()
			runs, out := releaseTestRuns(t, "GOOS="+c.goos, "GOARCH="+c.goarch)
			if len(runs) != 1 {
				t.Fatalf("task --dry --force release runs hatch tests %d times, and want once:\n%s", len(runs), out)
			}
			if has := slices.Contains(strings.Fields(runs[0]), "-race"); has != c.race {
				t.Errorf("release's hatch tests runs with -race: %v, and want %v: %s", has, c.race, runs[0])
			}
			if !strings.Contains(runs[0], "go run ./internal/cmd/gate test -- ") {
				t.Errorf("release runs hatch tests through no gate test step, which says a run without -race: %s", runs[0])
			}
		})
	}
	t.Run("GOFLAGS=-mod=bogus", func(t *testing.T) {
		t.Parallel()
		cmd := taskCmd(t, "--dry", "test")
		isolate(cmd)
		cmd.Env = append(cmd.Env, "GOOS=linux", "GOARCH=amd64", "GOFLAGS=-mod=bogus")
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "-mod=bogus") {
			t.Errorf("task --dry test with go list failing: %v, and did not stop with go's line:\n%s", err, out)
		}
	})
}

// TestTheHooksTaskArmsTheClone holds the hooks task to hatch hook arm and hooks-armed to hatch hook
// armed, each alone, with the hatch tools/hatch.mod pins, and Taskfile.yml to no git config of
// core.hooksPath of its own. arm installs origin/main's hooks folder into the clone's git dir and
// never reads the work tree; hatch's own tests hold what it installs and what armed proves.
//
// What it costs when this fails: a hooks task that points core.hooksPath at the tree's hooks folder
// runs whatever hook the checked-out branch holds, so a branch chooses its own check at a push, and
// the next arm finds a hooks path it does not own.
func TestTheHooksTaskArmsTheClone(t *testing.T) {
	t.Parallel()
	tf, err := os.ReadFile("Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	for task, want := range map[string]string{
		"hooks":       "go tool -modfile=tools/hatch.mod hatch hook arm",
		"hooks-armed": "go tool -modfile=tools/hatch.mod hatch hook armed",
	} {
		block := taskBlock(t, string(tf), task)
		var cmds []string
		for line := range strings.Lines(block) {
			line = strings.TrimSpace(line)
			if c, ok := strings.CutPrefix(line, "- cmd: "); ok {
				cmds = append(cmds, c)
			} else if c, ok := strings.CutPrefix(line, "- "); ok {
				cmds = append(cmds, c)
			}
		}
		if !slices.Equal(cmds, []string{want}) || strings.Contains(block, "deps:") {
			t.Errorf("%s runs %q, and want %q alone, with no deps:\n%s", task, cmds, want, block)
		}
	}
	if strings.Contains(string(tf), "git config core.hooksPath") {
		t.Error("Taskfile.yml runs git config core.hooksPath; hatch hook arm alone sets it, to the install in the git dir")
	}
}

// TestThePrePushHookIsCommittedExecutable fails when git holds hooks/pre-push in a mode other than
// 100755. git runs a hook from core.hooksPath only where the file may be executed, so a clone that
// checks out a hook of mode 100644 runs no hook at a push, and says nothing. Where git reads no
// repository here, a tree from the module cache or a tarball, nothing is held, and it passes.
func TestThePrePushHookIsCommittedExecutable(t *testing.T) {
	t.Parallel()
	repo := exec.CommandContext(t.Context(), "git", "rev-parse", "--git-dir")
	isolate(repo)
	if out, err := repo.CombinedOutput(); err != nil {
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			t.Logf("git reads no repository here, so it holds no hook: %s", bytes.TrimSpace(out))
			return
		}
		t.Fatalf("git rev-parse --git-dir: %v", err)
	}
	ls := exec.CommandContext(t.Context(), "git", "ls-files", "--stage", "--", "hooks/pre-push")
	isolate(ls)
	out, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files --stage -- hooks/pre-push: %v", err)
	}
	if mode, _, _ := strings.Cut(string(out), " "); mode != "100755" {
		t.Fatalf("git holds hooks/pre-push as %q, and want mode 100755, so a clone runs it at a push:\n%s", mode, out)
	}
}

// TestTheHooksFolderHoldsPrePushAlone fails when the hooks folder holds anything but pre-push, in
// git or on disk. `task hooks` (hatch hook arm) installs every hook origin/main has in that folder,
// so once a hooks/post-checkout, post-merge, post-rewrite or pre-commit reached main, it would run
// its code at a checkout, a merge or a rebase in every clone armed after. CI runs this test, so a
// pull request that adds such a file is red there before it reaches main. Where git reads no
// repository here, a tree from the module cache or a tarball, git holds nothing and only the folder
// is read.
func TestTheHooksFolderHoldsPrePushAlone(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir("hooks")
	if err != nil {
		t.Fatalf("read the hooks folder: %v", err)
	}
	var onDisk []string
	for _, e := range entries {
		onDisk = append(onDisk, e.Name())
	}
	if len(onDisk) != 1 || onDisk[0] != "pre-push" {
		t.Errorf("the hooks folder holds %q, and want pre-push alone: git runs every hook there, as the tree has it", onDisk)
	}
	repo := exec.CommandContext(t.Context(), "git", "rev-parse", "--git-dir")
	isolate(repo)
	if out, err := repo.CombinedOutput(); err != nil {
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			t.Logf("git reads no repository here, so it holds no hook: %s", bytes.TrimSpace(out))
			return
		}
		t.Fatalf("git rev-parse --git-dir: %v", err)
	}
	ls := exec.CommandContext(t.Context(), "git", "ls-files", "-z", "--", "hooks")
	isolate(ls)
	out, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files -z -- hooks: %v", err)
	}
	held := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(held) != 1 || held[0] != "hooks/pre-push" {
		t.Errorf("git holds %q in the hooks folder, and want hooks/pre-push alone: git runs every hook there, as the tree has it", held)
	}
}

// TestThePushTierRefusesANameOnTheListAndAPushWithoutTheList runs pre-push's command, hatch leak as
// tools/hatch.mod pins it, in a planted repository whose main is its first commit: a commit on top
// that adds a word on a private-names list made for the test is refused, naming the place and
// never the word; the same commit with the list's variable unset is refused as a check that could
// not run; and a commit that adds no listed word passes. The list holds a made-up word alone.
//
// What it costs when this fails: a push that names someone on the private list leaves for a public
// repository, or a push from a machine without the list goes out unread.
func TestThePushTierRefusesANameOnTheListAndAPushWithoutTheList(t *testing.T) {
	t.Parallel()
	const word = "zebrafinchnobody"
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	list := filepath.Join(root, "names.txt")
	if err := os.WriteFile(list, []byte("# made for this test: no real name\n"+word+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitleaksMod, err := os.ReadFile(filepath.Join("tools", "gitleaks.mod"))
	if err != nil {
		t.Fatal(err)
	}
	gitleaksSum, err := os.ReadFile(filepath.Join("tools", "gitleaks.sum"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":             "module example.invalid/planted\n\ngo 1.27.4\n",
		"planted.go":         "// Package planted is a module for the push tier's test.\npackage planted\n",
		"tools/gitleaks.mod": string(gitleaksMod),
		"tools/gitleaks.sum": string(gitleaksSum),
	}
	for name, body := range files {
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(msg string) {
		t.Helper()
		git(t, repo, exec.CommandContext(t.Context(), "git", "add", "-A"))
		git(t, repo, exec.CommandContext(t.Context(), "git", "-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", msg)) //nolint:gosec // G204: git, with literal flags and a message of the test's own
	}
	git(t, root, exec.CommandContext(t.Context(), "git", "init", "-q", repo)) //nolint:gosec // G204: git, with a folder of the test's own
	commit("the planted module")
	git(t, repo, exec.CommandContext(t.Context(), "git", "update-ref", "refs/remotes/origin/main", "HEAD"))
	hatchMod, err := filepath.Abs(filepath.Join("tools", "hatch.mod"))
	if err != nil {
		t.Fatal(err)
	}
	leak := func(env ...string) (int, string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", "tool", "-modfile="+hatchMod, "hatch", "leak", "--names-list-env", "SI_TEST_NAMES") //nolint:gosec // G204: go tool, with the tree's own pin
		cmd.Dir = repo
		isolate(cmd)
		// Cgo off, as Taskfile.yml's env has it: the hatch and the gitleaks pushToolBuilds names.
		cmd.Env = append(append(cmd.Env, "CGO_ENABLED=0"), env...)
		out, err := cmd.CombinedOutput()
		t.Logf("hatch leak (%v):\n%s", env, out)
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			return exit.ExitCode(), string(out)
		} else if err != nil {
			t.Fatalf("hatch leak: %v:\n%s", err, out)
		}
		return 0, string(out)
	}
	if err := os.WriteFile(filepath.Join(repo, "planted.go"), []byte("// Package planted is a module for the push tier's test.\npackage planted\n\n// Clean is a line that names no one.\nconst Clean = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commit("a line that names no one")
	if code, out := leak("SI_TEST_NAMES=" + list); code != 0 {
		t.Fatalf("a push that adds no listed word: exit %d, and want 0:\n%s", code, out)
	}
	if err := os.WriteFile(filepath.Join(repo, "planted.go"), []byte("// Package planted is a module for the push tier's test.\npackage planted\n\n// Clean is a line that names no one.\nconst Clean = 1\n\n// Named is "+word+".\nconst Named = 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commit("a line that names one")
	code, out := leak("SI_TEST_NAMES=" + list)
	if code != 1 || !strings.Contains(out, "a name on the private list") {
		t.Errorf("a push that adds a listed word: exit %d, and want 1, saying a name on the private list:\n%s", code, out)
	}
	if strings.Contains(out, word) {
		t.Errorf("hatch leak printed the listed word itself:\n%s", out)
	}
	if code, out := leak(); code != 2 {
		t.Errorf("a push with the list's variable unset: exit %d, and want 2, a check that could not run:\n%s", code, out)
	}
}
