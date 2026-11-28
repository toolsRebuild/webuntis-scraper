package pytext

import (
	"errors"
	"strings"
)

// ErrNoClosingQuotation and ErrNoEscapedChar are the ValueErrors of
// shlex.split.
var (
	//lint:ignore ST1005 the text of Python's exception
	ErrNoClosingQuotation = errors.New("No closing quotation")
	//lint:ignore ST1005 the text of Python's exception
	ErrNoEscapedChar = errors.New("No escaped character")
)

// ShlexSplit is shlex.split(s) (POSIX mode, no comments).
func ShlexSplit(s string) ([]string, error) {
	var out []string
	var tok strings.Builder
	inToken := false
	quote := rune(0)
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				tok.WriteRune(c)
			}
		case quote == '"':
			switch {
			case c == '"':
				quote = 0
			case c == '\\':
				if i+1 >= len(r) {
					return nil, ErrNoClosingQuotation
				}
				next := r[i+1]
				if next == '"' || next == '\\' {
					tok.WriteRune(next)
					i++
				} else {
					tok.WriteRune(c)
				}
			default:
				tok.WriteRune(c)
			}
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			if inToken {
				out = append(out, tok.String())
				tok.Reset()
				inToken = false
			}
		case c == '\'' || c == '"':
			quote = c
			inToken = true
		case c == '\\':
			if i+1 >= len(r) {
				return nil, ErrNoEscapedChar
			}
			tok.WriteRune(r[i+1])
			i++
			inToken = true
		default:
			tok.WriteRune(c)
			inToken = true
		}
	}
	if quote != 0 {
		return nil, ErrNoClosingQuotation
	}
	if inToken {
		out = append(out, tok.String())
	}
	return out, nil
}
