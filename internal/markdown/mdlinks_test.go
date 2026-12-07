package markdown

import (
	"strings"
	"testing"
)

func TestRelativeTarget(t *testing.T) {
	tests := []struct {
		dest, target, fragment string
		ok                     bool
	}{
		{"Note.md", "Note.md", "", true},
		{"../dir/My%20Note.md#Some%20Heading", "../dir/My Note.md", "Some Heading", true},
		{"pic.png?v=2", "pic.png", "", true},
		{"https://example.com/a.md", "", "", false},
		{"//example.com/a", "", "", false},
		{"mailto:me@example.com", "", "", false},
		{"obsidian://open?vault=x", "", "", false},
		{"/rooted/path", "", "", false},
		{"#heading", "", "", false},
		{"", "", "", false},
	}
	for _, tt := range tests {
		target, fragment, ok := relativeTarget(tt.dest)
		if target != tt.target || fragment != tt.fragment || ok != tt.ok {
			t.Errorf("relativeTarget(%q) = %q, %q, %v; want %q, %q, %v",
				tt.dest, target, fragment, ok, tt.target, tt.fragment, tt.ok)
		}
	}
}

func TestRenderMarkdownLinks(t *testing.T) {
	var seen []string
	resolve := func(l *WikiLink) (string, bool) {
		if !l.Relative {
			t.Errorf("wikilink-only resolver saw %+v", l)
		}
		seen = append(seen, l.Target)
		switch l.Target {
		case "Foo Bar.md":
			return "/foo-bar/", true
		case "img/pic.png":
			return "/img/pic.png", true
		case "doc.pdf":
			return "/doc.pdf", true
		}
		return "", false
	}
	tests := []struct{ name, in, want string }{
		{"note", "[x](Foo%20Bar.md)",
			`<p><a href="/foo-bar/">x</a></p>`},
		{"note heading", "[x](<Foo Bar.md#Some Heading>)",
			`<p><a href="/foo-bar/#some-heading">x</a></p>`},
		{"asset fragment kept", "[x](doc.pdf#page=2)",
			`<p><a href="/doc.pdf#page=2">x</a></p>`},
		{"image", "![alt](img/pic.png)",
			`<p><img src="/img/pic.png" alt="alt"></p>`},
		{"broken", "[x](Gone.md)",
			`<p><a href="Gone.md" class="broken-link">x</a></p>`},
		{"absolute untouched", "[x](https://example.com/Foo%20Bar.md)",
			`<p><a href="https://example.com/Foo%20Bar.md">x</a></p>`},
		{"fragment untouched", "[x](#top)",
			`<p><a href="#top">x</a></p>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Render([]byte(tt.in), resolve, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got = strings.TrimSpace(got); got != tt.want {
				t.Errorf("Render(%q)\n got: %s\nwant: %s", tt.in, got, tt.want)
			}
		})
	}
}
