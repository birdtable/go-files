// Command gate is the Go each task of Taskfile.yml calls where it once had shell: a step for each
// piece of logic a task holds, so go-task's shell runs one program with its arguments and nothing
// else, on every system alike, and testkit's Taskfile lint (tools/taskfile) finds no pipe, loop,
// redirection, utility or /tmp path to refuse. A task runs it as
//
//	go run ./internal/cmd/gate [-C ordered] <step> [flags] [<systems>] [-- <program and its arguments>]
//
// With -C ordered, a step that reads one module (api, changelog, changes, lint, run, systems, test
// and tidy) reads the module of its own in the folder ordered and not the root's, as a pattern such
// as ./... at the root names no package of it. The step still starts at the tree's root, where
// tools/ is: a tool is built or found there, and then runs in the module's folder. Every other step
// reads the whole tree, and refuses -C.
//
// The steps, each named for the task or the part of one it holds:
//
//   - fmt: gofmt -l . lists nothing, and gofmt itself does not fail.
//   - systems <GOOS/GOARCH...> -- <program>: the program run once for each system, all at once,
//     GOOS and GOARCH set (vet, build); red where any run fails.
//   - tools: go tool -n for each tool tools/*.mod pins, with cgo off and then on (warm).
//   - measure: internal/cmd/measure built by go run and given no word, which it says it wants (warm).
//   - lint [<GOOS...>]: golangci-lint built by go build -o into the run's own folder, then run for
//     each system given, all at once, or once for this system where none is (lint-here), reporting
//     the lines changed since lintFrom.
//   - plants: the layer rows and the pipe-by-path row of .golangci.yml, each held by plants in a
//     scratch module that the linter must report (lint).
//   - tidy: go.mod and each tool's modfile are tidy, tools/hatch.mod and tools/gragas.mod each
//     tidied alone, and the module graph requires go-testkit and reaches no go-proc. With -C ordered,
//     that module's go.mod alone. Neither module's graph holds the other.
//   - history: the tree has a history of its own for gitleaks to scan (secrets).
//   - changelog -- <changie>: CHANGELOG.md is what changie merge writes, and VERSION has its notes,
//     or, where VERSION is the other module's, changie reads each unreleased change file.
//   - changes -- <changie>: CHANGELOG.md is what changie merge writes, and changie reads each
//     unreleased change file, whatever VERSION is: what of changelog a pull request is held to.
//   - run -- <program>: the program, run in the module's folder (ordered-vuln, ordered-licenses).
//   - test -- <hatch tests>: the tests with cgo on, go test's stream kept in build/ and printed
//     and removed on a green, kept and read by internal/cmd/testred on a red (test).
//   - api: go-testkit's apigate, built by go build -o from tools/apigate.mod into the run's own
//     folder, run with -before-head over the exported surface (api).
//   - gragas: gragas, built by go build -o from tools/gragas.mod into the run's own folder, fetches
//     the rulebook release .gragas/pin.yaml names and checks the tree against it, with a settings
//     file and state and cache folders of the run's own that name golangci-lint as lint builds it
//     (gragas).
//
// Each line it says keeps the text the task's shell said before it, so a reader of a red run, and a
// test that holds a task to its line, reads the same words. It starts each program with the gate's
// own environment and the variables the step names added, and passes the program's output through.
// The exit code is the failed program's own, or 1 where a check fails, and 2 for a step or a flag it
// does not take; go run itself then exits 1 and says the code. A folder a step makes is made by
// os.MkdirTemp, in the account's temporary folder, and removed when the step ends.
//
// It imports the standard library alone and opens no socket. Its shape is go-socket's
// internal/cmd/gate.
package main

import (
	"context"
	"os"
)

// main runs the step its arguments name, and exits with the step's code.
func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}
