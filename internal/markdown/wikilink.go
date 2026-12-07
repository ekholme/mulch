package markdown

import (
	"bytes"
	"fmt"
	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// KindWikiLink is the AST node kind for a [[wikilink]].
var KindWikiLink = ast.NewNodeKind("WikiLink")

// WikiLink is an Obsidian-style link: [[Target#Fragment|Label]], or an embed
// when written as ![[Target]].
type WikiLink struct {
	ast.BaseInline

	Target   string // note name or file name, as written
	Fragment string // heading after '#', as written (may be empty)
	Label    string // text after '|' (may be empty)
	Embed    bool   // written with a leading '!'

	// Relative marks an ordinary Markdown link or image, [x](path), whose
	// Target is a path relative to the current note rather than a note name.
	Relative bool

	// Filled in at parse time by the Resolver.
	URL      string
	Resolved bool
}

// Kind implements ast.Node.
func (n *WikiLink) Kind() ast.NodeKind { return KindWikiLink }

// Dump implements ast.Node.
func (n *WikiLink) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Target":   n.Target,
		"Fragment": n.Fragment,
		"Label":    n.Label,
		"Embed":    fmt.Sprint(n.Embed),
		"URL":      n.URL,
	}, nil)
}

// DisplayText is what the link displays: the label if given, else the target (and
// heading, if any).
func (n *WikiLink) DisplayText() string {
	switch {
	case n.Label != "":
		return n.Label
	case n.Target == "":
		return n.Fragment
	case n.Fragment != "":
		return n.Target + " > " + n.Fragment
	default:
		return n.Target
	}
}

// IsImage reports whether the target looks like an image file.
func (n *WikiLink) IsImage() bool {
	switch strings.ToLower(path.Ext(n.Target)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".avif", ".bmp":
		return true
	}
	return false
}

// Resolver maps a wikilink to a URL. It returns ok=false when the target does
// not exist. It is called once per link at parse time: wikilinks in document
// order, then relative Markdown links (see WikiLink.Relative).
// A link with an empty Target (e.g. [[#Heading]]) points within the current
// page and is not passed to the Resolver.
type Resolver func(link *WikiLink) (url string, ok bool)

var resolverKey = parser.NewContextKey()

// parseWikiLink parses the inside of [[...]] (without the brackets).
func parseWikiLink(inner string) (target, fragment, label string) {
	target = inner
	if i := strings.IndexByte(target, '|'); i >= 0 {
		target, label = target[:i], strings.TrimSpace(target[i+1:])
		// Inside Markdown tables Obsidian writes the pipe as `\|`.
		target = strings.TrimSuffix(target, `\`)
	}
	if i := strings.IndexByte(target, '#'); i >= 0 {
		target, fragment = target[:i], strings.TrimSpace(target[i+1:])
	}
	return strings.TrimSpace(target), fragment, label
}

type wikiLinkParser struct{}

func (wikiLinkParser) Trigger() []byte { return []byte{'!', '['} }

func (wikiLinkParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	embed := false
	open := 2
	if bytes.HasPrefix(line, []byte("![[")) {
		embed, open = true, 3
	} else if !bytes.HasPrefix(line, []byte("[[")) {
		return nil // an ordinary link or image: let goldmark handle it
	}

	end := bytes.Index(line[open:], []byte("]]"))
	if end < 0 {
		return nil
	}
	inner := string(line[open : open+end])
	if strings.TrimSpace(inner) == "" || strings.ContainsAny(inner, "[\n") {
		return nil
	}
	block.Advance(open + end + 2)

	n := &WikiLink{Embed: embed}
	n.Target, n.Fragment, n.Label = parseWikiLink(inner)

	if n.Target == "" {
		n.URL, n.Resolved = "", true
	} else if r, ok := pc.Get(resolverKey).(Resolver); ok && r != nil {
		n.URL, n.Resolved = r(n)
	}
	if n.Resolved && n.Fragment != "" && !(n.Embed && n.IsImage()) {
		n.URL += "#" + HeadingID(n.Fragment)
	}
	return n
}

type wikiLinkRenderer struct{}

func (wikiLinkRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindWikiLink, renderWikiLink)
}

func renderWikiLink(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*WikiLink)
	label := util.EscapeHTML([]byte(n.DisplayText()))

	switch {
	case !n.Resolved:
		w.WriteString(`<span class="broken-link">`)
		w.Write(label)
		w.WriteString(`</span>`)
	case n.Embed && n.IsImage():
		alt := n.Label
		if alt == "" {
			alt = path.Base(n.Target)
		}
		w.WriteString(`<img src="`)
		w.Write(util.EscapeHTML(util.URLEscape([]byte(n.URL), true)))
		w.WriteString(`" alt="`)
		w.Write(util.EscapeHTML([]byte(alt)))
		w.WriteString(`">`)
	default:
		w.WriteString(`<a class="internal-link" href="`)
		w.Write(util.EscapeHTML(util.URLEscape([]byte(n.URL), true)))
		w.WriteString(`">`)
		w.Write(label)
		w.WriteString(`</a>`)
	}
	return ast.WalkContinue, nil
}

// wikiLinkExtension adds [[wikilink]] support to goldmark.
type wikiLinkExtension struct{}

func (wikiLinkExtension) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithInlineParsers(
		// 199 runs just before goldmark's link parser (200).
		util.Prioritized(wikiLinkParser{}, 199),
	))
	m.Parser().AddOptions(parser.WithASTTransformers(
		util.Prioritized(mdLinkTransformer{}, 100),
	))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(wikiLinkRenderer{}, 199),
	))
}

// HeadingID turns heading text into the id goldmark's auto heading IDs
// generate, so [[Note#Some Heading]] lands on the right anchor.
// It mirrors goldmark's (unexported) default: ASCII letters and digits are
// kept and lowercased, spaces, '-' and '_' become '-', everything else is
// dropped.
func HeadingID(heading string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(heading) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + 'a' - 'A')
		case r == ' ' || r == '\t' || r == '-' || r == '_':
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "heading"
	}
	return b.String()
}
