package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSiteRoutesChecksAndProtectsAMove(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "content/setup.md", "# Install tools\n")
	put(t, dir, "README.md", "# Home\n\n[Start](/docs/setup/?lang=en#install-tools)\n")
	put(t, dir, "routes.json", `{"/docs/setup/":"content/setup.md"}`)
	code, out, errOut := callCheck("--root", dir, "--routes", "routes.json")
	if code != 0 || errOut != "" {
		t.Fatalf("check %d: %s%s", code, out, errOut)
	}
	for _, mode := range []string{"--dry-run", "--apply"} {
		var stdout, stderr bytes.Buffer
		code := runMove([]string{"--root", dir, "--routes", "routes.json", "content/setup.md", "content/intro.md", mode}, &stdout, &stderr)
		out, errOut := stdout.String(), stderr.String()
		if code != 1 || !strings.Contains(out, `README.md:3: broken link "/docs/setup/?lang=en#install-tools" (missing path content/setup.md)`) {
			t.Fatalf("move %s %d: %s%s", mode, code, out, errOut)
		}
		assertMoveMissing(t, dir, "content/intro.md")
		assertMoveFile(t, dir, "content/setup.md", "# Install tools\n")
	}
}

func TestCheckChangedUsesRouteMapAtEachRevision(t *testing.T) {
	dir := checkGitFixture(t)
	put(t, dir, "routes.json", `{"/guide/":"setup.md"}`)
	put(t, dir, "README.md", "[Guide](/guide/#install)\n")
	put(t, dir, "setup.md", "# Install\n")
	commitCheckFixture(t, dir, "baseline routes")
	put(t, dir, "routes.json", `{"/guide/":"missing.md"}`)
	code, out, errOut := callCheck("--root", dir, "--routes=routes.json", "--changed", "--base", "HEAD", "--format=json")
	if code != 1 || errOut != "" || !strings.Contains(out, `"target":"missing.md","reason":"missing_path"`) {
		t.Fatalf("check %d: %s%s", code, out, errOut)
	}
}

func TestRouteMapValidatesURLPathsAndFiles(t *testing.T) {
	for _, data := range []string{
		`["/guide/","setup.md"]`,
		`{"https://example.com/":"setup.md"}`,
		`{"//example.com/":"setup.md"}`,
		`{"/guide/#a":"setup.md"}`,
		`{"/guide/?q=1":"setup.md"}`,
		`{"/guide%2Fstart":"setup.md"}`,
		`{"/docs/../guide/":"setup.md"}`,
		`{"/guide/":"../setup.md"}`,
		`{"/guide/":"setup.mdx"}`,
		`{"/guide/":"setup.md","/%67uide/":"other.md"}`,
		`{"/guide/":"setup.md"} {}`,
	} {
		if _, err := decodeSiteRoutes([]byte(data)); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
	routes, err := decodeSiteRoutes([]byte(`{"/":"README.md","/guide":"other.md","/guide/":"setup.md"}`))
	if err != nil {
		t.Fatal(err)
	}
	tgt, anchor, directory, ok := routes.resolve("manual/index.md", "/guide/?v=1#Install")
	if !ok || tgt != "setup.md" || anchor != "Install" || directory {
		t.Fatalf("unexpected target: %s#%s dir=%t ok=%t", tgt, anchor, directory, ok)
	}
}

func TestProspectiveRouteMapAllowsKeepingAURL(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "content/setup.md", "# Install\n")
	put(t, dir, "README.md", "[Start](/guide/#install) [Existing](/guide/#already-missing)\n")
	put(t, dir, "routes.json", `{"/guide/":"content/setup.md"}`)
	put(t, dir, "removed.json", `{}`)
	put(t, dir, "next.json", `{"/guide/":"content/intro.md"}`)

	var out, stderr bytes.Buffer
	code := runRefs([]string{"--root", dir, "--routes", "routes.json", "content/setup.md#install"}, &out, &stderr)
	if code != 0 || !strings.Contains(out.String(), `README.md:1: "/guide/#install"`) {
		t.Fatalf("refs %d: %s%s", code, &out, &stderr)
	}
	move := func(next string) int {
		out.Reset()
		stderr.Reset()
		return runMove([]string{"--root", dir, "--routes", "routes.json", "--routes-after", next,
			"content/setup.md", "content/intro.md", "--apply"}, &out, &stderr)
	}
	if code := move("removed.json"); code != 1 || !strings.Contains(out.String(), "removed from the map") {
		t.Fatalf("move after removing URL %d: %s%s", code, &out, &stderr)
	}
	assertMoveMissing(t, dir, "content/intro.md")
	if code := move("next.json"); code != 0 {
		t.Fatalf("move retaining URL %d: %s%s", code, &out, &stderr)
	}
	assertMoveFile(t, dir, "README.md", "[Start](/guide/#install) [Existing](/guide/#already-missing)\n")
	assertMoveFile(t, dir, "routes.json", `{"/guide/":"content/setup.md"}`)
	assertMoveFile(t, dir, "content/intro.md", "# Install\n")
}

