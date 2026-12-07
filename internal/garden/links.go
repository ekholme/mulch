package garden

import (
	"path"
	"sort"
	"strings"

	"github.com/ekholme/mulch/internal/markdown"
)

// index maps the names a wikilink may use to the page or asset it means.
type index struct {
	bySlug   map[string]*Page
	bySource map[string]*Page // lowercased source path, e.g. "notes/foo.md"
	byName   map[string]*Page // lowercased file name, without extension
	byAlias  map[string]*Page // lowercased alias
	assets   map[string]string
	warn     func(format string, args ...any)
}

// newIndex builds the link index. When two pages claim the same key the first
// one (in source order) wins and a warning is logged.
func newIndex(pages []*Page, assets []asset, warn func(string, ...any)) *index {
	ix := &index{
		bySlug:   map[string]*Page{},
		bySource: map[string]*Page{},
		byName:   map[string]*Page{},
		byAlias:  map[string]*Page{},
		assets:   map[string]string{},
		warn:     warn,
	}
	add := func(m map[string]*Page, kind, key string, p *Page) {
		if other, ok := m[key]; ok && other != p {
			warn("%s %q is used by both %s and %s; links go to %s",
				kind, key, other.Source, p.Source, other.Source)
			return
		}
		m[key] = p
	}
	for _, p := range pages {
		ix.bySource[strings.ToLower(p.Source)] = p
		add(ix.bySlug, "slug", p.Slug, p)
		add(ix.byName, "note name", nameKey(p.Source), p)
		for _, a := range p.Aliases {
			add(ix.byAlias, "alias", strings.ToLower(a), p)
		}
	}
	for _, a := range assets {
		lower := strings.ToLower(a.Source)
		ix.assets[lower] = a.URL
		if base := path.Base(lower); ix.assets[base] == "" {
			ix.assets[base] = a.URL
		}
	}
	return ix
}

// nameKey is the case-insensitive file name of a note, without extension.
func nameKey(source string) string {
	base := path.Base(source)
	return strings.ToLower(strings.TrimSuffix(base, path.Ext(base)))
}

// page resolves a wikilink target to a page: exact slug, then file name, then
// alias.
func (ix *index) page(target string) *Page {
	t := strings.TrimSuffix(strings.TrimSpace(target), ".md")
	if p, ok := ix.bySlug[Slugify(t)]; ok {
		return p
	}
	if p, ok := ix.byName[nameKey(t)]; ok {
		return p
	}
	return ix.byAlias[strings.ToLower(t)]
}

// asset resolves a wikilink target to a non-note file, by path or file name.
func (ix *index) asset(target string) (string, bool) {
	t := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(target), "/"))
	if u, ok := ix.assets[t]; ok {
		return u, true
	}
	u, ok := ix.assets[path.Base(t)]
	return u, ok
}

// resolver returns the markdown.Resolver used while rendering from. It records
// from's outbound links, and counts broken links into *broken.
func (ix *index) resolver(from *Page, broken *int) markdown.Resolver {
	seen := map[*Page]bool{}
	return func(l *markdown.WikiLink) (string, bool) {
		p := ix.page(l.Target)
		if l.Relative {
			// A path relative to this note first, then the same lookup as a
			// wikilink (Obsidian's "shortest path" links are bare file names).
			rel := strings.ToLower(path.Join(path.Dir(from.Source), l.Target))
			if rp := ix.bySource[rel]; rp != nil {
				p = rp
			} else if rp := ix.bySource[rel+".md"]; rp != nil {
				p = rp
			} else if u, ok := ix.assets[rel]; ok {
				return u, true
			}
		}
		if p != nil {
			if l.Embed {
				ix.warn("%s: note embeds are not supported yet; ![[%s]] is rendered as a link",
					from.Source, l.Target)
			}
			if p != from && !seen[p] {
				seen[p] = true
				from.Links = append(from.Links, p)
			}
			return p.URL, true
		}
		if u, ok := ix.asset(l.Target); ok {
			return u, true
		}
		*broken++
		if l.Relative {
			ix.warn("%s: broken link (%s)", from.Source, l.Target)
		} else {
			ix.warn("%s: broken wikilink [[%s]]", from.Source, l.Target)
		}
		return "", false
	}
}

// computeBacklinks inverts every page's Links into Backlinks.
func computeBacklinks(pages []*Page) {
	for _, p := range pages {
		p.Backlinks = nil
	}
	for _, p := range pages {
		for _, target := range p.Links {
			target.Backlinks = append(target.Backlinks, p)
		}
	}
	for _, p := range pages {
		sortPages(p.Backlinks)
	}
}

// sortPages orders pages by title (case-insensitive), then source path.
func sortPages(pages []*Page) {
	sort.SliceStable(pages, func(i, j int) bool {
		a, b := strings.ToLower(pages[i].Title), strings.ToLower(pages[j].Title)
		if a != b {
			return a < b
		}
		return pages[i].Source < pages[j].Source
	})
}
