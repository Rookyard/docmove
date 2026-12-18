<p align="center">
  <img src="docs/logo.svg" width="104" height="104" alt="Docmove logo">
</p>
<h1 align="center">Docmove</h1>
<p align="center"><strong>Move Markdown without fixing every link by hand.</strong></p>
<p align="center">
  <a href="#try-it">Try it</a> ·
  <a href="#demo">Demo</a> ·
  <a href="#find-the-right-command">Commands</a> ·
  <a href="docs/install.md">Install</a>
</p>

Say your setup instructions are spread across three files. Docmove can put
them in one guide. If your README turned into a manual, it can pull a section
out into its own page. It keeps what you wrote and fixes the Markdown links
it can follow.

## Try it

[Download Docmove](https://github.com/Rookyard/docmove/releases) for macOS,
Linux, or Windows. There's nothing to install besides the binary.
[Pick the right download and get it running](docs/install.md).

The download includes the same [Workbench example](examples/combine) as the
video. From the folder you extracted it into, run:

```sh
./docmove merge --root examples/combine docs/tools.md docs/ports.md docs/setup.md
```

On Windows, use `.\docmove.exe` instead of `./docmove`.

You'll see a diff: **Install tools** and **Configure ports** move into
`setup.md`, and the links to the old pages point to the right headings.
Nothing has changed on disk yet. Run the same command with `--apply` to do
the merge. The two source files are removed, so use a copy if you want to
keep the example around.

## Demo

[<img src="docs/merge-demo.png" alt="Install tools and Configure ports together on the merged Setup page">](https://raw.githubusercontent.com/Rookyard/docmove/main/docs/merge-demo.mp4)

[Watch the merge](https://raw.githubusercontent.com/Rookyard/docmove/main/docs/merge-demo.mp4) ·
[Watch a section get split out](https://raw.githubusercontent.com/Rookyard/docmove/main/docs/demo.mp4)

## Find the right command

| I want to… | Run |
| --- | --- |
| Combine whole Markdown files | [`merge`](docs/commands.md#merge-whole-files) |
| Take a section out into a new page | [`extract`](docs/commands.md#move-a-section) |
| Put a section into a page I already have | [`relocate`](docs/commands.md#move-a-section) |
| Rename or move a whole file or folder | [`move`](docs/commands.md#move-or-rename-a-file-or-folder) |
| See what Docmove would split or combine | [`refactor` or `refactor --auto`](docs/commands.md#ask-docmove-for-a-suggestion) |
| Link plain text to pages or sections | [`autolink`](docs/commands.md#link-plain-text-mentions) |
| Review several suggested README splits together | [`plan`](docs/commands.md#review-a-batch-of-splits) |
| See what links to a page, heading, or folder | [`refs`](docs/commands.md#find-incoming-references) |
| See where a page links and which targets are missing | [`refs --outgoing`](docs/commands.md#see-where-a-page-links) |
| Find broken local links | [`check`](docs/checks.md#check-local-links) |

For your own project, start from the repo root and a clean Git working tree.
Preview, apply, then run `docmove check`. On a big repo, try
`docmove check --limit 10` so the results don't fill your terminal.
[Put new broken links on the PR diff](docs/checks.md#run-it-in-github-actions)
if you'd rather fix them in GitHub. If you publish these docs as a
site, build the site too. Docmove doesn't change other sites' links or set up
redirects on your host. See [what it can safely move](docs/commands.md#before-you-apply)
and [how to keep old URLs working](docs/netlify-redirects.md).

## Development

Go 1.25+ is only needed if you're building from source. Run `go test ./...`
for tests or `python3 release.py v0.1.2` to build the release archives.
The [contributor guide](https://github.com/Rookyard/docmove/blob/main/CONTRIBUTING.md#where-to-start) shows where each part lives.
If Docmove gets a link wrong, [open an issue](https://github.com/Rookyard/docmove/issues/new)
with the command you ran and a small example.

[Changelog](CHANGELOG.md) · [MIT license](LICENSE) · Built at [Rookyard](https://github.com/Rookyard).
