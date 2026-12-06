package garden

import (
	"bytes"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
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
		"Café":               "caf",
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

	if _, _, err := splitFrontmatter([]byte("---\n: : bad\n---\n")); err == nil {
		t.Error("invalid YAML: want an error")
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

// TestGolden builds testdata/garden and compares every output file against
// testdata/expected. Run `go test ./internal/garden -update` to accept changes.
func TestGolden(t *testing.T) {
	root := filepath.Join("..", "..")
	out := t.TempDir()
	var log bytes.Buffer

	stats, err := Build(Config{
		ContentDir: filepath.Join(root, "testdata", "garden", "content"),
		OutDir:     out,
		Templates:  os.DirFS(filepath.Join(root, "templates")),
		Static:     os.DirFS(filepath.Join(root, "static")),
		Log:        &log,
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Pages != 3 || stats.BrokenLinks != 2 || stats.Assets != 3 {
		t.Errorf("stats = %+v, want 3 pages, 3 assets, 2 broken links", stats)
	}
	for _, w := range []string{"[[Watering]]", "[[Missing Note]]"} {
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
