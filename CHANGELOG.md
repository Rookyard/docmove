# Changelog

## v0.1.2

- Preview blocks moves that would break local links. A check that scans no
  Markdown files exits with an error instead of passing CI.
- File moves repair links to published URLs when the before and after maps
  identify a single replacement. Docmove still won't guess a new route.
- `refs` lists incoming links to a file, heading, or folder with file and line
  numbers. `check --changed --summary` separates new, existing, and unverifiable
  findings without printing every link. `check --limit N` shows a few
  findings per group without changing the totals or exit status.
- `refs --outgoing FILE` shows where one page links, which paths or headings
  are missing, and which targets weren't checked.
- `check --format github` puts a file-and-line annotation on broken or
  unverifiable links in GitHub Actions. Pair it with `--changed` on PRs.
- Checks and reference search scan ordinary links in MDX. Moving a Markdown
  file can update those links. Dynamic MDX and generated anchors are not
  assumed to be safe.
- Large Git baselines no longer hit a 128 MiB total Markdown limit.
- Reviewed plans honor edited destinations. If a later write fails, Docmove
  tries to restore earlier writes without overwriting detected concurrent edits.

## v0.1.1

- `merge` combines Markdown files into a new or existing page and updates links to the source files.
- `relocate` appends a section to an existing page without removing the source file.
- `refactor --auto` previews a conservative split or merge across the docs tree.
- `autolink` links exact mentions of unambiguous page and section titles.

As with `extract`, inspect the preview before passing `--apply`.

## v0.1.0

First release with downloads. Includes section extraction, file and directory moves,
reviewable plans, local link checking against a Git baseline, and redirect maps.
