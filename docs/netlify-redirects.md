# Turn a Docmove map into Netlify redirects

Suppose your docs live under `docs/`, are published at the site root, and
`docs/setup.md` currently serves `/setup/`. Preview the move, then apply:

```sh
docmove move docs/setup.md docs/guides/install.md --redirects redirects.json
docmove move docs/setup.md docs/guides/install.md --redirects redirects.json --apply
```

The new entry in `redirects.json` is:

```json
{
  "docs/setup.md": "docs/guides/install.md"
}
```

Add this rule to the `_redirects` file in your
[Netlify publish directory](https://docs.netlify.com/manage/routing/redirects/overview/):

```text
/setup/ /guides/install/ 301
```

For a folder move, this small Python script converts a map to candidate rules
under the same convention: strip `docs/`, drop the Markdown extension, and
treat `index.md` as the directory's home page. It prints rules for review
rather than replacing your existing redirect file.

```sh
python3 - redirects.json <<'PY'
import json
import sys
from pathlib import PurePosixPath
from urllib.parse import quote

def route(name):
    source = PurePosixPath(name).relative_to("docs")
    page = source.with_suffix("")
    if page.name == "index":
        page = page.parent
    return "/" + (quote(page.as_posix()) + "/" if page.parts else "")

with open(sys.argv[1], encoding="utf-8") as file:
    moves = json.load(file)

rules = {}
for old, new in moves.items():
    source, dest = route(old), route(new)
    if source == dest:
        continue
    if source in rules and rules[source] != dest:
        raise SystemExit(f"Conflicting routes for {source}; check the site's output")
    rules[source] = dest

for source, dest in sorted(rules.items()):
    print(f"{source} {dest} 301")
PY
```

Check the output against your built site before merging the rules. If you
mount the docs at `/docs/`, publish `.html` URLs, or set custom slugs or
language prefixes, change how `route()` maps paths first. This example
doesn't deploy anything or rewrite heading fragments.
