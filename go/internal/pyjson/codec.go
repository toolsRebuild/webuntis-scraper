package pyjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Loads parses JSON text like Python's json.loads: objects keep their key
// order (a repeated key keeps its first position and its last value),
// numbers without fraction or exponent become ints.
func Loads(data []byte) (Value, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("extra data")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (Value, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	return decodeToken(dec, tok)
}

func decodeToken(dec *json.Decoder, tok json.Token) (Value, error) {
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := NewObject()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := kt.(string)
				if !ok {
					return nil, errors.New("object key is not a string")
				}
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				o.Set(key, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return o, nil
		case '[':
			list := []Value{}
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return list, nil
		}
		return nil, fmt.Errorf("unexpected %v", t)
	case json.Number:
		return parseNumber(string(t))
	case string, bool, nil:
		return t, nil
	}
	return nil, fmt.Errorf("unexpected token %v", tok)
}

func parseNumber(s string) (Value, error) {
	if !strings.ContainsAny(s, ".eE") {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i, nil
		}
		b, ok := new(big.Int).SetString(s, 10)
		if !ok {
			return nil, fmt.Errorf("bad number %q", s)
		}
		return b, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return nil, err
	}
	return f, nil
}

// DumpOptions mirrors the json.dumps arguments used by the Python code.
type DumpOptions struct {
	// Indent < 0 means no indentation (json.dumps(indent=None)).
	Indent int
	// ItemSep and KeySep are the separators; json.dumps defaults to
	// ", " / ": " without indent and "," / ": " with it.
	ItemSep, KeySep string
	// EnsureASCII escapes non-ASCII characters as \uXXXX.
	EnsureASCII bool
	// SortKeys sorts object keys.
	SortKeys bool
}

// Default is json.dumps(v, ensure_ascii=False).
var Default = DumpOptions{Indent: -1, ItemSep: ", ", KeySep: ": "}

// Pretty is json.dumps(v, ensure_ascii=False, indent=2).
var Pretty = DumpOptions{Indent: 2, ItemSep: ",", KeySep: ": "}

// Compact is json.dumps(v, ensure_ascii=False, separators=(",", ":")).
var Compact = DumpOptions{Indent: -1, ItemSep: ",", KeySep: ":"}

// Dumps serialises v exactly like Python's json.dumps with the options.
func Dumps(v Value, opt DumpOptions) string {
	var b strings.Builder
	dump(&b, v, opt, 0)
	return b.String()
}

func dump(b *strings.Builder, v Value, opt DumpOptions, level int) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case int:
		b.WriteString(strconv.Itoa(x))
	case *big.Int:
		b.WriteString(x.String())
	case float64:
		switch {
		case math.IsNaN(x):
			b.WriteString("NaN")
		case math.IsInf(x, 1):
			b.WriteString("Infinity")
		case math.IsInf(x, -1):
			b.WriteString("-Infinity")
		default:
			b.WriteString(FloatRepr(x))
		}
	case string:
		writeString(b, x, opt.EnsureASCII)
	case []Value:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteString(opt.ItemSep)
			}
			newline(b, opt, level+1)
			dump(b, e, opt, level+1)
		}
		newline(b, opt, level)
		b.WriteByte(']')
	case *Object:
		if x.Len() == 0 {
			b.WriteString("{}")
			return
		}
		keys := x.keys
		if opt.SortKeys {
			keys = x.Keys()
			sortStrings(keys)
		}
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteString(opt.ItemSep)
			}
			newline(b, opt, level+1)
			writeString(b, k, opt.EnsureASCII)
			b.WriteString(opt.KeySep)
			dump(b, x.vals[k], opt, level+1)
		}
		newline(b, opt, level)
		b.WriteByte('}')
	default:
		panic(fmt.Sprintf("pyjson: cannot dump %T", v))
	}
}

func newline(b *strings.Builder, opt DumpOptions, level int) {
	if opt.Indent < 0 {
		return
	}
	b.WriteByte('\n')
	b.WriteString(strings.Repeat(" ", opt.Indent*level))
}

func writeString(b *strings.Builder, s string, ascii bool) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			switch {
			case r < 0x20:
				fmt.Fprintf(b, `\u%04x`, r)
			case ascii && r > 0x7e:
				if r > 0xffff {
					r -= 0x10000
					fmt.Fprintf(b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
				} else {
					fmt.Fprintf(b, `\u%04x`, r)
				}
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && ComparePyStr(s[j-1], s[j]) > 0; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// ComparePyStr compares two strings by code points, like Python's < on str.
// (Byte order of valid UTF-8 equals code point order.)
func ComparePyStr(a, b string) int {
	return strings.Compare(a, b)
}
