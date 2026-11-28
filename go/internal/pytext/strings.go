// Package pytext holds string helpers with Python semantics: lengths and
// padding in code points, str.split/strip/splitlines/title/isdigit,
// textwrap and shlex.
package pytext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Len is len(s) of a Python str (code points).
func Len(s string) int { return utf8.RuneCountInString(s) }

// Ljust is s.ljust(width).
func Ljust(s string, width int) string {
	if n := Len(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

// Rjust is s.rjust(width).
func Rjust(s string, width int) string {
	if n := Len(s); n < width {
		return strings.Repeat(" ", width-n) + s
	}
	return s
}

// Slice is s[start:end] on code points with Python's clamping and
// negative indexes. Use Len(s) (or more) as end for "to the end".
func Slice(s string, start, end int) string {
	r := []rune(s)
	n := len(r)
	norm := func(i int) int {
		if i < 0 {
			i += n
			if i < 0 {
				i = 0
			}
		}
		if i > n {
			i = n
		}
		return i
	}
	a, b := norm(start), norm(end)
	if a >= b {
		return ""
	}
	return string(r[a:b])
}

// Head is s[:n].
func Head(s string, n int) string { return Slice(s, 0, n) }

// IsSpace is str.isspace() for one character.
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x1c, 0x1d, 0x1e, 0x1f, 0x85:
		return true
	}
	if r < 0x80 {
		return false
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

// Strip is s.strip().
func Strip(s string) string { return strings.TrimFunc(s, IsSpace) }

// LStrip is s.lstrip().
func LStrip(s string) string { return strings.TrimLeftFunc(s, IsSpace) }

// RStrip is s.rstrip().
func RStrip(s string) string { return strings.TrimRightFunc(s, IsSpace) }

// StripChars is s.strip(chars).
func StripChars(s, chars string) string { return strings.Trim(s, chars) }

// Split is s.split() without arguments (runs of whitespace, no empties).
func Split(s string) []string { return strings.FieldsFunc(s, IsSpace) }

// JoinWords is " ".join(s.split()).
func JoinWords(s string) string { return strings.Join(Split(s), " ") }

// Splitlines is s.splitlines().
func Splitlines(s string) []string {
	var out []string
	r := []rune(s)
	start := 0
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			out = append(out, string(r[start:i]))
			start = i + 1
		case '\r':
			out = append(out, string(r[start:i]))
			if i+1 < len(r) && r[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(r) {
		out = append(out, string(r[start:]))
	}
	return out
}

// Lower is s.lower().
func Lower(s string) string { return strings.ToLower(s) }

// Title is s.title(): the first cased character after an uncased one is
// upper-cased, every other cased character lower-cased.
func Title(s string) string {
	var b strings.Builder
	prevCased := false
	for _, r := range s {
		cased := unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
		switch {
		case cased && !prevCased:
			b.WriteRune(unicode.ToTitle(r))
		case cased:
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteRune(r)
		}
		prevCased = cased
	}
	return b.String()
}

// IsDigit is s.isdigit() (non-empty, every character a decimal digit).
func IsDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// IsAlpha reports whether r is alphabetic (str.isalpha for one character).
func IsAlpha(r rune) bool { return unicode.IsLetter(r) }

// DigitValue returns the value of a decimal digit (any script), like int()
// does for one character; ok is false for non-digits.
func DigitValue(r rune) (int, bool) {
	if !unicode.IsDigit(r) {
		return 0, false
	}
	start := r
	for start > 0 && unicode.IsDigit(start-1) {
		start--
	}
	return int(r-start) % 10, true
}

// ParseInt is int(s) for a str: optional surrounding whitespace, an
// optional sign, decimal digits of any script and single underscores
// between digits.
func ParseInt(s string) (int64, bool) {
	t := Strip(s)
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg = t[0] == '-'
		t = t[1:]
	}
	if t == "" || t[0] == '_' || strings.HasSuffix(t, "_") || strings.Contains(t, "__") {
		return 0, false
	}
	var n int64
	for _, r := range t {
		if r == '_' {
			continue
		}
		d, ok := DigitValue(r)
		if !ok {
			return 0, false
		}
		n = n*10 + int64(d)
	}
	if neg {
		n = -n
	}
	return n, true
}
