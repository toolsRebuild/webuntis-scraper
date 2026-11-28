package summary

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func obj(c golden.Case, i int) *pyjson.Object { return pyjson.AsObject(c.Arg(i)) }

func rowValue(r *Row, grid bool) pyjson.Value {
	o := pyjson.Obj("start", r.Start, "end", r.End, "status", r.Status, "is_cancelled", r.IsCancelled,
		"is_exam", r.IsExam, "subject", r.Subject, "title", r.Title, "teachers", nonNil(r.Teachers),
		"rooms", nonNil(r.Rooms), "note", r.Note)
	if grid {
		o.Set("is_event", r.IsEvent)
		o.Set("is_removed", r.IsRemoved)
		o.Set("no_teacher", r.NoTeacher)
	}
	return o
}

func nonNil(l []pyjson.Value) []pyjson.Value {
	if l == nil {
		return []pyjson.Value{}
	}
	return l
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "summary", "tr", func(c golden.Case) pyjson.Value {
		var kv []string
		for _, k := range c.Kwargs.Keys() {
			kv = append(kv, k, pyjson.Str(c.Kwargs.Get(k)))
		}
		return Tr(pyjson.AsString(c.Arg(0)), pyjson.AsString(c.Arg(1)), kv...)
	})
	golden.RunFunc(t, "summary", "resolve_color", func(c golden.Case) pyjson.Value {
		if b := ResolveColor(pyjson.AsString(c.Arg(0))); b != nil {
			return *b
		}
		return nil
	})
	golden.RunFunc(t, "summary", "_Style", func(c golden.Case) pyjson.Value {
		st := NewStyle(c.Arg(0).(bool), pyjson.AsString(pyjson.Or(c.Arg(1), "en")))
		out := []pyjson.Value{}
		for _, call := range c.Kwargs.GetList("calls") {
			a := pyjson.AsList(call)
			m, args := pyjson.AsString(a[0]), a[1:]
			s := func(i int) string { return pyjson.AsString(args[i]) }
			var r string
			switch m {
			case "bold":
				r = st.Bold(s(0))
			case "dim":
				r = st.Dim(s(0))
			case "red":
				r = st.Red(s(0))
			case "yellow":
				r = st.Yellow(s(0))
			case "magenta":
				r = st.Magenta(s(0))
			case "blue":
				r = st.Blue(s(0))
			case "cyan":
				r = st.Cyan(s(0))
			case "strike":
				r = st.Strike(s(0))
			case "green":
				r = st.Green(s(0))
			case "role":
				r = st.Role(s(0), s(1))
			case "t":
				r = st.T(s(0))
			}
			out = append(out, r)
		}
		return out
	})
	golden.RunFunc(t, "summary", "_fmt_minutes", func(c golden.Case) pyjson.Value {
		return FmtMinutes(golden.Int(c.Arg(0)))
	})
	golden.RunFunc(t, "summary", "_days_rows", func(c golden.Case) pyjson.Value {
		tt := obj(c, 0)
		out := pyjson.NewObject()
		for _, d := range DaysRows(tt) {
			rows := []pyjson.Value{}
			for _, r := range d.Rows {
				rows = append(rows, rowValue(r, tt.Has("days")))
			}
			out.Set(pyjson.Str(d.Date), rows)
		}
		return out
	})
	golden.RunFunc(t, "summary", "render_summary", func(c golden.Case) pyjson.Value {
		return RenderSummary(obj(c, 0), c.KwBool("color", false), c.KwDateTime("now"),
			c.KwStr("layout", "days"), c.KwInt("width", 100), c.KwStr("lang", "en"))
	})
	golden.RunFunc(t, "summary", "render_legend", func(c golden.Case) pyjson.Value {
		return RenderLegend(pyjson.Truthy(c.Arg(0)), pyjson.AsString(pyjson.Or(c.Arg(1), "en")))
	})
	golden.RunFunc(t, "summary", "render_tests", func(c golden.Case) pyjson.Value {
		return RenderTests(obj(c, 0), c.KwBool("color", false), c.KwDate("today"), c.KwDateTime("now"),
			c.KwBool("upcoming_only", false))
	})
	golden.RunFunc(t, "summary", "render_homework", func(c golden.Case) pyjson.Value {
		return RenderHomework(obj(c, 0), c.KwBool("color", false), c.KwDate("today"), c.KwDateTime("now"),
			c.KwInt("width", 100))
	})
	golden.RunFunc(t, "summary", "_plain", func(c golden.Case) pyjson.Value { return Plain(pyjson.AsString(c.Arg(0))) })
	golden.RunFunc(t, "summary", "_fit", func(c golden.Case) pyjson.Value {
		return Fit(pyjson.AsString(c.Arg(0)), golden.Int(c.Arg(1)))
	})
	golden.RunFunc(t, "summary", "_relative_day", func(c golden.Case) pyjson.Value {
		return RelativeDay(golden.Date(c.Arg(0)), golden.Date(c.Arg(1)))
	})
	golden.RunFunc(t, "summary", "_minutes_between", func(c golden.Case) pyjson.Value {
		return int64(MinutesBetween(pyjson.AsString(c.Arg(0)), pyjson.AsString(c.Arg(1))))
	})
	golden.RunFunc(t, "summary", "_cache_age", func(c golden.Case) pyjson.Value {
		return CacheAge(pyjson.AsString(c.Arg(0)), golden.DateTime(c.Arg(1)), pyjson.AsString(pyjson.Or(c.Arg(2), "en")))
	})
}
