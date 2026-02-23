# Repository Guidelines

## Project Structure & Module Organization

- `*.go` in the repo root: core library (`package pdf2md`) entry points like `Convert`, rendering, and extraction.
- `internal/pdf/`: minimal PDF parser and types (not exported outside this module).
- `cmd/pdf2md/`: CLI wrapper around the library.
- `testdata/inputs/` + `testdata/expected_outputs/`: golden PDF inputs and expected Markdown outputs used by tests.
- `scripts/`: utilities for generating/updating the golden corpus (e.g., ArXiv harness builder).

## Build, Test, and Development Commands

- `go test ./...`: run all tests (includes golden output checks).
- `go test ./... -run TestConvert_Golden`: run only the golden tests.
- `go test ./... -count=1`: disable test caching when iterating.
- `go build -o pdf2md ./cmd/pdf2md`: build the CLI locally.
- `./pdf2md input.pdf > output.md`: run the CLI after building.

## Coding Style & Naming Conventions

- Language: Go (module `github.com/cemremengu/pdf2md`, see `go.mod`).
- Formatting: use `gofmt` (run `gofmt -w .` before opening a PR).
- Keep changes minimal and focused; prefer small, composable helpers over large functions.
- Naming: exported identifiers use `MixedCaps`; unexported helpers use `camelCase`.

## Testing Guidelines

- Framework: Go’s standard `testing` package.
- Golden tests compare exact bytes against `testdata/expected_outputs/*.md`; avoid “fixing” tests by editing goldens unless the conversion output is intentionally changing.
- When adding new fixtures, keep numbering consistent (`0001.pdf` → `0001.md`).

## Commit & Pull Request Guidelines

- Commit messages in this repo are short and imperative (e.g., “update readme”, “update testdata”); follow that pattern.
- PRs should include:
  - a clear description of the behavior change,
  - test output (`go test ./...`) and any new/updated fixtures,
  - rationale for any golden output changes (with before/after samples if large).

## Security & Configuration Tips

- Avoid introducing network-dependent behavior into tests.
- Keep parsing/extraction robust against malformed PDFs: return descriptive errors rather than panicking.
