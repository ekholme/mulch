package garden

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ekholme/mulch/internal/markdown"
)

var update = flag.Bool("update", false, "rewrite testdata/expected from the current output")

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"Foo":                "foo",
		"Foo Bar":            "foo-bar",
		"snake_case":         "snake-case",
		"dir/Sub Dir/Note":   "dir/sub-dir/note",
		"What's  new?":       "whats-new",
		"a -- b":             "a-b",
		"Café":               "café",
		"Ünïcode Note":       "ünïcode-note",
		"日本語":                "日本語",
		"🌱 Seedling":         "seedling",
		"???":                "",
		"/leading/trailing/": "leading/trailing",
		"- odd -/name":       "odd/name",
	}
	for in, want := range tests {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitFrontmatter(t *testing.T) {
	tests := []struct {
		name, in, body string
		fm             map[string]any
	}{
		{"none", "# Hi\n", "# Hi\n", map[string]any{}},
		{"basic", "---\ntitle: Hi\n---\nbody\n", "body\n", map[string]any{"title": "Hi"}},
		{"crlf", "---\r\ntitle: Hi\r\n---\r\nbody\r\n", "body\r\n", map[string]any{"title": "Hi"}},
		{"empty block", "---\n---\nbody", "body", map[string]any{}},
		{"unclosed is a rule", "---\nnot yaml", "---\nnot yaml", map[string]any{}},
		{"bom", "\xef\xbb\xbf---\na: 1\n---\nx", "x", map[string]any{"a": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, body, err := splitFrontmatter([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != tt.body {
				t.Errorf("body = %q, want %q", body, tt.body)
			}
			if !reflect.DeepEqual(fm, tt.fm) {
				t.Errorf("frontmatter = %#v, want %#v", fm, tt.fm)
			}
		})
	}

	if _, _, err := splitFrontmatter([]byte("---\n: : bad\n---\n")); !errors.Is(err, errFrontmatter) {
		t.Errorf("invalid YAML: err = %v, want errFrontmatter", err)
	}
}

func TestStringListAndDate(t *testing.T) {
	if got := stringList("a, #b"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("stringList(string) = %q", got)
	}
	if got := stringList([]any{"a", 2, nil}); !reflect.DeepEqual(got, []string{"a", "2"}) {
		t.Errorf("stringList(list) = %q", got)
	}
	want := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	if got := parseDate("2026-09-01"); !got.Equal(want) {
		t.Errorf("parseDate = %v, want %v", got, want)
	}
	if got := parseDate(42); !got.IsZero() {
		t.Errorf("parseDate(42) = %v, want zero", got)
	}
}

func TestUniqueSlugs(t *testing.T) {
	home := &Page{Source: "index.md", Slug: "", home: true}
	a := &Page{Source: "A.md", Slug: "a"}
	punct := &Page{Source: "???.md", Slug: ""}
	dup := &Page{Source: "b/a.md", Slug: "a"}
	dup2 := &Page{Source: "x/a.md", Slug: "a"}
	var warnings int
	uniqueSlugs([]*Page{home, a, punct, dup, dup2}, nil, "/g", func(string, ...any) { warnings++ })

	got := []string{home.Slug, a.Slug, punct.Slug, dup.Slug, dup2.Slug}
	want := []string{"", "a", "note", "a-2", "a-3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("slugs = %q, want %q", got, want)
	}
	if dup.URL != "/g/a-2/" {
		t.Errorf("URL = %q, want /g/a-2/", dup.URL)
	}
	if warnings != 3 {
		t.Errorf("want 3 warnings, got %d", warnings)
	}
}

func TestResolution(t *testing.T) {
	foo := &Page{Source: "dir/Foo Bar.md", Slug: "dir/foo-bar", URL: "/dir/foo-bar/", Aliases: []string{"FB"}}
	home := &Page{Source: "index.md", Slug: "", URL: "/"}
	dup := &Page{Source: "other/foo bar.md", Slug: "other/foo-bar", URL: "/other/foo-bar/"}

	var warnings []string
	warn := func(f string, a ...any) { warnings = append(warnings, f) }
	ix := newIndex([]*Page{foo, home, dup}, []asset{{Source: "img/Pic.PNG", URL: "/img/Pic.PNG"}}, warn)

	if len(warnings) != 1 {
		t.Errorf("want 1 collision warning (two notes named \"foo bar\"), got %d", len(warnings))
	}
	for target, want := range map[string]*Page{
		"dir/Foo Bar":    foo, // slug
		"Foo Bar":        foo, // file name; first one wins
		"foo bar.md":     foo,
		"other/foo bar":  dup,
		"fb":             foo, // alias
		"index":          home,
		"does not exist": nil,
	} {
		if got := ix.page(target); got != want {
			t.Errorf("page(%q) = %v, want %v", target, got, want)
		}
	}
	if u, ok := ix.asset("pic.png"); !ok || u != "/img/Pic.PNG" {
		t.Errorf("asset(pic.png) = %q, %v", u, ok)
	}
}

func TestRelativeResolution(t *testing.T) {
	from := &Page{Source: "notes/From.md", Slug: "notes/from", URL: "/notes/from/"}
	sibling := &Page{Source: "notes/Sibling.md", Slug: "notes/sibling", URL: "/notes/sibling/"}
	top := &Page{Source: "Sibling.md", Slug: "sibling", URL: "/sibling/"}
	ix := newIndex([]*Page{from, sibling, top},
		[]asset{{Source: "img/pic.png", URL: "/img/pic.png"}, {Source: "notes/pic.png", URL: "/notes/pic.png"}},
		func(string, ...any) {})
	var broken int
	resolve := ix.resolver(from, &broken)

	for target, want := range map[string]string{
		"Sibling.md":     "/notes/sibling/", // next to the note, not the top-level one
		"../Sibling.md":  "/sibling/",
		"sibling":        "/notes/sibling/", // extension optional
		"pic.png":        "/notes/pic.png",
		"../img/pic.png": "/img/pic.png",
		"other/From.md":  "/notes/from/", // falls back to name lookup
	} {
		got, ok := resolve(&markdown.WikiLink{Target: target, Relative: true})
		if !ok || got != want {
			t.Errorf("resolve(%q) = %q, %v; want %q", target, got, ok, want)
		}
	}
	if _, ok := resolve(&markdown.WikiLink{Target: "Nope.md", Relative: true}); ok || broken != 1 {
		t.Errorf("Nope.md: ok = %v, broken = %d; want false, 1", ok, broken)
	}
	if len(from.Links) != 2 {
		t.Errorf("from.Links = %v, want the two Sibling pages", titles(from.Links))
	}
}

func TestBacklinks(t *testing.T) {
	a := &Page{Title: "A"}
	b := &Page{Title: "B"}
	c := &Page{Title: "C"}
	a.Links = []*Page{c}
	b.Links = []*Page{c, a}
	computeBacklinks([]*Page{a, b, c})

	if !reflect.DeepEqual(c.Backlinks, []*Page{a, b}) {
		t.Errorf("C backlinks = %v", titles(c.Backlinks))
	}
	if !reflect.DeepEqual(a.Backlinks, []*Page{b}) {
		t.Errorf("A backlinks = %v", titles(a.Backlinks))
	}
	if len(b.Backlinks) != 0 {
		t.Errorf("B backlinks = %v, want none", titles(b.Backlinks))
	}
}

func titles(ps []*Page) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Title)
	}
	return out
}

