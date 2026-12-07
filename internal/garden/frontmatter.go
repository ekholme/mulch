package garden

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// errFrontmatter marks a note whose YAML frontmatter cannot be parsed.
var errFrontmatter = errors.New("invalid frontmatter")

// splitFrontmatter separates a leading YAML block delimited by "---" lines from
// the Markdown body. A file without frontmatter returns an empty map and the
// whole input as the body.
func splitFrontmatter(src []byte) (map[string]any, []byte, error) {
	fm := map[string]any{}
	src = bytes.TrimPrefix(src, []byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM

	first, rest, ok := cutLine(src)
	if !ok || strings.TrimRight(string(first), " \t\r") != "---" {
		return fm, src, nil
	}

	var yamlBlock []byte
	for len(rest) > 0 {
		var line []byte
		line, rest, _ = cutLine(rest)
		if strings.TrimRight(string(line), " \t\r") == "---" {
			if err := yaml.Unmarshal(yamlBlock, &fm); err != nil {
				return nil, nil, fmt.Errorf("%w: %w", errFrontmatter, err)
			}
			if fm == nil { // an empty block unmarshals to nil
				fm = map[string]any{}
			}
			return fm, rest, nil
		}
		yamlBlock = append(yamlBlock, line...)
		yamlBlock = append(yamlBlock, '\n')
	}
	// An opening "---" with no closing one is a thematic break, not frontmatter.
	return fm, src, nil
}

// cutLine splits off the first line (without its "\n"). ok is false for empty
// input.
func cutLine(b []byte) (line, rest []byte, ok bool) {
	if len(b) == 0 {
		return nil, nil, false
	}
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return b[:i], b[i+1:], true
	}
	return b, nil, true
}

// stringList reads a frontmatter value that may be a single string, a
// comma-separated string, or a list.
func stringList(v any) []string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#")); s != "" {
			out = append(out, s)
		}
	}
	switch v := v.(type) {
	case string:
		for _, s := range strings.Split(v, ",") {
			add(s)
		}
	case []any:
		for _, item := range v {
			if item != nil {
				add(fmt.Sprint(item))
			}
		}
	}
	return out
}

var dateLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

// parseDate reads a frontmatter date. YAML already turns most dates into
// time.Time; strings in a few common layouts are parsed too.
func parseDate(v any) time.Time {
	switch v := v.(type) {
	case time.Time:
		return v
	case string:
		for _, layout := range dateLayouts {
			if t, err := time.Parse(layout, strings.TrimSpace(v)); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}
