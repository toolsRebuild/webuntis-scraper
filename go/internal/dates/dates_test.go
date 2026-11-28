package dates

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func optStr(v pyjson.Value) *string {
	if v == nil {
		return nil
	}
	s := pyjson.AsString(v)
	return &s
}

func dates(ds []pydate.Date) pyjson.Value {
	out := []pyjson.Value{}
	for _, d := range ds {
		out = append(out, golden.DateV(d))
	}
	return out
}

// SpansValue encodes active_spans like the capture script.
func spansValue(spans []DaySpans) pyjson.Value {
	allStr := true
	for _, s := range spans {
		if _, ok := s.Day.(string); !ok {
			allStr = false
		}
	}
	enc := func(s []Span) pyjson.Value {
		out := []pyjson.Value{}
		for _, x := range s {
			out = append(out, []pyjson.Value{x.Start, x.End})
		}
		return out
	}
	if allStr {
		o := pyjson.NewObject()
		for _, s := range spans {
			o.Set(s.Day.(string), enc(s.Spans))
		}
		return o
	}
	pairs := []pyjson.Value{}
	for _, s := range spans {
		pairs = append(pairs, []pyjson.Value{s.Day, enc(s.Spans)})
	}
	return pyjson.Obj("$dict", pairs)
}

func TestGolden(t *testing.T) {
	obj := func(c golden.Case, i int) *pyjson.Object { return pyjson.AsObject(c.Arg(i)) }
	golden.RunFunc(t, "dates", "parse_date", func(c golden.Case) pyjson.Value {
		d, err := ParseDate(pyjson.AsString(c.Arg(0)), golden.Date(c.Arg(1)))
		return golden.Result(golden.DateV(d), err)
	})
	golden.RunFunc(t, "dates", "week_range", func(c golden.Case) pyjson.Value {
		a, b := WeekRange(golden.Date(c.Arg(0)), golden.Int(c.Arg(1)))
		return []pyjson.Value{golden.DateV(a), golden.DateV(b)}
	})
	golden.RunFunc(t, "dates", "homework_date", func(c golden.Case) pyjson.Value {
		return HomeworkDate(obj(c, 0), c.Arg(1).(bool))
	})
	golden.RunFunc(t, "dates", "active_spans", func(c golden.Case) pyjson.Value {
		return spansValue(ActiveSpans(obj(c, 0)))
	})
	golden.RunFunc(t, "dates", "pick_school_day", func(c golden.Case) pyjson.Value {
		var after *pydate.DateTime
		if t, ok := golden.OptDateTime(c.Arg(2)); ok {
			after = &t
		}
		d, ok := PickSchoolDay(obj(c, 0), golden.Date(c.Arg(1)), after)
		if !ok {
			return nil
		}
		return golden.DateV(d)
	})
	golden.RunFunc(t, "dates", "trim_timetable", func(c golden.Case) pyjson.Value {
		return TrimTimetable(obj(c, 0), golden.Date(c.Arg(1)), golden.Date(c.Arg(2)))
	})
	golden.RunFunc(t, "dates", "school_days", func(c golden.Case) pyjson.Value {
		return dates(SchoolDays(obj(c, 0)))
	})
	golden.RunFunc(t, "dates", "school_day_span", func(c golden.Case) pyjson.Value {
		return int64(SchoolDaySpan(golden.Int(c.Arg(0))))
	})
	golden.RunFunc(t, "dates", "merge_timetables", func(c golden.Case) pyjson.Value {
		return MergeTimetables(obj(c, 0), obj(c, 1))
	})
	golden.RunFunc(t, "dates", "parse_day_spec", func(c golden.Case) pyjson.Value {
		s, err := ParseDaySpec(pyjson.AsString(c.Arg(0)), golden.Date(c.Arg(1)))
		if err != nil {
			return golden.Error(err)
		}
		if s.IsWeekday {
			return []pyjson.Value{"weekday", int64(s.Weekday)}
		}
		return []pyjson.Value{"date", golden.DateV(s.Date)}
	})
	golden.RunFunc(t, "dates", "resolve_from_to", func(c golden.Case) pyjson.Value {
		a, b, err := ResolveFromTo(optStr(c.Arg(0)), optStr(c.Arg(1)), golden.Date(c.Arg(2)))
		return golden.Result([]pyjson.Value{golden.DateV(a), golden.DateV(b)}, err)
	})
	golden.RunFunc(t, "dates", "school_day_window", func(c golden.Case) pyjson.Value {
		a, b, note := SchoolDayWindow(obj(c, 0), golden.Date(c.Arg(1)), golden.Int(c.Arg(2)),
			golden.Int(c.Arg(3)), golden.Date(c.Arg(4)), golden.Date(c.Arg(5)))
		return []pyjson.Value{golden.DateV(a), golden.DateV(b), note}
	})
}
