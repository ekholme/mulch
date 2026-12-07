package markdown

import (
	"strings"
	"testing"
)

func mathHTML(t *testing.T, in string) (string, []string) {
	t.Helper()
	var warnings []string
	got, err := Render([]byte(in), nil, func(msg string) { warnings = append(warnings, msg) })
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(got), warnings
}

func TestMathDelimiters(t *testing.T) {
	inline := `<math class="math-textstyle" display="inline"`
	display := `<math class="math-displaystyle" display="block"`
	tests := []struct {
		name, in string
		want     []string // substrings of the output, in order
		notWant  string   // must not appear
	}{
		{"inline", "Energy $E=mc^2$ here.", []string{"<p>Energy ", inline, "<mi>E</mi>", "</math> here.</p>"}, "$"},
		{"inline $$ in a paragraph", "so $$x^2$$ is", []string{"<p>so ", display, "</math> is</p>"}, "$"},
		{"block on one line", "$$ x^2 $$", []string{`<div class="math-display">` + display, "</math></div>"}, "<p>"},
		{"block over lines", "$$\n\\begin{aligned}\na &= b \\\\\nc &= d\n\\end{aligned}\n$$", []string{`<div class="math-display">` + display, "<mtable", "</div>"}, "<p>"},
		{"block in paragraph flow", "Before\n$$\nx\n$$\nAfter", []string{"<p>Before</p>", `<div class="math-display">`, "<p>After</p>"}, "$"},
		{"block lines are not Markdown", "$$\n- a\n# b\n$$", []string{`<div class="math-display">`}, "<li>"},
		{"block in a quote", "> $$\n> x\n> $$", []string{"<blockquote>", `<div class="math-display">`}, "$"},
		{"prices are not math", "It costs $5 and $10.", []string{"<p>It costs $5 and $10.</p>"}, "<math"},
		{"space after opening $", "a $ b$ c", []string{"<p>a $ b$ c</p>"}, "<math"},
		{"space before closing $", "a $b $ c", []string{"<p>a $b $ c</p>"}, "<math"},
		{"escaped dollar", `a \$x$ b`, []string{"<p>a $x$ b</p>"}, "<math"},
		{"escaped dollar inside math", `$a \$ b$`, []string{inline}, "<p>$"},
		{"code span", "`$x$` and $y$", []string{"<code>$x$</code>", inline, "<mi>y</mi>"}, "<mi>x</mi>"},
		{"fenced code", "```\n$$\nx\n$$\n```", []string{"<pre><code>$$\nx\n$$\n</code></pre>"}, "<math"},
		{"unclosed block stays text", "$$\nnever closed", []string{"<p>$$\nnever closed</p>"}, "<math"},
		{"less-than is escaped", "$x < y$", []string{"<mo>&lt;</mo>"}, "<mo><</mo>"},
		{"macros carry across a note", `$$\newcommand{\R}{\mathbb{R}}$$ and $x \in \R$`, []string{"<mi>ℝ</mi>"}, "merror"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, warnings := mathHTML(t, tt.in)
			rest := got
			for _, w := range tt.want {
				i := strings.Index(rest, w)
				if i < 0 {
					t.Fatalf("output lacks %q (in order)\n got: %s", w, got)
				}
				rest = rest[i+len(w):]
			}
			if tt.notWant != "" && strings.Contains(got, tt.notWant) {
				t.Errorf("output contains %q\n got: %s", tt.notWant, got)
			}
			if len(warnings) != 0 {
				t.Errorf("unexpected warnings: %q", warnings)
			}
		})
	}
}

func TestInvalidMath(t *testing.T) {
	got, warnings := mathHTML(t, `see $\frac{1}{$ and`)
	want := `<p>see <code class="math-error">$\frac{1}{$</code> and</p>`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], `invalid math $\frac{1}{$: `) || strings.Contains(warnings[0], "<pre>") {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestMathIsDeterministic(t *testing.T) {
	src := "$$\n\\begin{pmatrix} 1 & 2 \\\\ 3 & 4 \\end{pmatrix} \\sum_{i=1}^n \\mathcal{L}\n$$"
	first, _ := mathHTML(t, src)
	for i := 0; i < 20; i++ {
		if again, _ := mathHTML(t, src); again != first {
			t.Fatalf("output differs between runs:\n%s\n%s", first, again)
		}
	}
}

func TestSortAttributes(t *testing.T) {
	in := `<math xmlns="x" display="block" style="b: 2;a:1;"><mi class="c" a="1">x</mi><mo>&lt;</mo></math>`
	want := `<math display="block" style="a:1;b: 2;" xmlns="x"><mi a="1" class="c">x</mi><mo>&lt;</mo></math>`
	if got := sortAttributes(in); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
