package markdown

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/wyatt915/treeblood"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Math in Obsidian's syntax is converted to MathML at build time, so pages
// need no JavaScript:
//
//	$x^2$            inline math
//	$$ x^2 $$        display math, on its own line or inside a paragraph
//	$$               display math over several lines
//	a &= b \\ c
//	$$
//
// Like Obsidian (and Pandoc), an inline $ must not be followed by a space,
// and the closing $ must not follow a space or be followed by a digit, so
// "$5 and $10" stays text. Write \$ for a literal dollar sign.

// KindMath is the AST node kind for inline math ($x$, or $$x$$ in a line).
var KindMath = ast.NewNodeKind("Math")

// KindMathBlock is the AST node kind for display math on its own lines.
var KindMathBlock = ast.NewNodeKind("MathBlock")

// mathData is shared by both math nodes.
type mathData struct {
	TeX     string // as written, without delimiters
	Display bool   // $$...$$ rather than $...$
	MathML  string // the rendered <math> element; empty if TeX is invalid
}

// Math is inline math.
type Math struct {
	ast.BaseInline
	mathData
}

// Kind implements ast.Node.
func (n *Math) Kind() ast.NodeKind { return KindMath }

// Dump implements ast.Node.
func (n *Math) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"TeX": n.TeX, "Display": fmt.Sprint(n.Display)}, nil)
}

// MathBlock is display math on lines of its own.
type MathBlock struct {
	ast.BaseBlock
	mathData
}

// Kind implements ast.Node.
func (n *MathBlock) Kind() ast.NodeKind { return KindMathBlock }

// Dump implements ast.Node.
func (n *MathBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"TeX": n.TeX}, nil)
}

// IsRaw implements ast.Node: the lines are TeX, not Markdown.
func (n *MathBlock) IsRaw() bool { return true }

var (
	mathDocKey  = parser.NewContextKey() // *treeblood.Pitziil, one per note
	mathWarnKey = parser.NewContextKey() // func(string), set by Render
)

// convert renders d.TeX to MathML. All math in a note shares one converter, so
// a \newcommand in one equation can be used by later ones. Invalid TeX leaves
// MathML empty and is reported through the warn function given to Render.
func (d *mathData) convert(pc parser.Context) {
	doc, _ := pc.Get(mathDocKey).(*treeblood.Pitziil)
	if doc == nil {
		doc = treeblood.NewDocument(nil, false)
		doc.PrintOneLine = true
		pc.Set(mathDocKey, doc)
	}
	var mml string
	var err error
	if d.Display {
		mml, err = doc.DisplayStyle(d.TeX)
	} else {
		mml, err = doc.TextStyle(d.TeX)
	}
	if err != nil {
		if warn, _ := pc.Get(mathWarnKey).(func(string)); warn != nil {
			delim := "$"
			if d.Display {
				delim = "$$"
			}
			warn(fmt.Sprintf("invalid math %s%s%s: %s", delim, strings.TrimSpace(d.TeX), delim, mathErrorText(err)))
		}
		return
	}
	d.MathML = sortAttributes(strings.TrimSpace(mml))
}

// mathErrorText is the plain-text part of a treeblood error, which may end in
// an HTML <pre> excerpt.
func mathErrorText(err error) string {
	msg, _, _ := strings.Cut(err.Error(), "<pre>")
	return strings.TrimSpace(msg)
}

var (
	mathTag  = regexp.MustCompile(`<([a-zA-Z][\w-]*)((?:\s+[^\s="<>/]+="[^"]*")+)\s*(/?)>`)
	mathAttr = regexp.MustCompile(`[^\s="<>/]+="[^"]*"`)
)

// sortAttributes puts each tag's attributes, and the declarations in its style
// attribute, in alphabetical order. treeblood writes them from Go maps, in a
// different order on every run; sorting keeps builds reproducible.
func sortAttributes(mml string) string {
	return mathTag.ReplaceAllStringFunc(mml, func(tag string) string {
		m := mathTag.FindStringSubmatch(tag)
		attrs := mathAttr.FindAllString(m[2], -1)
		for i, a := range attrs {
			if strings.HasPrefix(a, `style="`) {
				decls := strings.Split(strings.TrimSuffix(a[len(`style="`):], `"`), ";")
				kept := decls[:0]
				for _, d := range decls {
					if d = strings.TrimSpace(d); d != "" {
						kept = append(kept, d)
					}
				}
				sort.Strings(kept)
				attrs[i] = `style="` + strings.Join(kept, ";") + `;"`
			}
		}
		sort.Strings(attrs)
		return "<" + m[1] + " " + strings.Join(attrs, " ") + m[3] + ">"
	})
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

type mathInlineParser struct{}

func (mathInlineParser) Trigger() []byte { return []byte{'$'} }

func (mathInlineParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()

	if bytes.HasPrefix(line, []byte("$$")) {
		end := bytes.Index(line[2:], []byte("$$"))
		if end < 0 || util.IsBlank(line[2:2+end]) {
			return nil
		}
		n := &Math{mathData: mathData{TeX: string(line[2 : 2+end]), Display: true}}
		block.Advance(2 + end + 2)
		n.convert(pc)
		return n
	}

	if len(line) < 3 || isSpaceByte(line[1]) {
		return nil
	}
	for i := 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++ // \$ inside math is not a delimiter
		case '\n':
			return nil
		case '$':
			if isSpaceByte(line[i-1]) || (i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9') {
				continue // cannot close here ("$5 and $10")
			}
			n := &Math{mathData: mathData{TeX: string(line[1:i])}}
			block.Advance(i + 1)
			n.convert(pc)
			return n
		}
	}
	return nil
}