func TestMoveRewritesMappedRoutes(t *testing.T) {
	dir := t.TempDir()
	page := "# Install\n\n[Self](/old/#install)\n"
	put(t, dir, "content/setup.md", page)
	readme := "[Guide](/old/?q=one&amp;next=two#%69nstall)\n\n<a href='/old/#install'>Read</a>\n\n[Ref][manual]\n\n[manual]: /old/?#install\n\n[Existing](/old/#missing)\n\n`/old/`\n"
	put(t, dir, "README.md", readme)
	before := `{"/old/":"content/setup.md"}`
	after := `{"/new%20guide/":"content/intro.md"}`
	put(t, dir, "routes.json", before)
	put(t, dir, "next.json", after)
	args := []string{"--root", dir, "--routes", "routes.json", "--routes-after", "next.json", "content/setup.md", "content/intro.md"}
	var out, stderr bytes.Buffer
	if code := runMove(args, &out, &stderr); code != 0 || !strings.Contains(out.String(), "/new%20guide/?q=one&amp;next=two#%69nstall") {
		t.Fatalf("preview %d: %s%s", code, &out, &stderr)
	}
	assertMoveFile(t, dir, "README.md", readme)
	assertMoveFile(t, dir, "content/setup.md", page)
	assertMoveMissing(t, dir, "content/intro.md")
	out.Reset()
	stderr.Reset()
	if code := runMove(append(args, "--apply"), &out, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("apply %d: %s%s", code, &out, &stderr)
	}
	assertMoveFile(t, dir, "README.md", strings.ReplaceAll(strings.TrimSuffix(readme, "`/old/`\n"), "/old/", "/new%20guide/")+"`/old/`\n")
	assertMoveFile(t, dir, "content/intro.md", strings.ReplaceAll(page, "/old/", "/new%20guide/"))
	assertMoveFile(t, dir, "routes.json", before)
	assertMoveFile(t, dir, "next.json", after)
	assertMoveMissing(t, dir, "content/setup.md")
}

func TestMoveBlocksUnclearRouteReplacement(t *testing.T) {
	for _, tc := range []struct{ name, next, want string }{
		{"multiple new URLs", `{"/one/":"intro.md","/two/":"intro.md"}`, "removed from the map"},
		{"old URL reused", `{"/old/":"other.md","/one/":"intro.md","/two/":"intro.md"}`, "site route now points to other.md instead of intro.md"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			put(t, dir, "setup.md", "# Setup\n")
			put(t, dir, "other.md", "# Setup\n")
			put(t, dir, "README.md", "[Setup](/old/#setup)\n")
			put(t, dir, "routes.json", `{"/old/":"setup.md"}`)
			put(t, dir, "next.json", tc.next)
			var out, stderr bytes.Buffer
			args := []string{"--root", dir, "--routes", "routes.json", "--routes-after", "next.json", "setup.md", "intro.md", "--apply"}
			if code := runMove(args, &out, &stderr); code != 1 || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("move %d: %s%s", code, &out, &stderr)
			}
			assertMoveFile(t, dir, "README.md", "[Setup](/old/#setup)\n")
			assertMoveFile(t, dir, "setup.md", "# Setup\n")
			assertMoveMissing(t, dir, "intro.md")
		})
	}
}
