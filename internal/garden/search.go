package garden

import (
	"bytes"
	"encoding/json"
	"html"
	"regexp"
	"strings"
)

// searchFile is the search index, fetched by static/search.js the first time
// the search box is used.
const searchFile = "search.json"

// searchEntry is one note in the search index.
type searchEntry struct {
	Title string   `json:"title"`
	URL   string   `json:"url"`
	Tags  []string `json:"tags,omitempty"`
	Text  string   `json:"text"`
}

var (
	// Elements whose content is not prose. MathML text is a jumble of
	// symbols, so equations are left out of the index.
	searchSkip = regexp.MustCompile(`(?is)<(math|script|style)\b.*?</(math|script|style)>`)
	blockTag   = regexp.MustCompile(`(?i)</?(p|h[1-6]|li|ul|ol|div|blockquote|pre|table|thead|tbody|tr|td|th|br|hr|figure|figcaption|dt|dd|section)\b[^>]*>`)
	htmlTag    = regexp.MustCompile(`<[^>]*>`)
	whitespace = regexp.MustCompile(`\s+`)
)

// plainText reduces rendered note HTML to its words for the search index.
func plainText(body string) string {
	s := searchSkip.ReplaceAllString(body, " ")
	s = blockTag.ReplaceAllString(s, " ") // words in separate blocks stay apart
	s = htmlTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.TrimSpace(whitespace.ReplaceAllString(s, " "))
}

// searchIndex returns the JSON search index for the given pages, in order.
func searchIndex(pages []*Page) ([]byte, error) {
	entries := make([]searchEntry, 0, len(pages))
	for _, p := range pages {
		e := searchEntry{Title: p.Title, URL: p.URL, Text: plainText(string(p.Body))}
		for _, t := range p.Tags {
			e.Tags = append(e.Tags, t.Name)
		}
		entries = append(entries, e)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(entries); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
