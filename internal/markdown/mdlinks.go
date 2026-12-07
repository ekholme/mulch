package markdown

import (
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// mdLinkTransformer resolves ordinary Markdown links and images whose
// destination is a relative path, such as [x](Other%20Note.md#Heading) or
// ![](../attachments/pic.png). Those paths are relative to the note's source
// file, which is published one folder deeper (foo.md becomes foo/index.html),
// so none of them would work as written.
//
// Each is passed to the Resolver as a WikiLink with Relative set. A resolved
// link gets the published URL; an unresolved one keeps its destination and
// gets class="broken-link". Absolute URLs, "/rooted" paths and "#fragments"
// are left alone.
type mdLinkTransformer struct{}

func (mdLinkTransformer) Transform(doc *ast.Document, _ text.Reader, pc parser.Context) {
	resolve, _ := pc.Get(resolverKey).(Resolver)
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dest *[]byte
		embed := false
		switch n := n.(type) {
		case *ast.Link:
			dest = &n.Destination
		case *ast.Image:
			dest, embed = &n.Destination, true
		default:
			return ast.WalkContinue, nil
		}

		target, fragment, ok := relativeTarget(string(*dest))
		if !ok {
			return ast.WalkContinue, nil
		}
		l := &WikiLink{Target: target, Fragment: fragment, Embed: embed, Relative: true}
		if resolve != nil {
			l.URL, l.Resolved = resolve(l)
		}
		if !l.Resolved {
			n.SetAttributeString("class", []byte("broken-link"))
			return ast.WalkContinue, nil
		}
		if fragment != "" {
			if strings.EqualFold(path.Ext(target), ".md") {
				fragment = HeadingID(fragment)
			}
			l.URL += "#" + fragment
		}
		*dest = []byte(l.URL)
		return ast.WalkContinue, nil
	})
}

// relativeTarget splits a link destination into an unescaped relative path and
// its fragment. ok is false for anything that is not a relative path.
func relativeTarget(dest string) (target, fragment string, ok bool) {
	if dest == "" || dest[0] == '/' || dest[0] == '#' || dest[0] == '?' {
		return "", "", false
	}
	if u, err := url.Parse(dest); err == nil && (u.Scheme != "" || u.Host != "") {
		return "", "", false
	}
	if i := strings.IndexByte(dest, ':'); i >= 0 && !strings.ContainsAny(dest[:i], "/#?") {
		return "", "", false // a scheme that url.Parse rejected, e.g. "obsidian:x%"
	}
	target, fragment, _ = strings.Cut(dest, "#")
	target, _, _ = strings.Cut(target, "?")
	if t, err := url.PathUnescape(target); err == nil {
		target = t
	}
	if f, err := url.PathUnescape(fragment); err == nil {
		fragment = f
	}
	return target, fragment, target != ""
}
