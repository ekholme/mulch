package markdown

import (
	"strings"
	"testing"
)

func TestParseWikiLink(t *testing.T) {
	tests := []struct {
		in, target, fragment, label string
	}{
		{"Foo", "Foo", "", ""},
		{"Foo|Bar", "Foo", "", "Bar"},
		{"Foo#Heading", "Foo", "Heading", ""},
		{"Foo#Heading|Bar", "Foo", "Heading", "Bar"},
		{"#Heading", "", "Heading", ""},
		{` Foo \| Bar `, "Foo", "", "Bar"},
		{"dir/Foo", "dir/Foo", "", ""},
	}
	for _, tt := range tests {
		target, fragment, label := parseWikiLink(tt.in)
		if target != tt.target || fragment != tt.fragment || label != tt.label {
			t.Errorf("parseWikiLink(%q) = (%q, %q, %q), want (%q, %q, %q)",
				tt.in, target, fragment, label, tt.target, tt.fragment, tt.label)
		}
	}
}

func TestRender(t *testing.T) {
	resolve := func(l *WikiLink) (string, bool) {
		switch strings.ToLower(l.Target) {
		case "foo":
			return "/foo/", true
		case "pic.png":
			return "/img/pic.png", true
		}
		return "", false
	}

	tests := []struct {
		name, in, want string
	}{
		{"plain", "[[Foo]]",
			`<p><a class="internal-link" href="/foo/">Foo</a></p>`},
		{"alias", "see [[foo|the foo]].",
			`<p>see <a class="internal-link" href="/foo/">the foo</a>.</p>`},
		{"heading", "[[Foo#Some Heading]]",
			`<p><a class="internal-link" href="/foo/#some-heading">Foo &gt; Some Heading</a></p>`},
		{"same page", "[[#Top]]",
			`<p><a class="internal-link" href="#top">Top</a></p>`},
		{"broken", "[[Nope]]",
			`<p><span class="broken-link">Nope</span></p>`},
		{"escaped", "[[Nope|<b>]]",
			`<p><span class="broken-link">&lt;b&gt;</span></p>`},
		{"image embed", "![[pic.png]]",
			`<p><img src="/img/pic.png" alt="pic.png"></p>`},
		{"note embed renders as link", "![[Foo]]",
			`<p><a class="internal-link" href="/foo/">Foo</a></p>`},
		{"normal link untouched", "[x](/y)",
			`<p><a href="/y">x</a></p>`},
		{"normal image untouched", "![x](/y.png)",
			`<p><img src="/y.png" alt="x"></p>`},
		{"unclosed", "[[Foo",
			`<p>[[Foo</p>`},
		{"code span", "`[[Foo]]`",
			`<p><code>[[Foo]]</code></p>`},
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

func TestResolverSeesEveryLink(t *testing.T) {
	var seen []string
	_, err := Render([]byte("[[A]] and [[B|b]] and ![[C]]"), func(l *WikiLink) (string, bool) {
		seen = append(seen, l.Target)
		return "", false
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(seen, ","); got != "A,B,C" {
		t.Errorf("resolver saw %q, want A,B,C", got)
	}
}

func TestHeadingID(t *testing.T) {
	tests := map[string]string{
		"Some Heading":     "some-heading",
		"  What's new?  ":  "whats-new",
		"snake_case Title": "snake-case-title",
		"!!!":              "heading",
	}
	for in, want := range tests {
		if got := HeadingID(in); got != want {
			t.Errorf("HeadingID(%q) = %q, want %q", in, got, want)
		}
	}
}
