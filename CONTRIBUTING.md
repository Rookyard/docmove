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

- [`internal/markdown`](internal/markdown) parses headings, anchors, and link
  destinations. The parser tests live beside it. It doesn't read your files
  or decide where a link should go.
- [`main.go`](main.go) dispatches the CLI and loads the Markdown workspace.
  [`check.go`](check.go), [`changed_check.go`](changed_check.go), and
  [`refs.go`](refs.go) report link problems, compare against Git, and find
  incoming links.
- [`move.go`](move.go), [`extract.go`](extract.go), and
  [`structure.go`](structure.go) plan edits and update references.
  [`edit_check.go`](edit_check.go) checks the proposed result before a write.

To report a weird link or heading, include the command and the smallest two
Markdown files that reproduce it. Use [the examples](examples) to try a
whole workflow before opening a PR.
