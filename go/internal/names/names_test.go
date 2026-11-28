package names

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func namesValue(n *Names) pyjson.Value {
	if len(n.Keys()) == 0 {
		return pyjson.NewObject() // an empty dict has no non-string keys
	}
	pairs := []pyjson.Value{}
	for _, k := range n.Keys() {
		l, _ := n.Lookup(k)
		pairs = append(pairs, []pyjson.Value{[]pyjson.Value{k.Kind, k.Short}, l})
	}
	return pyjson.Obj("$dict", pairs)
}

func decodeNames(v pyjson.Value) *Names {
	n := NewNames()
	for _, p := range pyjson.AsObject(v).GetList("$dict") {
		pair := pyjson.AsList(p)
		k := pyjson.AsList(pair[0])
		n.Set(Key{pyjson.AsString(k[0]), pyjson.AsString(k[1])}, pyjson.AsString(pair[1]))
	}
	return n
}

func matchesValue(ms []Match) pyjson.Value {
	out := []pyjson.Value{}
	for _, m := range ms {
		out = append(out, []pyjson.Value{m.Kind, m.Short, m.Long})
	}
	return out
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "names", "use_long_names", func(c golden.Case) pyjson.Value {
		return UseLongNames(pyjson.AsObject(c.Arg(0)))
	})
	golden.RunFunc(t, "names", "collect_names", func(c golden.Case) pyjson.Value {
		return namesValue(CollectNames(pyjson.AsObject(c.Arg(0))))
	})
	golden.RunFunc(t, "names", "names_from_filter", func(c golden.Case) pyjson.Value {
		return namesValue(FromFilter(pyjson.AsObject(c.Arg(0))))
	})
	golden.RunFunc(t, "names", "lookup", func(c golden.Case) pyjson.Value {
		return matchesValue(Lookup(decodeNames(c.Arg(0)), pyjson.AsString(c.Arg(1))))
	})
	golden.RunFunc(t, "names", "format_who", func(c golden.Case) pyjson.Value {
		var ms []Match
		for _, m := range pyjson.AsList(c.Arg(0)) {
			l := pyjson.AsList(m)
			ms = append(ms, Match{pyjson.AsString(l[0]), pyjson.AsString(l[1]), pyjson.AsString(l[2])})
		}
		return FormatWho(ms)
	})
}
