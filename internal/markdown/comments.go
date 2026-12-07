package markdown

import "bytes"

// stripComments removes Obsidian comments (%%...%%) from a Markdown body before
// it is parsed. A comment may span lines and paragraphs; one that is never
// closed runs to the end of the note, as in Obsidian. Comments are private
// notes, so when in doubt this errs towards removing text: only %% inside
// fenced code blocks and inline code spans is kept.
func stripComments(src []byte) []byte {
	if !bytes.Contains(src, []byte("%%")) {
		return src
	}
	out := make([]byte, 0, len(src))
	var fence []byte // the opening fence (e.g. "```") while inside a fenced block
	inComment := false

	for len(src) > 0 {
		line := src
		if i := bytes.IndexByte(src, '\n'); i >= 0 {
			line = src[:i+1]
		}

		if fence != nil {
			out = append(out, line...)
			if closesFence(line, fence) {
				fence = nil
			}
			src = src[len(line):]
			continue
		}
		if !inComment {
			if f := openFence(line); f != nil {
				fence = f
				out = append(out, line...)
				src = src[len(line):]
				continue
			}
		}

		// Scan the line. An inline code span may continue onto later lines of
		// the same paragraph, so scanning works on the rest of the source.
		i := 0
		for i < len(line) {
			if inComment {
				end := bytes.Index(line[i:], []byte("%%"))
				if end < 0 {
					i = len(line)
					break
				}
				i += end + 2
				inComment = false
				continue
			}
			switch {
			case line[i] == '`':
				n := runLen(src[i:], '`')
				if end := closingTicks(src[i+n:], n); end >= 0 {
					span := i + n + end + n
					out = append(out, src[i:span]...)
					i = span
				} else {
					out = append(out, src[i:i+n]...)
					i += n
				}
			case line[i] == '%' && i+1 < len(line) && line[i+1] == '%':
				inComment = true
				i += 2
			default:
				out = append(out, line[i])
				i++
			}
		}
		src = src[i:]
	}
	return out
}

// openFence returns the fence that opens a fenced code block on this line
// (three or more '`' or '~' after at most three spaces), or nil.
func openFence(line []byte) []byte {
	t := trimIndent(line)
	if t == nil || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return nil
	}
	n := runLen(t, t[0])
	if n < 3 || (t[0] == '`' && bytes.IndexByte(t[n:], '`') >= 0) {
		return nil
	}
	return t[:n]
}

// closesFence reports whether line closes a block opened with fence.
func closesFence(line, fence []byte) bool {
	t := trimIndent(line)
	if t == nil || len(t) == 0 || t[0] != fence[0] {
		return false
	}
	n := runLen(t, fence[0])
	return n >= len(fence) && len(bytes.TrimSpace(t[n:])) == 0
}

// trimIndent strips up to three leading spaces; nil means the line is indented
// further (an indented code block or continuation, not a fence).
func trimIndent(line []byte) []byte {
	for i := 0; i < 4 && i < len(line); i++ {
		if line[i] != ' ' {
			return line[i:]
		}
	}
	if len(line) < 4 {
		return line[len(line):]
	}
	return nil
}

func runLen(b []byte, c byte) int {
	n := 0
	for n < len(b) && b[n] == c {
		n++
	}
	return n
}

// closingTicks finds a run of exactly n backticks in b that closes a code span,
// before the paragraph ends (a blank line). It returns the run's offset, or -1.
func closingTicks(b []byte, n int) int {
	if end := bytes.Index(b, []byte("\n\n")); end >= 0 {
		b = b[:end]
	}
	for i := 0; i < len(b); {
		if b[i] != '`' {
			i++
			continue
		}
		m := runLen(b[i:], '`')
		if m == n {
			return i
		}
		i += m
	}
	return -1
}
