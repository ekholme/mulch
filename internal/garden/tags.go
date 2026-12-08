package garden

import (
	"fmt"
	"sort"
	"strings"
)

// tagsDir is the URL folder that holds the tag pages: /tags/ lists every tag
// and /tags/baking/sourdough/ lists the notes tagged #baking/sourdough.
const tagsDir = "tags"

// Tag is one node of the tag tree. A note tagged "baking/sourdough" makes two
// tags, "baking" and its child "baking/sourdough", even if no note is tagged
// plain "baking".
type Tag struct {
	Name     string  // full name as first written, e.g. "baking/sourdough"
	Label    string  // the last segment, e.g. "sourdough"
	Slug     string  // e.g. "baking/sourdough"; "" for the root of the tree
	URL      string  // e.g. "/tags/baking/sourdough/"
	Parent   *Tag    // nil for top-level tags
	Children []*Tag  // sorted by slug
	Pages    []*Page // notes tagged with exactly this tag, sorted by title
}

// String is the tag's full name, so templates can print a tag with {{ . }}.
func (t *Tag) String() string { return t.Name }

// Root is the top-level tag this tag belongs to (itself if top-level).
func (t *Tag) Root() *Tag {
	for t.Parent != nil {
		t = t.Parent
	}
	return t
}

// SectionURL is where a note's tag link goes: this tag's section on its
// top-level tag's page, so #baking/sourdough opens /tags/baking/ (with every
// #baking note and each nested tag) scrolled to the sourdough section.
func (t *Tag) SectionURL() string {
	if t.Parent == nil {
		return t.URL
	}
	return t.Root().URL + "#" + t.Slug
}

// Ancestors returns the tag's parents, outermost first.
func (t *Tag) Ancestors() []*Tag {
	var out []*Tag
	for p := t.Parent; p != nil; p = p.Parent {
		out = append([]*Tag{p}, out...)
	}
	return out
}

// Subtree returns the tag followed by all its descendants, depth first.
func (t *Tag) Subtree() []*Tag {
	out := []*Tag{t}
	for _, c := range t.Children {
		out = append(out, c.Subtree()...)
	}
	return out
}

// Count is the number of distinct notes tagged with this tag or a nested one.
func (t *Tag) Count() int {
	seen := map[*Page]bool{}
	for _, s := range t.Subtree() {
		for _, p := range s.Pages {
			seen[p] = true
		}
	}
	return len(seen)
}

// tagSegmentSlug turns one segment of a tag into a URL path segment. A
// segment with no usable characters (e.g. only an emoji) is hex-encoded so it
// still gets a unique, stable URL.
func tagSegmentSlug(seg string) string {
	if s := Slugify(strings.ReplaceAll(seg, "/", "")); s != "" {
		return s
	}
	return fmt.Sprintf("%x", seg)
}

// buildTags turns every page's frontmatter tags into a tree and sets each
// page's Tags. Tags are matched case-insensitively ("Baking" and "baking" are
// one tag, named as first seen in source order). It returns the top-level
// tags, sorted by slug.
func buildTags(pages []*Page, baseURL string) []*Tag {
	root := &Tag{}
	bySlug := map[string]*Tag{}

	get := func(name string) *Tag {
		t := root
		var slugs []string
		for _, seg := range strings.Split(name, "/") {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				continue
			}
			slugs = append(slugs, tagSegmentSlug(seg))
			slug := strings.Join(slugs, "/")
			child := bySlug[slug]
			if child == nil {
				name := seg
				if t != root {
					name = t.Name + "/" + seg
				}
				child = &Tag{
					Name:  name,
					Label: seg,
					Slug:  slug,
					URL:   pageURL(baseURL, tagsDir+"/"+slug),
				}
				if t != root {
					child.Parent = t
				}
				t.Children = append(t.Children, child)
				bySlug[slug] = child
			}
			t = child
		}
		if t == root {
			return nil
		}
		return t
	}

	for _, p := range pages {
		p.Tags = nil
		seen := map[*Tag]bool{}
		for _, name := range p.tagNames {
			t := get(name)
			if t == nil || seen[t] {
				continue
			}
			seen[t] = true
			p.Tags = append(p.Tags, t)
			t.Pages = append(t.Pages, p)
		}
	}

	for _, t := range root.Subtree() {
		sortPages(t.Pages)
		sort.SliceStable(t.Children, func(i, j int) bool {
			return t.Children[i].Slug < t.Children[j].Slug
		})
	}
	return root.Children
}

// allTags flattens a tag tree, depth first.
func allTags(roots []*Tag) []*Tag {
	var out []*Tag
	for _, t := range roots {
		out = append(out, t.Subtree()...)
	}
	return out
}
