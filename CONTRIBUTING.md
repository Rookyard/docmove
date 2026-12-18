# Contributing to Docmove

Open a pull request from a branch or fork. Keep it to one fix or feature so
it's easy to review. If there’s an issue for it, link it in the PR. For a
bug, include the command and the smallest Markdown example that shows what
went wrong.

Use Go 1.25 or newer. From the repo root:

```sh
go test ./...
go vet ./...
go run . check
```

If you change how Docmove rewrites a link, add a regression test that
shows where the link points after the change. If the CLI behavior changes,
update [the command guide](docs/commands.md) too.

Changes to `main` should go through a PR, pass CI, and get a maintainer's
approval before merging.

## Where to start

- [`main.go`](main.go) is the CLI entry point. It keeps `go run .` and
  `go install github.com/Rookyard/docmove@latest` working.
- [`internal/cli`](internal/cli) owns commands and coordinates edits.
  Start with [`check.go`](internal/cli/check.go) for link checking,
  [`move.go`](internal/cli/move.go) for file moves, or
  [`plan.go`](internal/cli/plan.go) for reviewable move plans.
- [`internal/rewrite`](internal/rewrite) transforms Markdown in memory: extract,
  merge, relocate, and autolink. It doesn’t open or write files.
- [`internal/markdown`](internal/markdown) parses headings, anchors, and link
  destinations. It doesn't read files or decide where a link should go.
- [`internal/linkpath`](internal/linkpath) resolves local link paths.
- [`internal/workspace`](internal/workspace) scans and stages files inside
  the docs root.
- [`internal/preview`](internal/preview) writes edit summaries and diffs.
- [`internal/mkdocs`](internal/mkdocs) plans updates to MkDocs navigation.
- [`internal/textedit`](internal/textedit) applies ordered byte-range replacements.

Tests live beside the code they cover.

To report a weird link or heading, include the command and the smallest two
Markdown files that reproduce it. Use [the examples](examples) to try a
whole workflow before opening a PR.
