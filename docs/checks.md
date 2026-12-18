# Check your links

## Check local links

```sh
docmove check
```

Run this after a docs move or on its own. It checks relative and repo-rooted Markdown links
and images, including literal HTML `<a href>` and `<img src>` in Markdown
and local heading anchors. A broken link is reported with
its file and line, and the command exits with status 1. It doesn't edit anything
or check whether another website is up.

The first line gives the counts. Use `docmove check --summary` for just the
counts and the same exit status, without the file and line details.
Use `docmove check --limit 10` if you want a few examples without dumping
the whole list. The limit is per group, so broken links can't crowd out
unverifiable ones. The counts and exit status still cover the full scan.

If there are no Markdown files to scan, the check exits with status 1, even
with `--changed`, `--summary`, or JSON output. Check your `--root` if you
expected files.

Docmove checks ordinary Markdown links in MDX files. It skips YAML front
matter and simple imports, and stops scanning a file at the first JSX,
expression, or other unsupported JavaScript. It reports partial coverage and
exits with status 1 rather than passing a check it could not finish. It also
does not verify fragments pointing into MDX pages, since the site can generate
those anchor IDs.

If your site build already covers unsupported MDX syntax, use
`docmove check --allow-partial-mdx` to keep the partial-scan warning without
failing on it. Empty scans, broken links, and unverifiable targets (including
MDX fragments) still fail the check.

## Only fail on new breakage

If a repo already has some bad links, you don't have to fix them all before
you make one change:

```sh
docmove check --changed --base origin/main
```

With `--changed`, Docmove compares the working tree with the last common
commit between HEAD and the base ref. It still scans the whole tree. Say you
delete a heading in one file and a different, untouched file links to it:
the check still catches it. The default base is `origin/main`. Git needs
enough local history and the base ref already fetched. The summary counts
existing broken links separately; their details are hidden and they don't
cause a failure. Links Docmove couldn't verify are listed separately and still
fail the check.

An exact rename keeps the page's existing findings in the baseline. New broken
links still count, including relative links that stop resolving after the move.
If the renamed page was also edited, some old findings may be reported as new.

## Read the results from a script

```sh
docmove check --changed --format json
```

The output has a `checked_files` count and a `findings` array. Each finding has
a file, line, link, resolved target path, and reason: `missing_path`,
`missing_heading`, or `cannot_check`. A changed-only report also includes
the requested Git base ref. Findings still exit with status 1, and command
errors go to stderr.

## Check published site routes

If your site links to `/guide/setup/` instead of `docs/setup.md`, give Docmove a JSON
map of the URLs your site actually publishes:

```json
{
  "/guide/setup/": "docs/setup.md",
  "/guide/install.html": "docs/install.md"
}
```

Map exact, site-rooted URL paths to Markdown files relative to `--root`.
Use the path your site links to; `/guide/setup` and `/guide/setup/` are separate
entries. Queries and fragments on incoming links aren't part of the map key.
The link check also validates supported fragments against the Markdown headings.

```sh
docmove check --routes routes.json
docmove refs --routes routes.json docs/setup.md
docmove move --routes routes.json docs/setup.md docs/getting-started.md
```

Pass `--routes-after next.json` with the URLs your site will serve after the
move. If the old URL will still serve the moved page, Docmove leaves its links
alone. If the moved page has one new URL in the map, Docmove rewrites the
supported links to it and keeps their queries and fragments. If it can't
tell which URL to use, it lists the affected links and blocks the move.

Docmove doesn't generate a route map, edit your site settings, or deploy
redirects. For changed-only checks, keep the map at the same path in Git so
Docmove can compare revisions.

## Run it in GitHub Actions

Run `docmove check --changed --base origin/main --format github` to put
[annotations](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-commands#setting-an-error-message)
on the lines that need attention. The log keeps the full counts but emits at
most 50 annotations. Old broken links still don't fail a changed-only check.
Use text or JSON if you need the full list.

Save this as `.github/workflows/docs-links.yml` to run that check on pull
requests. It uses the release binary, not the pull request's code.

```yaml
name: Docs links
on: pull_request
permissions:
  contents: read
jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          ref: ${{ github.event.pull_request.head.sha }}
          fetch-depth: 0
          persist-credentials: false
      - name: Install Docmove
        run: |
          mkdir -p "$RUNNER_TEMP/docmove"
          cd "$RUNNER_TEMP/docmove"
          release=https://github.com/Rookyard/docmove/releases/download/v0.1.2
          archive=docmove_v0.1.2_linux_amd64.tar.gz
          curl -fsSLO "$release/$archive"
          curl -fsSLO "$release/checksums.txt"
          sha256sum --check --ignore-missing checksums.txt
          tar -xzf "$archive"
      - name: Check for new broken links
        env:
          DOCMOVE_BASE: ${{ github.event.pull_request.base.sha }}
        run: '"$RUNNER_TEMP/docmove/docmove" check --changed --base "$DOCMOVE_BASE" --format github'
```

A local link check isn't a site build. If you use MkDocs or another docs
generator, run its build too. Docmove only verifies the published routes you map. It doesn't check
JSX props, shortcode includes, generated anchors, or redirects on the deployed site.
