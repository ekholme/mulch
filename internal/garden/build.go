package garden

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ekholme/mulch/internal/markdown"
)

// Config controls a build.
type Config struct {
	ContentDir string // folder of Markdown notes
	OutDir     string // where the site is written
	BaseURL    string // path prefix for hosting under a subpath, e.g. "/garden"
	Drafts     bool   // include pages with `draft: true`

	// ProjectDir may hold templates/ and static/ folders whose files override
	// the defaults. Empty means the parent of ContentDir.
	ProjectDir string

	// Default templates and static files (embedded in the binary).
	Templates fs.FS
	Static    fs.FS

	Log io.Writer // warnings; nil means os.Stderr
}

// Stats summarises a build.
type Stats struct {
	Pages       int
	Tags        int // tag pages, not counting the /tags/ index
	Assets      int
	BrokenLinks int
	Skipped     int // notes left out because their frontmatter is invalid
	Warnings    int
	Duration    time.Duration
}

func (s Stats) String() string {
	skipped := ""
	if s.Skipped > 0 {
		skipped = fmt.Sprintf(", %d skipped", s.Skipped)
	}
	return fmt.Sprintf("%d pages, %d tags, %d assets, %d broken links%s, %s",
		s.Pages, s.Tags, s.Assets, s.BrokenLinks, skipped, s.Duration.Round(time.Millisecond))
}

// pageData is what every template receives.
type pageData struct {
	Site  Site
	Page  *Page   // the page being rendered (nil for 404 and tag pages)
	Pages []*Page // every page except the home page, sorted by title
	Tag   *Tag    // the tag being shown (tag.html only)
}

// Build renders the garden in cfg.ContentDir into cfg.OutDir.
func Build(cfg Config) (Stats, error) {
	start := time.Now()
	var stats Stats

	log := cfg.Log
	if log == nil {
		log = os.Stderr
	}
	warn := func(format string, args ...any) {
		stats.Warnings++
		fmt.Fprintf(log, "WARN "+format+"\n", args...)
	}
	cfg.BaseURL = normalizeBaseURL(cfg.BaseURL)
	if cfg.ProjectDir == "" {
		cfg.ProjectDir = filepath.Dir(filepath.Clean(cfg.ContentDir))
	}

	if info, err := os.Stat(cfg.ContentDir); err != nil {
		return stats, fmt.Errorf("content directory: %w", err)
	} else if !info.IsDir() {
		return stats, fmt.Errorf("content directory %s is not a directory", cfg.ContentDir)
	}

	tmpl, err := loadTemplates(cfg.Templates, filepath.Join(cfg.ProjectDir, "templates"))
	if err != nil {
		return stats, err
	}

	// 1. Discover.
	noteFiles, assetFiles, err := discover(cfg.ContentDir)
	if err != nil {
		return stats, err
	}
	var pages []*Page
	for _, rel := range noteFiles {
		p, err := loadPage(cfg.ContentDir, rel, cfg.BaseURL)
		if errors.Is(err, errFrontmatter) {
			// Skip rather than publish: the broken block may hold draft: true.
			warn("%s: skipped: %v", filepath.ToSlash(rel), err)
			stats.Skipped++
			continue
		}
		if err != nil {
			return stats, fmt.Errorf("%s: %w", filepath.Join(cfg.ContentDir, rel), err)
		}
		if p.Draft && !cfg.Drafts {
			continue
		}
		pages = append(pages, p)
	}
	if err := setUpdated(pages, cfg.ContentDir, warn); err != nil {
		return stats, err
	}
	assets := make([]asset, len(assetFiles))
	for i, rel := range assetFiles {
		assets[i] = asset{Source: filepath.ToSlash(rel), URL: assetURL(cfg.BaseURL, rel)}
	}

	tags := buildTags(pages, cfg.BaseURL)
	var reserved []string
	if len(tags) > 0 {
		reserved = append(reserved, tagsDir)
		for _, t := range allTags(tags) {
			reserved = append(reserved, tagsDir+"/"+t.Slug)
		}
	}
	uniqueSlugs(pages, reserved, cfg.BaseURL, warn)

	site := Site{Title: "Garden", BaseURL: cfg.BaseURL, Tags: tags}
	var home *Page
	for _, p := range pages {
		if p.IsHome() {
			home = p
			if t, ok := p.Frontmatter["title"].(string); ok && t != "" {
				site.Title = t
			}
			p.Title = site.Title
		}
	}

	// 2. Index.
	ix := newIndex(pages, assets, warn)

	// 3. Render bodies.
	for _, p := range pages {
		source := p.Source
		html, err := markdown.Render(p.raw, ix.resolver(p, &stats.BrokenLinks),
			func(msg string) { warn("%s: %s", source, msg) })
		if err != nil {
			return stats, fmt.Errorf("%s: %w", p.Source, err)
		}
		p.Body = template.HTML(html)
	}

	// 4. Backlinks.
	computeBacklinks(pages)

	// 5. Render pages.
	var listed []*Page
	for _, p := range pages {
		if !p.IsHome() {
			listed = append(listed, p)
		}
	}
	sortPages(listed)

	for _, p := range listed {
		data := pageData{Site: site, Page: p, Pages: listed}
		if err := writeTemplate(tmpl["page.html"], data, cfg.OutDir, p.OutputPath()); err != nil {
			return stats, err
		}
	}

	// 6. Home page and 404.
	if home == nil {
		home = &Page{Title: site.Title, URL: pageURL(cfg.BaseURL, "")}
	}
	if err := writeTemplate(tmpl["index.html"], pageData{Site: site, Page: home, Pages: listed}, cfg.OutDir, "index.html"); err != nil {
		return stats, err
	}
	if err := writeTemplate(tmpl["404.html"], pageData{Site: site, Pages: listed}, cfg.OutDir, "404.html"); err != nil {
		return stats, err
	}

	// Tag pages: an index of every tag, and one page per tag.
	if len(tags) > 0 {
		if err := writeTemplate(tmpl["tags.html"], pageData{Site: site, Pages: listed}, cfg.OutDir, filepath.Join(tagsDir, "index.html")); err != nil {
			return stats, err
		}
		for _, t := range allTags(tags) {
			data := pageData{Site: site, Pages: listed, Tag: t}
			out := filepath.Join(tagsDir, filepath.FromSlash(t.Slug), "index.html")
			if err := writeTemplate(tmpl["tag.html"], data, cfg.OutDir, out); err != nil {
				return stats, err
			}
			stats.Tags++
		}
	}

	// Search index: the home page (if it has content) and every other note.
	searchable := listed
	if home.Source != "" {
		searchable = append([]*Page{home}, listed...)
	}
	index, err := searchIndex(searchable)
	if err != nil {
		return stats, err
	}
	if err := writeFile(filepath.Join(cfg.OutDir, searchFile), index); err != nil {
		return stats, err
	}

	// 7. Assets: embedded static, the project's static/ on top, then the
	// content dir's own non-Markdown files.
	n, err := copyFS(cfg.Static, cfg.OutDir)
	if err != nil {
		return stats, err
	}
	stats.Assets += n
	if dir := filepath.Join(cfg.ProjectDir, "static"); isDir(dir) {
		n, err := copyFS(os.DirFS(dir), cfg.OutDir)
		if err != nil {
			return stats, err
		}
		stats.Assets += n
	}
	for _, a := range assets {
		if err := copyFile(filepath.Join(cfg.ContentDir, a.Source), filepath.Join(cfg.OutDir, a.Source)); err != nil {
			return stats, err
		}
	}
	stats.Assets += len(assets)

	stats.Pages = len(pages)
	if home.Source == "" {
		stats.Pages++ // the generated home page
	}
	stats.Duration = time.Since(start)
	return stats, nil
}

