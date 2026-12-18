# Use Docmove

Start from the repo root, or add `--root path/to/repo`. File paths you give
Docmove are relative to that root. Use forward slashes, even on Windows, and
quote paths with spaces.

The first run shows what will be renamed, created, or deleted, then prints the
diff and checks it for new broken local links. Breakage is reported at the file
and line it would have after the edit. `--apply` checks again before writing
and stops if the edit would break a link that worked before. An unrelated link
that was already broken won’t block the edit. `--dry-run` is the same as leaving
`--apply` off. These examples use the files in the
[Workbench](../examples/combine) and [messy README](../examples/messy) samples.
Try each on a fresh copy if you're applying more than one.

## Merge whole files

Say your setup guide points to two standalone pages, and you'd rather read
everything in one place:

```sh
docmove merge docs/tools.md docs/ports.md docs/setup.md
```

The last path is the destination. If it already exists, its content stays
first. Then Docmove adds the sources in the order you list them. You can also
give it a new path and build the whole guide from those source files.

After applying, the source files are removed. Their links go to the new page.
If a source starts with a heading, a link to the old page can land at that
heading in the merge. If a heading ID changes because of a duplicate title,
Docmove fixes the Markdown links it knows about.

If an old source is still listed in MkDocs navigation, merge stops rather than
leave a dead menu entry. Update the nav first and then rerun it.

## Move a section

**New page:** start with the `#installation` anchor on `README.md`:

```sh
docmove extract 'README.md#installation' docs/install.md
```

That moves the heading and its subsections up to the next heading at the same
level or higher. Everything else stays in the README. The destination has to
be a new file.

**Existing page:** use `relocate` instead:

```sh
docmove relocate 'docs/platforms.md#windows-paths' docs/setup.md
```

The section goes at the end of `setup.md`. `platforms.md` stays. Both commands
update supported links to the section and rebase relative links and images
that move along with it. Use the anchor you see when you click the heading's
link on GitHub, not the heading's display text.

## Find incoming references

```sh
docmove refs docs/guide.md
docmove refs 'docs/guide.md#install'
docmove refs docs/guides/
```

The first command lists links to the file, including links to its headings.
The second only lists links to the named heading. Use a trailing slash to see
links to a folder and anything inside it, even if the folder was already moved.
Each result shows the source
file and line. For reference-style links it shows the definition line. It can
find links to a missing destination and never writes files. It sees the same
[subset of MDX](checks.md#check-local-links) as the link checker. To include published
site URLs, pass the same [route map](checks.md#check-published-site-routes) you'd
use with `check`.

## See where a page links

```sh
docmove refs --outgoing docs/guide.md
docmove refs --routes routes.json --outgoing docs/guide.mdx
```

Use this when one page looks off and you don't want to scan the whole repo.
Each row shows the source line, what the page links to, and whether Docmove
could find the local file or heading. Reference-style links show the
definition line. External URLs are listed but aren't visited. Dynamic MDX
isn't scanned, and MDX target headings aren't verified.

This is for looking around: a missing link doesn't make the command fail.
Use [`check`](checks.md#check-local-links) if you need a failing exit status.

## Move or rename a file or folder

```sh
docmove move docs/setup.md docs/getting-started.md
docmove move docs/reference docs/handbook/reference
```

The destination must not exist. This moves files, fixes relative Markdown links
and images (including repo-rooted links such as `/docs/setup.md#install`), and
updates static paths in MkDocs `nav`, including nested MkDocs projects. Docmove refuses to move MDX files or folders
that contain them. When you move a regular Markdown file, it can rewrite
ordinary Markdown links to it from MDX. It leaves JSX and expressions alone;
build the site before committing the move. Merge and section-moving commands
still only rewrite links inside Markdown files. For links such as
`/guide/setup/`, use a [site route map](checks.md#check-published-site-routes).

To keep track of published pages that changed location:

```sh
docmove move docs/setup.md docs/getting-started.md --redirects redirects.json
```

With `--apply`, Docmove writes or updates the JSON map alongside the move.
The map contains Markdown file paths, not URLs. Your site still needs its own
redirect rules. [See an example for Netlify](netlify-redirects.md).

## Ask Docmove for a suggestion

```sh
docmove refactor
docmove refactor --auto
```

The first command looks for one standalone section in the root README and
suggests pulling it into `docs/`. It leaves a link behind.

`--auto` looks across the workspace. It can split a long page at a heading or
merge a short companion page like `setup-faq.md` into `setup.md`. It shows one
suggestion at a time. It won't rewrite a paragraph to make it shorter, and it
can come back with nothing if the match isn't clear. Auto-merge skips projects
with recognized site config files rather than guessing about navigation.
You can always pick an explicit command instead.

## Link plain-text mentions

```sh
docmove autolink
```

If your text says “See Connection Troubleshooting” and there's exactly one
page or section named **Connection Troubleshooting**, Docmove can link it.
It matches titles of at least two words, with the same capitalization.
It adds at most one link per target in each file and leaves existing links,
headings, code, and HTML alone. If two pages share a title, it skips the mention.

## Review a batch of splits

```sh
docmove plan > plan.json
docmove plan --file plan.json
docmove plan --file plan.json --apply
```

The first line saves suggested README section splits. Open `plan.json` and set
`"enabled": false` on anything you want to skip before the second line.
Change a move's `destination` to put it somewhere else, then preview the
edited plan. If one move changes a section another move needs, replay stops
before writing anything. Writes across multiple files aren't atomic. If an
apply fails after writing some files, Docmove tries to restore the earlier
writes and reports any files it couldn't safely restore. Review the working
tree before retrying.
Docmove then shows one diff for the remaining splits. This isn't a batch
file for merge or relocate. If your Markdown changed after the plan was
created, generate a new one.

## Before you apply

- Start from a clean Git working tree or backup. Writes happen file by file.
  If you need to undo an apply, check `git status` and `git diff`, restore only
  the tracked paths it changed, and remove only the new files it created.
- Docmove scans `.md` and `.markdown`, skips symlinks and hidden paths, and
  ignores `vendor` and `node_modules`. New-file writes can require a
  filesystem that supports hard links.
- If moving a section would break the Markdown structure or special markup,
  the command can stop instead of guessing. Reference-style links or definitions,
  HTML, footnotes, and front matter may need a manual edit, depending on the command.
- It doesn't fetch anything or fix public bookmarks. After applying, run
  [the link check](checks.md) and build the site if you have one.
