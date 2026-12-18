# Check your links

## Check local links

```sh
docmove check
```

Run this after a docs move or on its own. It checks relative and repo-rooted Markdown links
and images, including local heading anchors. A broken link is reported with
its file and line, and the command exits with status 1. It doesn't edit anything
or check whether another website is up.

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
enough local history and the base ref already fetched.

## Run it in GitHub Actions

Save this as `.github/workflows/docs-links.yml` to flag newly broken links in
pull requests. It uses the release binary and doesn't run the pull request's code.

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
          release=https://github.com/Rookyard/docmove/releases/download/v0.1.1
          archive=docmove_v0.1.1_linux_amd64.tar.gz
          curl -fsSLO "$release/$archive"
          curl -fsSLO "$release/checksums.txt"
          sha256sum --check --ignore-missing checksums.txt
          tar -xzf "$archive"
      - name: Check for new broken links
        env:
          DOCMOVE_BASE: ${{ github.event.pull_request.base.sha }}
        run: '"$RUNNER_TEMP/docmove/docmove" check --changed --base "$DOCMOVE_BASE"'
```

A local link check isn't a site build. If you use MkDocs or another docs
generator, run its build too so you catch problems with navigation and URLs.
