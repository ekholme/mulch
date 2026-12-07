// Package markdown renders Obsidian-flavoured Markdown to HTML: CommonMark plus
// GitHub extensions (tables, task lists, strikethrough, autolinks), footnotes,
// [[wikilinks]] and $math$ (as MathML), with Obsidian %%comments%% removed and
// relative Markdown links rewritten to published URLs.
package markdown

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

var md = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
		extension.Footnote,
		wikiLinkExtension{},
		mathExtension{},
	),
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(),
	),
	goldmark.WithRendererOptions(
		// Notes are the author's own, and Obsidian notes often contain raw
		// HTML, so pass it through rather than replacing it with comments.
		html.WithUnsafe(),
	),
)

// Render converts a Markdown body to HTML. Each [[wikilink]] is passed to
// resolve, which may be nil (every link is then treated as broken). Problems
// that do not stop rendering, such as invalid math, are passed to warn, which
// may be nil.
// Obsidian %%comments%% are removed first, so links inside them are ignored.
func Render(src []byte, resolve Resolver, warn func(msg string)) (string, error) {
	ctx := parser.NewContext()
	ctx.Set(resolverKey, resolve)
	ctx.Set(mathWarnKey, warn)

	var buf bytes.Buffer
	if err := md.Convert(stripComments(src), &buf, parser.WithContext(ctx)); err != nil {
		return "", err
	}
	return buf.String(), nil
}
