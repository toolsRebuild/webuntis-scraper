package pytext

import (
	"strings"
	"unicode"
)

// Wrapper is a port of textwrap.TextWrapper with the default options
// (expand_tabs, replace_whitespace, drop_whitespace, break_long_words and
// break_on_hyphens all on, no sentence-ending fixes, no max_lines).
type Wrapper struct {
	Width            int
	InitialIndent    string
	SubsequentIndent string
}

// Wrap is textwrap.wrap(text, width).
func Wrap(text string, width int) []string {
	return Wrapper{Width: width}.Wrap(text)
}

// Fill is textwrap.fill(text, width, initial_indent=..., subsequent_indent=...).
func (w Wrapper) Fill(text string) string {
	return strings.Join(w.Wrap(text), "\n")
}

// Wrap splits text into lines of at most Width characters.
func (w Wrapper) Wrap(text string) []string {
	chunks := splitChunks(mungeWhitespace(text))
	return w.wrapChunks(chunks)
}

func mungeWhitespace(text string) string {
	text = expandTabs(text, 8)
	return strings.Map(func(r rune) rune {
		switch r {
		case '\t', '\n', '\v', '\f', '\r':
			return ' '
		}
		return r
	}, text)
}

// expandTabs is str.expandtabs(tabsize).
func expandTabs(s string, tabsize int) string {
	if !strings.ContainsRune(s, '\t') {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		switch r {
		case '\t':
			n := tabsize - col%tabsize
			b.WriteString(strings.Repeat(" ", n))
			col += n
		case '\n', '\r':
			b.WriteRune(r)
			col = 0
		default:
			b.WriteRune(r)
			col++
		}
	}
	return b.String()
}

func isWrapSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ':
		return true
	}
	return false
}

// isWord is Python's \w for str patterns.
func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }

// isLetter is textwrap's "letter" class [^\d\W].
func isLetter(r rune) bool { return isWord(r) && !unicode.Is(unicode.Nd, r) }

// isWordPunct is textwrap's [\w!"'&.,?].
func isWordPunct(r rune) bool { return isWord(r) || strings.ContainsRune(`!"'&.,?`, r) }

// hyphensThenWord reports whether r[i:] is two or more '-' followed by \w.
func hyphensThenWord(r []rune, i int) (int, bool) {
	j := i
	for j < len(r) && r[j] == '-' {
		j++
	}
	if j-i >= 2 && j < len(r) && isWord(r[j]) {
		return j, true
	}
	return j, false
}

// splitChunks is TextWrapper._split with break_on_hyphens (the wordsep_re
// split), empty chunks dropped.
func splitChunks(text string) []string {
	r := []rune(text)
	at := func(i int) rune {
		if i < 0 || i >= len(r) {
			return -1
		}
		return r[i]
	}
	var chunks []string
	i := 0
	for i < len(r) {
		// whitespace run
		if isWrapSpace(r[i]) {
			j := i
			for j < len(r) && isWrapSpace(r[j]) {
				j++
			}
			chunks = append(chunks, string(r[i:j]))
			i = j
			continue
		}
		// em-dash between words: (?<=wp) -{2,} (?=\w)
		if i > 0 && isWordPunct(r[i-1]) {
			if j, ok := hyphensThenWord(r, i); ok {
				chunks = append(chunks, string(r[i:j]))
				i = j
				continue
			}
		}
		// word, possibly hyphenated: nws+? followed by one of the endings
		end := -1
		for j := i + 1; j <= len(r); j++ {
			if isWrapSpace(r[j-1]) {
				break
			}
			// hyphenated word
			if at(j) == '-' {
				behind := (isLetter(at(j-2)) && isLetter(at(j-1))) ||
					(isLetter(at(j-3)) && at(j-2) == '-' && isLetter(at(j-1)))
				ahead := isLetter(at(j+1)) &&
					(isLetter(at(j+2)) || (at(j+2) == '-' && isLetter(at(j+3))))
				if behind && ahead {
					end = j + 1
					break
				}
			}
			// end of word
			if j == len(r) || isWrapSpace(r[j]) {
				end = j
				break
			}
			// em-dash
			if isWordPunct(r[j-1]) {
				if _, ok := hyphensThenWord(r, j); ok {
					end = j
					break
				}
			}
		}
		if end < 0 { // cannot happen: the end of the text always ends a word
			end = len(r)
		}
		chunks = append(chunks, string(r[i:end]))
		i = end
	}
	return chunks
}

func (w Wrapper) wrapChunks(chunks []string) []string {
	var lines []string
	// reversed stack: the next chunk is at the end
	stack := make([]string, len(chunks))
	for i, c := range chunks {
		stack[len(chunks)-1-i] = c
	}
	for len(stack) > 0 {
		var cur []string
		curLen := 0
		indent := w.InitialIndent
		if len(lines) > 0 {
			indent = w.SubsequentIndent
		}
		width := w.Width - Len(indent)
		if Strip(stack[len(stack)-1]) == "" && len(lines) > 0 {
			stack = stack[:len(stack)-1]
		}
		for len(stack) > 0 {
			l := Len(stack[len(stack)-1])
			if curLen+l <= width {
				cur = append(cur, stack[len(stack)-1])
				stack = stack[:len(stack)-1]
				curLen += l
			} else {
				break
			}
		}
		if len(stack) > 0 && Len(stack[len(stack)-1]) > width {
			cur = handleLongWord(&stack, cur, curLen, width)
			curLen = 0
			for _, c := range cur {
				curLen += Len(c)
			}
		}
		if len(cur) > 0 && Strip(cur[len(cur)-1]) == "" {
			cur = cur[:len(cur)-1]
		}
		if len(cur) > 0 {
			lines = append(lines, indent+strings.Join(cur, ""))
		}
	}
	return lines
}

func handleLongWord(stack *[]string, cur []string, curLen, width int) []string {
	spaceLeft := width - curLen
	if width < 1 {
		spaceLeft = 1
	}
	s := *stack
	chunk := []rune(s[len(s)-1])
	end := spaceLeft
	if len(chunk) > spaceLeft {
		hyphen := -1
		for k := min(spaceLeft, len(chunk)) - 1; k >= 0; k-- {
			if chunk[k] == '-' {
				hyphen = k
				break
			}
		}
		if hyphen > 0 {
			for _, c := range chunk[:hyphen] {
				if c != '-' {
					end = hyphen + 1
					break
				}
			}
		}
	}
	if end > len(chunk) {
		end = len(chunk)
	}
	if end < 0 {
		end = 0
	}
	cur = append(cur, string(chunk[:end]))
	s[len(s)-1] = string(chunk[end:])
	return cur
}