type mathBlockParser struct{}

// mathBlockDone marks a block whose closing $$ has been read.
var mathBlockDone = parser.NewContextKey()

func (mathBlockParser) Trigger() []byte { return []byte{'$'} }

func (mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	pos := pc.BlockOffset()
	if pos < 0 || !bytes.HasPrefix(line[pos:], []byte("$$")) {
		return nil, parser.NoChildren
	}
	rest := line[pos+2:]
	start := segment.Start + pos + 2
	node := &MathBlock{mathData: mathData{Display: true}}

	if end := bytes.Index(rest, []byte("$$")); end >= 0 {
		// $$ x $$ on one line: a block only if nothing follows it.
		if util.IsBlank(rest[:end]) || !util.IsBlank(rest[end+2:]) {
			return nil, parser.NoChildren
		}
		node.Lines().Append(text.NewSegment(start, start+end))
		pc.Set(mathBlockDone, node)
		return node, parser.NoChildren
	}
	// An opening $$ that is never closed is left as text rather than turning
	// the rest of the note into math.
	if !bytes.Contains(reader.Source()[segment.Stop:], []byte("$$")) {
		return nil, parser.NoChildren
	}
	if !util.IsBlank(rest) {
		node.Lines().Append(text.NewSegment(start, segment.Stop))
	}
	return node, parser.NoChildren
}

func (mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	if pc.Get(mathBlockDone) == node {
		return parser.Close
	}
	line, segment := reader.PeekLine()
	if line == nil {
		return parser.Close
	}
	if end := bytes.Index(line, []byte("$$")); end >= 0 {
		// Text after the closing $$ on the same line is dropped.
		if !util.IsBlank(line[:end]) {
			node.Lines().Append(text.NewSegment(segment.Start, segment.Start+end))
		}
		reader.AdvanceToEOL()
		return parser.Close
	}
	seg := segment
	seg.ForceNewline = true
	node.Lines().Append(seg)
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {
	if pc.Get(mathBlockDone) == node {
		pc.Set(mathBlockDone, nil)
	}
	n := node.(*MathBlock)
	var tex strings.Builder
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		tex.Write(seg.Value(reader.Source()))
	}
	n.TeX = strings.TrimSpace(tex.String())
	if n.TeX != "" {
		n.convert(pc)
	}
}

func (mathBlockParser) CanInterruptParagraph() bool { return true }
func (mathBlockParser) CanAcceptIndentedLine() bool { return false }

type mathRenderer struct{}

func (mathRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindMath, renderMath)
	reg.Register(KindMathBlock, renderMath)
}

func renderMath(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	var d *mathData
	block := false
	switch n := node.(type) {
	case *Math:
		d = &n.mathData
	case *MathBlock:
		d, block = &n.mathData, true
	}
	if block {
		w.WriteString(`<div class="math-display">`)
	}
	if d.MathML != "" {
		w.WriteString(d.MathML)
	} else {
		delim := "$"
		if d.Display {
			delim = "$$"
		}
		w.WriteString(`<code class="math-error">`)
		w.Write(util.EscapeHTML([]byte(delim + d.TeX + delim)))
		w.WriteString(`</code>`)
	}
	if block {
		w.WriteString("</div>\n")
	}
	return ast.WalkSkipChildren, nil
}

// mathExtension adds $math$ support to goldmark.
type mathExtension struct{}

func (mathExtension) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(
		// Before fenced code (700) and paragraphs (1000).
		parser.WithBlockParsers(util.Prioritized(mathBlockParser{}, 690)),
		// Before the link and wikilink parsers; code spans are parsed by
		// position, so `$x$` in backticks stays code.
		parser.WithInlineParsers(util.Prioritized(mathInlineParser{}, 150)),
	)
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(mathRenderer{}, 150),
	))
}