// setUpdated fills in Updated for pages without last_updated: the date of the
// file's last commit, or its modification time if it is not committed (or the
// content is not in git).
func setUpdated(pages []*Page, contentDir string, warn func(string, ...any)) error {
	var committed map[string]time.Time
	for _, p := range pages {
		if !p.Updated.IsZero() {
			continue
		}
		if committed == nil {
			committed = gitDates(contentDir, warn)
			if committed == nil {
				committed = map[string]time.Time{} // don't run git again
			}
		}
		if t, ok := committed[p.Source]; ok {
			p.Updated = t
			continue
		}
		info, err := os.Stat(filepath.Join(contentDir, filepath.FromSlash(p.Source)))
		if err != nil {
			return err
		}
		p.Updated = info.ModTime()
	}
	return nil
}

// normalizeBaseURL turns "garden", "/garden/" or "https://x.org/garden/" into a
// prefix without a trailing slash ("/garden", "https://x.org/garden"); "" and
// "/" become "".
func normalizeBaseURL(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s != "" && !strings.Contains(s, "://") && !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return s
}

var templateNames = []string{"page.html", "index.html", "404.html", "tags.html", "tag.html"}

// loadTemplates parses base.html together with each page template. A file in
// overrideDir replaces the embedded default of the same name.
func loadTemplates(defaults fs.FS, overrideDir string) (map[string]*template.Template, error) {
	read := func(name string) (string, error) {
		b, err := os.ReadFile(filepath.Join(overrideDir, name))
		if errors.Is(err, fs.ErrNotExist) {
			if defaults == nil {
				return "", fmt.Errorf("template %s: not found in %s", name, overrideDir)
			}
			b, err = fs.ReadFile(defaults, name)
		}
		if err != nil {
			return "", fmt.Errorf("template %s: %w", name, err)
		}
		return string(b), nil
	}

	baseSrc, err := read("base.html")
	if err != nil {
		return nil, err
	}
	base, err := template.New("base.html").Parse(baseSrc)
	if err != nil {
		return nil, fmt.Errorf("template base.html: %w", err)
	}

	out := map[string]*template.Template{}
	for _, name := range templateNames {
		src, err := read(name)
		if err != nil {
			return nil, err
		}
		t, err := template.Must(base.Clone()).Parse(src)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", name, err)
		}
		out[name] = t
	}
	return out, nil
}

func writeTemplate(t *template.Template, data pageData, outDir, rel string) error {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base.html", data); err != nil {
		return fmt.Errorf("rendering %s: %w", rel, err)
	}
	return writeFile(filepath.Join(outDir, rel), buf.Bytes())
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return writeFile(dst, b)
}

// copyFS copies every file in fsys into dir and returns how many it copied.
func copyFS(fsys fs.FS, dir string) (int, error) {
	if fsys == nil {
		return 0, nil
	}
	n := 0
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skipName(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		n++
		return writeFile(filepath.Join(dir, filepath.FromSlash(p)), b)
	})
	return n, err
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
