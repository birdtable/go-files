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

    go tool -modfile=tools/task.mod task hooks       # once per clone: each push runs hooks/pre-push, as committed
    go tool -modfile=tools/task.mod task pre-commit  # quick: format, vet, lint, the secret scan, the promise index
    go tool -modfile=tools/task.mod task test        # every test, with -race, in a random order
    go tool -modfile=tools/task.mod task release     # everything, as a release runs it

A push runs the leak tier alone (`hatch leak`): what the push adds is read for public text, for the
names on a private list and for secrets, a change under `hooks/` is refused, and the changed packages
are built and vetted. It runs no test. The private list's path is in `GRAGAS_NAMES_FILE`, and a push
without it is refused, so a push comes from a machine that holds the list. The tests, with `-race`,
lint and every other check run in CI on the pull request, on Linux, macOS and Windows, and a pull
request lands on that run green.

A test that fails, a run of no test and a skipped test are all red.

After `task hooks`, git runs the hooks folder as the checked-out tree has it, so check out someone
else's pull request only in a clone where `task hooks` has not run, or read it on GitHub.

## Pull requests

- Keep a pull request to one change, with a test that fails without it.
- A refusal, a guard or a promise gets a test of its own. A promise a program may build on gets its
  line in [api/contract.txt](api/contract.txt).
- A change a program can see gets a changelog entry:
  `go tool -modfile=tools/changie.mod changie new`.
- Every value a package uses comes from its caller, unless it is a fact of the system or of a
  format. Ask of each new constant, default or message: would a program with another job than yours
  ever want it different? If so, the caller sets it, and the default is a safe one that refuses.
  [internal/secondconsumer](internal/secondconsumer/doc.go) is a program unlike the usual ones, and
  its tests catch a package that decides for its caller.
- The pre-push hook must pass. Please don't push past it.

By contributing, you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE).
