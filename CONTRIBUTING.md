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
