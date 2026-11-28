package absences

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func items(v pyjson.Value) []*pyjson.Object {
	var out []*pyjson.Object
	for _, x := range pyjson.AsList(v) {
		out = append(out, pyjson.AsObject(x))
	}
	return out
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "absences", "absence_days", func(c golden.Case) pyjson.Value {
		out := []pyjson.Value{}
		for _, d := range AbsenceDays(pyjson.AsObject(c.Arg(0))) {
			out = append(out, []pyjson.Value{golden.DateV(d.Day), d.From, d.To})
		}
		return out
	})
	golden.RunFunc(t, "absences", "count_lessons", func(c golden.Case) pyjson.Value {
		if n := CountLessons(pyjson.AsObject(c.Arg(0)), pyjson.AsList(c.Arg(1))); n != nil {
			return int64(*n)
		}
		return nil
	})
	golden.RunFunc(t, "absences", "status", func(c golden.Case) pyjson.Value { return Status(pyjson.AsObject(c.Arg(0))) })
	golden.RunFunc(t, "absences", "totals", func(c golden.Case) pyjson.Value {
		return ComputeTotals(items(c.Arg(0)), pyjson.AsList(c.Arg(1))).Value()
	})
	golden.RunFunc(t, "absences", "range_label", func(c golden.Case) pyjson.Value {
		return RangeLabel(pyjson.AsString(c.Arg(0)), pyjson.AsString(c.Arg(1)), golden.Date(c.Arg(2)))
	})
	golden.RunFunc(t, "absences", "render_absences", func(c golden.Case) pyjson.Value {
		return Render(pyjson.AsObject(c.Arg(0)), c.KwBool("color", false), c.KwDate("today"),
			c.KwDateTime("now"), c.KwInt("width", 100))
	})
}
