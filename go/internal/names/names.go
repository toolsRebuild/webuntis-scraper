// Package names is names.py: --long full names and the --who CODE lookup.
package names

import (
	"cmp"
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// kinds maps the element lists of the payload to what they are.
var kinds = []struct{ key, kind string }{
	{"subjects", "subject"}, {"teachers", "teacher"}, {"rooms", "room"}, {"classes", "class"},
}

// Key is (kind, short).
type Key struct{ Kind, Short string }

// Names maps (kind, short) to the long name ("" if unknown), in insertion order.
type Names struct {
	keys []Key
	m    map[Key]string
}

// NewNames returns an empty map.
func NewNames() *Names { return &Names{m: map[Key]string{}} }

// Set assigns a long name.
func (n *Names) Set(k Key, long string) {
	if _, ok := n.m[k]; !ok {
		n.keys = append(n.keys, k)
	}
	n.m[k] = long
}

// Lookup returns the long name of k and whether k is known.
func (n *Names) Lookup(k Key) (string, bool) { v, ok := n.m[k]; return v, ok }

// Keys returns the keys in insertion order.
func (n *Names) Keys() []Key { return slices.Clone(n.keys) }

// Update copies other into n (dict.update).
func (n *Names) Update(other *Names) {
	for _, k := range other.keys {
		n.Set(k, other.m[k])
	}
}

func entries(payload *pyjson.Object) []*pyjson.Object {
	var out []*pyjson.Object
	add := func(items []pyjson.Value) {
		for _, x := range items {
			out = append(out, pyjson.AsObject(x))
		}
	}
	tt := payload.GetObj("timetable")
	for _, d := range tt.GetList("days") {
		add(pyjson.AsObject(d).GetList("entries"))
	}
	add(tt.GetList("lessons"))
	add(payload.GetObj("exams").GetList("exams"))
	add(payload.GetObj("homework").GetList("items"))
	return out
}

// UseLongNames returns a copy of the payload whose short names are the
// long ones where known (--long).
func UseLongNames(payload *pyjson.Object) *pyjson.Object {
	out := pyjson.DeepCopy(payload).(*pyjson.Object)
	for _, e := range entries(out) {
		for _, k := range kinds {
			for _, el := range e.GetList(k.key) {
				o := pyjson.AsObject(el)
				if pyjson.Truthy(o.Get("long")) {
					o.Set("short", o.Get("long"))
				}
				if pyjson.Truthy(o.Get("replaces_long")) {
					o.Set("replaces", o.Get("replaces_long"))
				}
			}
		}
	}
	return out
}

func add(n *Names, kind string, short, long pyjson.Value) {
	if !pyjson.Truthy(short) {
		return
	}
	k := Key{kind, pytext.Strip(pyjson.Str(short))}
	if _, known := n.m[k]; pyjson.Truthy(long) || !known {
		n.Set(k, pytext.Strip(pyjson.OrStr(long)))
	}
}

// CollectNames returns all codes with their long names from a payload.
func CollectNames(payload *pyjson.Object) *Names {
	n := NewNames()
	for _, e := range entries(payload) {
		for _, k := range kinds {
			for _, el := range e.GetList(k.key) {
				o := pyjson.AsObject(el)
				add(n, k.kind, o.Get("short"), o.Get("long"))
			}
		}
	}
	return n
}

var filterLists = []struct{ list, inner, kind string }{
	{"rooms", "room", "room"}, {"classes", "class", "class"},
	{"subjects", "subject", "subject"}, {"teachers", "teacher", "teacher"},
}

// FromFilter returns the codes of a /timetable/filter response.
func FromFilter(resp *pyjson.Object) *Names {
	n := NewNames()
	for _, fl := range filterLists {
		for _, iv := range resp.GetList(fl.list) {
			item, ok := iv.(*pyjson.Object)
			if !ok {
				continue
			}
			el := item.GetObj(fl.inner)
			add(n, fl.kind, el.Get("shortName"), pyjson.Or(el.Get("longName"), el.Get("displayName")))
			if fl.inner == "class" {
				for _, t := range []string{"classTeacher1", "classTeacher2"} {
					tch := item.GetObj(t)
					add(n, "teacher", tch.Get("shortName"), pyjson.Or(tch.Get("longName"), tch.Get("displayName")))
				}
			}
		}
	}
	return n
}

// Match is (kind, short, long).
type Match struct{ Kind, Short, Long string }

func cmpMatch(a, b Match) int {
	return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Short, b.Short),
		strings.Compare(a.Long, b.Long))
}

// Lookup finds a code or name case-insensitively: exact short or long
// names first, otherwise long names containing it (from 3 characters).
func Lookup(n *Names, code string) []Match {
	term := pytext.Lower(pytext.Strip(code))
	if term == "" {
		return nil
	}
	var exact, partial []Match
	for _, k := range n.keys {
		l := n.m[k]
		if term == pytext.Lower(k.Short) || term == pytext.Lower(l) {
			exact = append(exact, Match{k.Kind, k.Short, l})
		}
		if strings.Contains(pytext.Lower(l), term) {
			partial = append(partial, Match{k.Kind, k.Short, l})
		}
	}
	if len(exact) > 0 || pytext.Len(term) < 3 {
		slices.SortFunc(exact, cmpMatch)
		return exact
	}
	slices.SortFunc(partial, cmpMatch)
	return partial
}

// FormatWho renders matches as aligned "CODE   kind   Long name" lines.
func FormatWho(matches []Match) string {
	if len(matches) == 0 {
		return ""
	}
	sw, kw := 0, 0
	for _, m := range matches {
		sw = max(sw, pytext.Len(m.Short))
		kw = max(kw, pytext.Len(m.Kind))
	}
	lines := make([]string, len(matches))
	for i, m := range matches {
		l := m.Long
		if l == "" {
			l = "-"
		}
		lines[i] = pytext.RStrip(pytext.Ljust(m.Short, sw) + "   " + pytext.Ljust(m.Kind, kw) + "   " + l)
	}
	return strings.Join(lines, "\n")
}
