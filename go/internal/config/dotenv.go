package config

import (
	"regexp"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

// DotenvValues is python-dotenv's dotenv_values(path) for the file text:
// KEY=value lines (optionally "export KEY=..." or 'KEY'=...), single-
// and double-quoted values with their escapes, inline comments after
// whitespace, KEY without "=" (value None) and ${VAR} / ${VAR:-default}
// interpolation from environ and earlier values. Keys keep their first
// position; a later binding of the same key replaces the value. Lines
// that can't be parsed are reported through warn(line number).
func DotenvValues(text string, environ func(string) (string, bool), warn func(int)) *pyjson.Object {
	raw := parseDotenv(text, warn)
	out := pyjson.NewObject()
	for _, b := range raw {
		if b.value == nil {
			out.Set(b.key, nil)
			continue
		}
		lookup := func(name string) (string, bool) {
			if v, ok := out.Lookup(name); ok {
				s, _ := v.(string) // a key without value resolves to ""
				return s, true
			}
			return environ(name)
		}
		out.Set(b.key, interpolate(*b.value, lookup))
	}
	return out
}

type binding struct {
	key   string
	value *string
}

var (
	reMultilineWS   = regexp.MustCompile(`^\s*`)
	reWhitespace    = regexp.MustCompile(`^[^\S\r\n]*`)
	reExport        = regexp.MustCompile(`^(?:export[^\S\r\n]+)?`)
	reSingleKey     = regexp.MustCompile(`^'([^']+)'`)
	reUnquotedKey   = regexp.MustCompile(`^([^=#\s]+)`)
	reEqualSign     = regexp.MustCompile(`^(=[^\S\r\n]*)`)
	reSingleValue   = regexp.MustCompile(`^'((?:\\'|[^'])*)'`)
	reDoubleValue   = regexp.MustCompile(`^"((?:\\"|[^"])*)"`)
	reUnquotedValue = regexp.MustCompile(`^([^\r\n]*)`)
	reComment       = regexp.MustCompile(`^(?:[^\S\r\n]*#[^\r\n]*)?`)
	reEndOfLine     = regexp.MustCompile(`^[^\S\r\n]*(?:\r\n|\n|\r|$)`)
	reRestOfLine    = regexp.MustCompile(`^[^\r\n]*(?:\r|\n|\r\n)?`)
	reInlineComment = regexp.MustCompile(`\s+#.*`)
	reDoubleEscapes = regexp.MustCompile(`\\[\\'"abfnrtv]`)
	reSingleEscapes = regexp.MustCompile(`\\[\\']`)
	rePosixVar      = regexp.MustCompile(`\$\{([^}:]*)(?::-([^}]*))?\}`)
)

type reader struct {
	s   string
	pos int
}

func (r *reader) read(re *regexp.Regexp) ([]string, bool) {
	m := re.FindStringSubmatch(r.s[r.pos:])
	if m == nil {
		return nil, false
	}
	r.pos += len(m[0])
	return m, true
}

func (r *reader) peek() string {
	if r.pos >= len(r.s) {
		return ""
	}
	return r.s[r.pos : r.pos+1]
}

func parseDotenv(text string, warn func(int)) []binding {
	r := &reader{s: text}
	var out []binding
	for r.pos < len(r.s) {
		start := r.pos
		b, ok, more := parseBinding(r)
		if !more {
			break
		}
		if !ok {
			r.pos = start
			r.read(reMultilineWS)
			r.read(reRestOfLine)
			if warn != nil {
				warn(strings.Count(text[:start], "\n") + 1)
			}
			continue
		}
		if b != nil {
			out = append(out, *b)
		}
	}
	return out
}

// parseBinding returns (binding or nil for comments/blank, ok, more).
func parseBinding(r *reader) (*binding, bool, bool) {
	r.read(reMultilineWS)
	if r.pos >= len(r.s) {
		return nil, true, false
	}
	r.read(reExport)
	var key string
	switch r.peek() {
	case "#":
		key = ""
	case "'":
		m, ok := r.read(reSingleKey)
		if !ok {
			return nil, false, true
		}
		key = m[1]
	default:
		m, ok := r.read(reUnquotedKey)
		if !ok {
			return nil, false, true
		}
		key = m[1]
	}
	r.read(reWhitespace)
	var value *string
	if r.peek() == "=" {
		r.read(reEqualSign)
		v, ok := parseValue(r)
		if !ok {
			return nil, false, true
		}
		value = &v
	}
	r.read(reComment)
	if _, ok := r.read(reEndOfLine); !ok {
		return nil, false, true
	}
	if key == "" {
		return nil, true, true
	}
	return &binding{key: key, value: value}, true, true
}

func parseValue(r *reader) (string, bool) {
	switch r.peek() {
	case "'":
		m, ok := r.read(reSingleValue)
		if !ok {
			return "", false
		}
		return decodeEscapes(reSingleEscapes, m[1]), true
	case `"`:
		m, ok := r.read(reDoubleValue)
		if !ok {
			return "", false
		}
		return decodeEscapes(reDoubleEscapes, m[1]), true
	case "", "\n", "\r":
		return "", true
	}
	m, _ := r.read(reUnquotedValue)
	return strings.TrimRight(reInlineComment.ReplaceAllString(m[1], ""), " \t\n\r\v\f"), true
}

var escapes = map[byte]string{'\\': `\`, '\'': "'", '"': `"`, 'a': "\a", 'b': "\b", 'f': "\f",
	'n': "\n", 'r': "\r", 't': "\t", 'v': "\v"}

func decodeEscapes(re *regexp.Regexp, s string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string { return escapes[m[1]] })
}

func interpolate(value string, lookup func(string) (string, bool)) string {
	return rePosixVar.ReplaceAllStringFunc(value, func(m string) string {
		sub := rePosixVar.FindStringSubmatch(m)
		if v, ok := lookup(sub[1]); ok {
			return v
		}
		return sub[2]
	})
}
