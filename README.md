<p align="center">
  <img src="docs/logo.svg" width="104" height="104" alt="Docmove logo">
</p>
<h1 align="center">Docmove</h1>
<p align="center"><strong>Move Markdown.</strong></p>
<p align="center">
  <a href="#demo">Demo</a> ·
  <a href="#install">Install</a> ·
  <a href="#quickstart">Quickstart</a> ·
  <a href="#what-it-handles">What it handles</a>
</p>

Docmove is a command-line tool for reorganizing documentation. It's built to be fast, secure, and providable for your topic.
Docmove is made for existing projects with messy documentation, but it's also great at 
continuously editing documentation throughout development to keep things clean and fast!

Say your README started as a quickstart and turned into a manual. To move
Installation and its subsections into their own page:

```sh
docmove extract 'README.md#installation' docs/install.md
```

And poof. Instantly refactored into a new document with all your past info still there :)

That shows you the diff first. Add `--apply` when you want to write the changes.

## Demo

[<img src="docs/demo.png" alt="Live Docmove run: the terminal reports three updated files alongside the shortened README, the new install guide, and the updated checklist">](https://raw.githubusercontent.com/Rookyard/docmove/main/docs/demo.mp4)

[Watch the 27-second screen recording (MP4)](https://raw.githubusercontent.com/Rookyard/docmove/main/docs/demo.mp4). 

<details>
<summary>See the original README before the move</summary>

![Workbench README before extraction, with Installation and First run still in the same file](docs/before.png)

</details>

## Install

Download an archive from [GitHub Releases](https://github.com/Rookyard/docmove/releases).
You don't need Go to run it.

| System | Archive |
| --- | --- |
| macOS, Apple silicon | `docmove_v0.1.0_darwin_arm64.tar.gz` |
| macOS, Intel | `docmove_v0.1.0_darwin_amd64.tar.gz` |
| Linux, x86-64 | `docmove_v0.1.0_linux_amd64.tar.gz` |
| Linux, ARM64 | `docmove_v0.1.0_linux_arm64.tar.gz` |
| Windows, x86-64 | `docmove_v0.1.0_windows_amd64.zip` |

For example, on an Apple silicon Mac:

```sh
mkdir docmove-bin
tar -xzf docmove_v0.1.0_darwin_arm64.tar.gz -C docmove-bin
./docmove-bin/docmove --version
```

On Windows, extract the ZIP and run `.\docmove.exe --version` in PowerShell
from the extracted folder. To run `docmove` from anywhere, put the extracted
binary in a directory on your PATH. Each release includes `checksums.txt`
with the SHA-256 hashes of the archives.

## Quickstart

Build with [Go](https://go.dev/dl/) 1.25 or newer:

```sh
git clone https://github.com/Rookyard/docmove.git
cd docmove
go build -o docmove .
./docmove extract --root examples/messy 'README.md#installation' docs/install.md
```

On Windows, build with `go build -o docmove.exe .` and use `.\docmove.exe`.

The [sample docs](examples/messy) include a README, an image, and a checklist
that links to the First run subsection. The diff includes this change:

```diff
-2. Run the [first check](../README.md#first-run).
+2. Run the [first check](../docs/install.md#first-run).
```

To see the files change without editing the fixture, copy it first:

```sh
cp -R examples/messy ./docmove-example
./docmove extract --root ./docmove-example --apply 'README.md#installation' docs/install.md
```

## Let Docmove pick a section

```sh
./docmove refactor
```

This looks for a standalone section in your README and suggests moving it into
`docs/`. It shows the diff and leaves a link in the README so people can still
find it. Add `--apply` if you like the move. Try it on the
[refactor example](examples/refactor) with `--root examples/refactor`.

## Move a file or folder

```sh
./docmove move docs/setup.md docs/getting-started.md
```

You can use folder paths too. Docmove fixes relative Markdown links and images
that point to the old location or need a new path from the moved file. It also
updates static `nav` entries in `mkdocs.yml` or `mkdocs.yaml`.
Review the preview, then add `--apply`.

If old URLs are already public, keep a map of the files you moved:

```sh
docmove move docs/setup.md docs/getting-started.md --redirects redirects.json
```

The preview includes changes to the JSON map. With `--apply`, Docmove writes
or merges it alongside the move. The map uses paths relative to the docs
workspace, not URLs, and only includes Markdown pages. See
[turning a move map into Netlify redirects](docs/netlify-redirects.md)
for an example.

## Review a batch before applying it

```sh
./docmove plan > plan.json
./docmove plan --file plan.json
./docmove plan --file plan.json --apply
```

Open `plan.json` before the second command and set `"enabled": false` on any move
you want to skip. The second command shows one diff for the moves you kept.
If the Markdown files change before you apply the plan, generate a fresh one.

## Catch broken links in CI

```sh
./docmove check
```

Run this from the repo root to check every Markdown file. It reports missing
local paths and headings as `file:line`, exits with status 1 for broken links,
and doesn't write anything or check external URLs.

To flag only regressions on a branch:

```sh
docmove check --changed --base origin/main
```

`--base` defaults to `origin/main`. Docmove compares the working tree with the
commit where HEAD and that ref last shared history. It checks for new breakage
across the tree, so deleting a heading can still fail the check when the file
linking to it was never touched. Fetch the base ref and enough history first;
Docmove doesn't fetch anything.

<details>
<summary>GitHub Actions example</summary>

Save as `.github/workflows/docs-links.yml`:

```yaml
name: Docs links
on: pull_request
permissions:
  contents: read

jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          ref: ${{ github.event.pull_request.head.sha }}
          fetch-depth: 0
          persist-credentials: false
      - name: Install Docmove
        run: |
          mkdir -p "$RUNNER_TEMP/docmove"
          cd "$RUNNER_TEMP/docmove"
          release=https://github.com/Rookyard/docmove/releases/download/v0.1.0
          archive=docmove_v0.1.0_linux_amd64.tar.gz
          curl -fsSLO "$release/$archive"
          curl -fsSLO "$release/checksums.txt"
          sha256sum --check --ignore-missing checksums.txt
          tar -xzf "$archive"
      - name: Check for new broken links
        env:
          DOCMOVE_BASE: ${{ github.event.pull_request.base.sha }}
        run: '"$RUNNER_TEMP/docmove/docmove" check --changed --base "$DOCMOVE_BASE"'
```

</details>

## What it handles

For section extraction, Docmove:

- Moves a heading and its subsections to a new Markdown file.
- Rewrites relative Markdown links to the moved section, including its subheadings.
- Rebases links and images inside the moved section from the new directory.
- Scans `.md` and `.markdown` under the current directory or `--root`, skipping hidden paths, `node_modules`, `vendor`, and symlinks.

Use the heading anchor shown in GitHub (the part after `#`). The target must
be a new file. Docmove leaves raw HTML, footnotes, site-root URLs, and
external bookmarks alone. It refuses to move sections that use
reference-style links or contain link definitions. Apply requires hard-link
support and writes one file at a time; start from a clean worktree and
review the diff first.

## Development

```sh
go test ./...
```

To build the release archives locally: `python3 release.py v0.1.0`.

Documove's goal is achieving a modern toolkit for
auditing, reorganizing, and starting docs trees. If Docmove gets a link
wrong, [open an issue](https://github.com/Rookyard/docmove/issues/new)


Built at [Rookyard](https://github.com/Rookyard).
