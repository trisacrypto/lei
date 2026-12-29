# Project Overview & Stack

- A Go module, `go.trisa.dev/lei`, for working with Legal Entity Identifiers (LEIs) as defined in ISO 17442-1:2020. It is a port of the [leim](https://gitlab.com/21analytics/lei) Rust library.
- The code is hosted at `github.com/trisacrypto/lei`; `go.trisa.dev/lei` is its vanity import path.
- Language: Go 1.27+ (see `go.mod` for the exact version; CI uses the latest stable release).
- Layout: a single root package, `lei`. `lei.go` holds LEI parsing, the Mod97 checksum (ISO 7064), and random LEI generation. `authorities.go` holds the GLEIF Registration Authority lookups, and `authorities.gen.go` the generated code list. `errors.go` holds the errors. `internal/refresh` is the command that generates the list.
- `lei.Random` is for tests only; it is not cryptographically secure.

## Commands

- Test all: `go test -race ./...`
- Lint & format: `staticcheck ./...` and `gofmt -s -w .`
- Build: `go build ./...`
- Tidy modules: `go mod tidy`
- Refresh the GLEIF Registration Authorities list: `go generate .`, which needs network access. Commit the changed `authorities.gen.go`; CI fails if it is out of date.
- Spellcheck: `cspell .`, or `npx cspell <files>` to check only the files you changed.
- Vulnerability scan: `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`
- Lint workflows: `actionlint .github/workflows/*.yaml`
- CI is defined in `.github/workflows` and runs `staticcheck ./...`, the tests with the race detector and coverage, and a check that `authorities.gen.go` is current.

## Go Conventions

- Use `any` instead of `interface{}`.
- Do not use `errors.New` inside of functions, instead define errors as variables in `errors.go` and return the variable. To add detail, wrap the variable with `%w` in a helper function, as `InvalidLength` does.
- Use `strings.SplitSeq` instead of `strings.Split` when iterating over the parts.
- Update this file when project conventions change.

## Registration Authorities

- `authorities.gen.go` is generated from the [GLEIF Registration Authorities List](https://www.gleif.org/en/about-lei/code-lists/gleif-registration-authorities-list). Don't edit it by hand: run `go generate .` and commit the result.
- To change how the file is written, change `internal/refresh`, then regenerate it.
- The list is sorted, because `NewRA` uses a binary search.
- A `RegistrationAuthority` is an index into the list, so adding or removing a code changes the values after it. Don't persist or compare the numeric values across versions; use the string.

## Testing Rules

- Co-locate unit tests (`*_test.go`) next to implementation files, in the `lei_test` package.
- Prefer table-driven tests using `t.Run` subtests.
- Add a regression test for every bug fix when practical.
- Use "github.com/stretchr/testify/require" for assertion statements in tests.
- Every require assertion must have a message explaining why the assertion is needed or what the assertion is testing for.

## Documentation

- Write the acronyms LEI, GLEIF, TRISA, and VASP in uppercase in prose, comments, and documentation. Use lowercase only in code, such as import paths, module names, package names, and identifiers.
- Keep the examples in `README.md` in step with the public API.
- Use `cspell` to ensure spelling is correct; maintain the `cspell.json` file for
  correct spellings of words or variable names that `cspell` does not recognize.
- Lists in `cspell.json` should be ordered alphabetically.
- Use the `readable-prose` skill for creating documentation if available.

# PR Instructions

- If working on a Shortcut story, make sure the branch is `sc-XXXX/feature` where XXXX is the story number and feature is a slugified short description of the feature.
- If working on a Shortcut story, make sure `FIXES SC-XXXX` is in the body of the git commit message.
- If working on a Shortcut story, make sure it is added to the current sprint and assigned an owner if it doesn't have one, and move it to the "Working on it" column in Shortcut. Ensure all stories being worked on have an effort estimate of 1, 2, 3, 5, 8, or 13 points.
- Use conventional commits to describe the type of change, prefix the PR title with [FEAT] for features or [FIX] for bug fixes. You can also use the [CHORE], [DOCS], [STYLE], [REFACTOR], [PERF], and [TEST] prefixes where appropriate.
- Always run `staticcheck ./...` and `go test -race ./...` before committing.

## Git and attribution

- Don't commit or push unless asked. The `next-step` skill commits and pushes a step only after the user approves it by saying "next step"; otherwise wait for an explicit request.
- Stage files by name, not with `git add -A`.
- Never add attribution to commits, pull requests, or drafted text. That means no "Generated with ..." footers and no Co-Authored-By trailers.
- Never commit secrets such as `.env` files.

# Improve these instructions

Suggest improvements only when a task reveals a concrete, reusable gap or conflict. Explain the proposed change and ask before editing unless already requested. Otherwise stay silent: do not announce "no improvements," invent suggestions, or repeat guidance already captured here. Keep this general so that any local or remote agent can use it as a reference, no matter the provider.