func TestTags(t *testing.T) {
	bread := &Page{Source: "Bread.md", Title: "Bread", tagNames: []string{"Baking", "baking/Sourdough", "baking"}}
	rye := &Page{Source: "Rye.md", Title: "Rye", tagNames: []string{"baking/sourdough/", "/rye"}}
	roots := buildTags([]*Page{bread, rye}, "/g")

	var names []string
	for _, tag := range allTags(roots) {
		names = append(names, tag.Name+"="+tag.URL)
	}
	want := []string{"Baking=/g/tags/baking/", "Baking/Sourdough=/g/tags/baking/sourdough/", "rye=/g/tags/rye/"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("tags = %q, want %q", names, want)
	}
	baking, sourdough := roots[0], roots[0].Children[0]
	if sourdough.Parent != baking || !reflect.DeepEqual(sourdough.Ancestors(), []*Tag{baking}) {
		t.Errorf("sourdough's parent is %v", sourdough.Parent)
	}
	if !reflect.DeepEqual(baking.Pages, []*Page{bread}) || !reflect.DeepEqual(sourdough.Pages, []*Page{bread, rye}) {
		t.Errorf("baking pages = %v, sourdough pages = %v", titles(baking.Pages), titles(sourdough.Pages))
	}
	if got := sourdough.SectionURL(); got != "/g/tags/baking/#baking/sourdough" {
		t.Errorf("sourdough section URL = %q", got)
	}
	if baking.Count() != 2 {
		t.Errorf("baking count = %d, want 2", baking.Count())
	}
	if len(bread.Tags) != 2 {
		t.Errorf("bread has %d tags, want 2 (duplicates merged)", len(bread.Tags))
	}

	// A note whose URL is taken by a tag page moves aside.
	note := &Page{Source: "Tags.md", Slug: "tags"}
	var warnings []string
	uniqueSlugs([]*Page{note}, []string{"tags", "tags/baking"}, "", func(f string, a ...any) {
		warnings = append(warnings, fmt.Sprintf(f, a...))
	})
	if note.Slug != "tags-2" || len(warnings) != 1 || !strings.Contains(warnings[0], "tag page") {
		t.Errorf("slug = %q, warnings = %q", note.Slug, warnings)
	}
}

