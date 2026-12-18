<p align="center">
  <img src="docs/logo.svg" width="104" height="104" alt="Docmove logo">
</p>
<h1 align="center">Docmove</h1>
<p align="center"><strong>Move Markdown.</strong></p>
<p align="center">
  <a href="#demo">Demo</a> ·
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

Run it from the repo root after building Docmove. It reports missing local
files and Markdown headings as `file:line`, exits with status 1 if it finds any,
and doesn't write anything. It doesn't check external URLs.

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

Documove's goal is achieving a modern toolkit for
auditing, reorganizing, and starting docs trees. If Docmove gets a link
wrong, [open an issue](https://github.com/Rookyard/docmove/issues/new)


Built at [Rookyard](https://github.com/Rookyard).
