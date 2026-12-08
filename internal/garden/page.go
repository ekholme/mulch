// Package garden discovers a folder of Markdown notes and builds them into a
// static digital garden.
package garden

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Site is the site-wide data available to every template.
type Site struct {
	Title   string
	BaseURL string // path prefix such as "/garden", or "" for the root
	Tags    []*Tag // top-level tags; each holds its nested tags
}

// Page is one Markdown note.
type Page struct {
	Source      string         // path relative to the content dir, e.g. "foo/Bar.md"
	Slug        string         // e.g. "foo/bar"; "" for the home page
	URL         string         // e.g. "/foo/bar/", including the base URL
	Title       string         // frontmatter title, else the file name
	Tags        []*Tag         // frontmatter tags, as nodes of the tag tree
	Aliases     []string       // frontmatter aliases
	Date        time.Time      // frontmatter date (zero if absent)
	Updated     time.Time      // frontmatter last_updated, else last commit, else file modification time
	Draft       bool           // frontmatter draft
	Frontmatter map[string]any // the raw frontmatter
	Body        template.HTML  // rendered HTML
	Links       []*Page        // pages this page links to (deduplicated)
	Backlinks   []*Page        // pages that link to this page, sorted by title

	raw      []byte   // Markdown body, frontmatter removed
	tagNames []string // frontmatter tags as written
	home     bool     // content/index.md
}

// IsHome reports whether this page is the site's home page (content/index.md).
func (p *Page) IsHome() bool { return p.home }

// OutputPath is where the page is written, relative to the output dir.
func (p *Page) OutputPath() string {
	return filepath.Join(filepath.FromSlash(p.Slug), "index.html")
}

// asset is a non-Markdown file in the content dir (e.g. an image), copied to
// the output as-is.
type asset struct {
	Source string // path relative to the content dir
	URL    string
}

var (
	slugDrop    = regexp.MustCompile(`[^\p{L}\p{M}\p{N}/-]+`)
	slugDashes  = regexp.MustCompile(`-{2,}`)
	slugSlashes = regexp.MustCompile(`/{2,}`)
)

// Slugify turns a note path (without extension) into a URL slug: lowercase,
// spaces and '_' become '-', characters other than letters (in any script),
// digits, '-' and '/' are dropped, and repeats are collapsed. Directory
// structure is kept. "Café" becomes "café"; URLs are percent-encoded where
// they are written into HTML.
func Slugify(s string) string {
	s = strings.ToLower(filepath.ToSlash(s))
	s = strings.NewReplacer(" ", "-", "_", "-").Replace(s)
	s = slugDrop.ReplaceAllString(s, "")
	s = slugDashes.ReplaceAllString(s, "-")
	s = slugSlashes.ReplaceAllString(s, "/")

	parts := strings.Split(strings.Trim(s, "/"), "/")
	for i, p := range parts {
		parts[i] = strings.Trim(p, "-")
	}
	return strings.Trim(strings.Join(parts, "/"), "/")
}

// pageURL returns the pretty URL for a slug: "/foo/bar/", or "/" for "".
func pageURL(baseURL, slug string) string {
	if slug == "" {
		return baseURL + "/"
	}
	return baseURL + "/" + slug + "/"
}

// assetURL returns the URL of a file copied verbatim from the content dir.
func assetURL(baseURL, rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return baseURL + "/" + strings.Join(parts, "/")
}

// skipName reports whether a file or directory should be ignored: dotfiles and
// dot-directories such as .obsidian, .git and .trash.
func skipName(name string) bool {
	return strings.HasPrefix(name, ".") && name != "."
}

// discover walks contentDir and returns its notes and its other files.
// Notes are returned sorted by source path, so builds are deterministic.
func discover(contentDir string) (notes []string, assets []string, err error) {
	err = filepath.WalkDir(contentDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skipName(d.Name()) && p != contentDir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(contentDir, p)
		if err != nil {
			return err
		}
		if strings.EqualFold(filepath.Ext(p), ".md") {
			notes = append(notes, rel)
		} else {
			assets = append(assets, rel)
		}
		return nil
	})
	sort.Strings(notes)
	sort.Strings(assets)
	return notes, assets, err
}

// loadPage reads one note and fills in everything except Body, Links and
// Backlinks.
func loadPage(contentDir, rel, baseURL string) (*Page, error) {
	src, err := os.ReadFile(filepath.Join(contentDir, rel))
	if err != nil {
		return nil, err
	}
	fm, body, err := splitFrontmatter(src)
	if err != nil {
		return nil, err
	}

	stem := strings.TrimSuffix(filepath.ToSlash(rel), path.Ext(rel))
	p := &Page{
		Source:      filepath.ToSlash(rel),
		Slug:        Slugify(stem),
		Title:       path.Base(stem),
		Frontmatter: fm,
		raw:         body,
	}
	if s, ok := fm["slug"].(string); ok && s != "" {
		p.Slug = Slugify(s)
	}
	if stem == "index" {
		p.home = true
		p.Slug = ""
	}
	if s, ok := fm["title"].(string); ok && s != "" {
		p.Title = s
	}
	p.tagNames = stringList(fm["tags"])
	p.Aliases = stringList(fm["aliases"])
	p.Date = parseDate(fm["date"])
	p.Updated = parseDate(fm["last_updated"])
	p.Draft, _ = fm["draft"].(bool)
	p.URL = pageURL(baseURL, p.Slug)
	return p, nil
}

// uniqueSlugs makes sure no two pages are written to the same place. Only the
// home page may have the empty slug; any other page whose slug is empty (a
// name made only of punctuation or emoji) or already taken gets a numbered
// one, and a warning is logged. Pages keep their source order, so the first
// one keeps its slug. Slugs in reserved (the tag pages) are never given to a
// note.
func uniqueSlugs(pages []*Page, reserved []string, baseURL string, warn func(string, ...any)) {
	taken := map[string]*Page{}
	generated := &Page{} // marks a slug used by a generated page
	for _, s := range reserved {
		taken[s] = generated
	}
	for _, p := range pages {
		if p.home {
			taken[""] = p
		}
	}
	for _, p := range pages {
		if p.home {
			continue
		}
		base := p.Slug
		if base == "" {
			base = "note"
		}
		slug := base
		for n := 2; taken[slug] != nil; n++ {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		if slug != p.Slug {
			if other := taken[p.Slug]; other == generated {
				warn("%s maps to URL %s, which is used by a tag page; it is published at %s instead",
					p.Source, pageURL(baseURL, p.Slug), pageURL(baseURL, slug))
			} else if other != nil {
				warn("%s and %s both map to URL %s; %s is published at %s instead",
					other.Source, p.Source, pageURL(baseURL, p.Slug), p.Source, pageURL(baseURL, slug))
			} else {
				warn("%s has no usable characters for a URL; it is published at %s",
					p.Source, pageURL(baseURL, slug))
			}
			p.Slug = slug
			p.URL = pageURL(baseURL, slug)
		}
		taken[slug] = p
	}
}