func TestPlainText(t *testing.T) {
	in := `<h2 id="x">Hot &amp; cold</h2>
<p>A <a href="/y/">link</a> and <math><mi>x</mi></math> math.</p>`
	if got, want := plainText(in), "Hot & cold A link and math."; got != want {
		t.Errorf("plainText = %q, want %q", got, want)
	}
}

// TestGolden builds testdata/garden and compares every output file against
// testdata/expected. Run `go test ./internal/garden -update` to accept changes.
func TestGolden(t *testing.T) {
	root := filepath.Join("..", "..")
	out := t.TempDir()
	var log bytes.Buffer

	// Build from a copy whose files all have the same modification time: a
	// checkout sets them to whenever it happened, and notes without
	// last_updated show that time.
	content := filepath.Join(t.TempDir(), "content")
	if err := os.CopyFS(content, os.DirFS(filepath.Join(root, "testdata", "garden", "content"))); err != nil {
		t.Fatal(err)
	}
	// A note whose file name has nothing to slugify, so it is published at
	// /note/. It is written here rather than kept in testdata because the Go
	// module proxy rejects emoji in file names, which breaks `go install`.
	if err := os.WriteFile(filepath.Join(content, "🌱.md"), []byte("Only an emoji in the file name. Back to [[Seeds]].\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	err := filepath.WalkDir(content, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(p, mtime, mtime)
	})
	if err != nil {
		t.Fatal(err)
	}

	stats, err := Build(Config{
		ContentDir: content,
		OutDir:     out,
		Templates:  os.DirFS(filepath.Join(root, "templates")),
		Static:     os.DirFS(filepath.Join(root, "static")),
		Log:        &log,
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Pages != 8 || stats.Tags != 5 || stats.BrokenLinks != 3 || stats.Assets != 4 || stats.Skipped != 1 {
		t.Errorf("stats = %+v, want 8 pages, 5 tags, 4 assets, 3 broken links, 1 skipped", stats)
	}
	if strings.Contains(log.String(), "Worm Bins") {
		t.Errorf("a link inside a %%%%comment%%%% was resolved:\n%s", log.String())
	}
	for _, w := range []string{"[[Watering]]", "[[Missing Note]]", "broken link (Nowhere.md)", "notes/Ratios.md: invalid math $\\frac{1}{$", "Broken Frontmatter.md: skipped", "🌱.md is published at /note/"} {
		if !strings.Contains(log.String(), w) {
			t.Errorf("log does not mention %s:\n%s", w, log.String())
		}
	}

	expected := filepath.Join(root, "testdata", "expected")
	if *update {
		if err := os.RemoveAll(expected); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(expected, os.DirFS(out)); err != nil {
			t.Fatal(err)
		}
		return
	}

	got, want := readTree(t, out), readTree(t, expected)
	for name, w := range want {
		g, ok := got[name]
		switch {
		case !ok:
			t.Errorf("missing output file %s", name)
		case !bytes.Equal(g, w):
			t.Errorf("%s differs from testdata/expected (run with -update to accept):\n%s", name, g)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("unexpected output file %s", name)
		}
	}
}

func readTree(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		b, err := io.ReadAll(f)
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestGitDates(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	run := func(dir string, env []string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(repo, "content", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := func(sec int64) []string {
		d := fmt.Sprintf("@%d +0000", sec)
		return []string{"GIT_AUTHOR_DATE=" + d, "GIT_COMMITTER_DATE=" + d}
	}

	run(repo, nil, "init", "-q")
	write("Old.md", "old")
	write("sub/Café.md", "first")
	write("Edited.md", "x")
	write("../outside.md", "not content")
	run(repo, at(1700000000), "add", ".")
	run(repo, at(1700000000), "commit", "-qm", "one")
	write("sub/Café.md", "second")
	run(repo, at(1800000000), "commit", "-qam", "two")
	write("Edited.md", "uncommitted")
	write("New.md", "untracked")

	var warnings []string
	warn := func(f string, a ...any) { warnings = append(warnings, fmt.Sprintf(f, a...)) }
	dates := gitDates(filepath.Join(repo, "content"), warn)
	want := map[string]time.Time{
		"Old.md":      time.Unix(1700000000, 0),
		"sub/Café.md": time.Unix(1800000000, 0),
	}
	if !reflect.DeepEqual(dates, want) {
		t.Errorf("dates = %v, want %v", dates, want)
	}

	// Pages get the commit date, else the file's modification time.
	mtime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(repo, "content", "New.md"), mtime, mtime); err != nil {
		t.Fatal(err)
	}
	cafe := &Page{Source: "sub/Café.md"}
	fresh := &Page{Source: "New.md"}
	set := &Page{Source: "Old.md", Updated: mtime}
	if err := setUpdated([]*Page{cafe, fresh, set}, filepath.Join(repo, "content"), warn); err != nil {
		t.Fatal(err)
	}
	if !cafe.Updated.Equal(time.Unix(1800000000, 0)) || !fresh.Updated.Equal(mtime) || !set.Updated.Equal(mtime) {
		t.Errorf("updated = %v, %v, %v", cafe.Updated, fresh.Updated, set.Updated)
	}

	if d := gitDates(t.TempDir(), warn); d != nil || len(warnings) != 0 {
		t.Errorf("outside a repository: dates = %v, warnings = %q", d, warnings)
	}

	shallow := t.TempDir()
	run(shallow, nil, "clone", "-q", "--depth", "1", "file://"+repo, ".")
	if d := gitDates(filepath.Join(shallow, "content"), warn); d != nil {
		t.Errorf("shallow clone: dates = %v, want nil", d)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "shallow") {
		t.Errorf("warnings = %q, want one about the shallow clone", warnings)
	}
}
