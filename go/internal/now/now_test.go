package now

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/summary"
)

func rows(rs []*summary.Row) []pyjson.Value {
	out := []pyjson.Value{}
	for _, r := range rs {
		out = append(out, r.Value())
	}
	return out
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "now", "now_state", func(c golden.Case) pyjson.Value {
		st := NowState(pyjson.AsObject(c.Arg(0)), golden.Date(c.Arg(1)), golden.DateTime(c.Arg(2)))
		return pyjson.Obj("day", st.Day, "current", rows(st.Current), "next", rows(st.Next))
	})
	golden.RunFunc(t, "now", "answer", func(c golden.Case) pyjson.Value {
		out, data := Answer(pyjson.AsObject(c.Arg(0)), pyjson.AsString(c.Arg(1)), golden.Date(c.Arg(2)),
			golden.DateTime(c.Arg(3)), c.KwBool("idle_empty", false))
		return []pyjson.Value{out, data}
	})
	golden.RunFunc(t, "now", "short_minutes", func(c golden.Case) pyjson.Value {
		return ShortMinutes(golden.Int(c.Arg(0)))
	})
	golden.RunFunc(t, "now", "target_day", func(c golden.Case) pyjson.Value {
		return golden.DateV(TargetDay(pyjson.AsObject(c.Arg(0)), golden.Date(c.Arg(1))))
	})
	golden.RunFunc(t, "now", "has_anything", func(c golden.Case) pyjson.Value {
		return HasAnything(pyjson.AsObject(c.Arg(0)))
	})
}
