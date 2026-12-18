<p align="center">
  <img src="docs/logo.svg" width="104" height="104" alt="Docmove logo">
</p>
<h1 align="center">Docmove</h1>
<p align="center"><strong>Move Markdown. Keep the links.</strong></p>
<p align="center">
  <a href="#demo">Demo</a> ·
  <a href="#quickstart">Quickstart</a> ·
  <a href="#what-it-handles">What it handles</a>
</p>

Docmove is a command-line tool for reorganizing documentation. Its first
command pulls a section out of one Markdown file and puts it in another,
updating relative links and images along the way.

Say your README started as a quickstart and turned into a manual. To move
Installation and its subsections into their own page:

```sh
docmove extract 'README.md#installation' docs/install.md
```

That prints a diff. Nothing changes on disk unless you add `--apply`.

## Demo

[<img src="docs/demo.png" alt="Live Docmove run: the terminal reports three updated files alongside the shortened README, the new install guide, and the updated checklist">](https://raw.githubusercontent.com/Rookyard/docmove/main/docs/demo.mp4)

[Watch the 27-second screen recording (MP4)](https://raw.githubusercontent.com/Rookyard/docmove/main/docs/demo.mp4). One terminal command moves the guide and updates the checklist link.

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

## What it handles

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

Extraction is the first piece. The broader goal is a toolkit for
auditing, reorganizing, and starting docs trees. If Docmove gets a link
wrong, [open an issue](https://github.com/Rookyard/docmove/issues/new)
with the command and a small example.

Built at [Rookyard](https://github.com/Rookyard).
