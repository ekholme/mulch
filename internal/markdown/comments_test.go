package markdown

import (
	"strings"
	"testing"
)

func TestStripComments(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"none", "plain text\n", "plain text\n"},
		{"inline", "a %%secret%% b\n", "a  b\n"},
		{"two inline", "%%x%%a%%y%%b", "ab"},
		{"block", "para1\n%%\nsecret\n\nmore\n%%\npara2\n", "para1\n\npara2\n"},
		{"unclosed runs to end", "keep\n%% secret\nalso secret\n", "keep\n"},
		{"inline code kept", "`%%x%%` and %%y%%", "`%%x%%` and "},
		{"double-tick code kept", "``a`%%b%%`` %%c%%", "``a`%%b%%`` "},
		{"unmatched tick is literal", "` %%x%% y", "`  y"},
		{"code span across lines", "`a\n%%b%%` %%c%%", "`a\n%%b%%` "},
		{"fenced code kept", "```\n%%x%%\n```\n%%y%%\n", "```\n%%x%%\n```\n\n"},
		{"tilde fence", "~~~go\n%%x%%\n~~~\n", "~~~go\n%%x%%\n~~~\n"},
		{"longer closing fence", "```\n%%x%%\n````\n%%y%%", "```\n%%x%%\n````\n"},
		{"fence inside comment is commented", "%%\n```\n%%\nshown", "\nshown"},
		{"wikilink in comment", "a %%[[Secret]]%% b", "a  b"},
		{"single percent", "100% sure, 50 % off", "100% sure, 50 % off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(stripComments([]byte(tt.in))); got != tt.want {
				t.Errorf("stripComments(%q)\n got: %q\nwant: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRenderDropsComments(t *testing.T) {
	var seen []string
	got, err := Render([]byte("hi %%[[Hidden]] private%% there"), func(l *WikiLink) (string, bool) {
		seen = append(seen, l.Target)
		return "", false
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "private") || len(seen) != 0 {
		t.Errorf("comment leaked: %q, links seen %v", got, seen)
	}
}
