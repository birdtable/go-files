# Contributing

Issues and pull requests are welcome. For a security problem, please read [SECURITY.md](SECURITY.md)
first: those are reported privately, never in an issue.

## Issues

- **A bug:** the go-files version, the Go version, the system, and the shortest program that shows
  it. The [bug form](.github/ISSUE_TEMPLATE/bug.yml) asks for each.
- **A feature:** what your program is trying to do, not only the API you would like. The
  [feature form](.github/ISSUE_TEMPLATE/feature.yml) asks for it.

## Running the checks

You need Go and nothing else. Every tool is pinned in its own modfile under `tools/` and built by
`go tool` on first use, so your program never inherits the tools' dependencies.

    go tool -modfile=tools/task.mod task hooks       # per clone, and again when main moves a hook or the pin: arms the push check
    go tool -modfile=tools/task.mod task pre-commit  # quick: format, vet, lint, the secret scan, the promise index
    go tool -modfile=tools/task.mod task test        # every test, with -race, in a random order
    go tool -modfile=tools/task.mod task release     # everything, as a release runs it

A push runs the leak tier alone (`hatch leak`, then `gofmt -l`): what the push adds is read for
public text, for the names on a private list and for secrets, a change under `hooks/` is refused, the
changed packages are built and vetted, and a file gofmt would change is refused. It runs no test. The private list's path is in `GRAGAS_NAMES_FILE`, and a push
without it is refused, so a push comes from a machine that holds the list. The tests, with `-race`,
lint and every other check run in CI on the pull request, on Linux, macOS and Windows, and a pull
request lands on that run green.

A test that fails, a run of no test and a skipped test are all red.

`task hooks` runs `hatch hook arm`: it installs the hooks of `origin/main` into the clone's git dir
and points `core.hooksPath` there, so the hook a push runs is `origin/main`'s, whatever branch you
check out, merge or rebase. When main moves a hook or the pin, a push is refused until you run
`task hooks` again; `task hooks-armed` checks the install. `hooks/pre-push` is hatch's shim byte for
byte, and a test holds `hooks/` to `pre-push` alone.

The hatch the shim runs is not `origin/main`'s: it is the one the checked-out tree's
`tools/hatch.mod` pins, held to a published birdtable release (the shim refuses a `replace`, a
`vendor/` folder and a version that is not a release). So a branch that changes `tools/hatch.mod` or
`tools/hatch.sum` chooses the hatch that checks its own push, an older release with a weaker check
among them. Before you check out someone else's pull request in an armed clone, read its diff of
`hooks/`, `tools/hatch.mod` and `tools/hatch.sum`; if you haven't, read it on GitHub, or check it out
only in a clone where `task hooks` has not run.

## Pull requests

- Keep a pull request to one change, with a test that fails without it.
- A refusal, a guard or a promise gets a test of its own. A promise a program may build on gets its
  line in [api/contract.txt](api/contract.txt).
- A change a program can see gets a changelog entry:
  `go tool -modfile=tools/changie.mod changie new`.
- [ordered](ordered/README.md) is a module of its own, which `./...` at the root does not enter. Its
  checks are `task ordered` and `task ordered-lint`, its changelog entries are made in `ordered/` and
  its promises are in [ordered/api/contract.txt](ordered/api/contract.txt). It is tagged
  `ordered/v0.1.0`, apart from the root's `v0.1.0`, and neither module requires the other.
- Every value a package uses comes from its caller, unless it is a fact of the system or of a
  format. Ask of each new constant, default or message: would a program with another job than yours
  ever want it different? If so, the caller sets it, and the default is a safe one that refuses.
  [internal/secondconsumer](internal/secondconsumer/doc.go) is a program unlike the usual ones, and
  its tests catch a package that decides for its caller.
- The pre-push hook must pass. Please don't push past it.

By contributing, you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE).
