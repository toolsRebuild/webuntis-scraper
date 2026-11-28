package dayinfo

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func spans(v pyjson.Value) []Span {
	var out []Span
	for _, s := range pyjson.AsList(v) {
		l := pyjson.AsList(s)
		out = append(out, Span{pyjson.AsString(l[0]), pyjson.AsString(l[1])})
	}
	return out
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "dayinfo", "query_day", func(c golden.Case) pyjson.Value {
		d, next, err := QueryDay(pyjson.AsString(c.Arg(0)), golden.Date(c.Arg(1)))
		switch {
		case err != nil:
			return golden.Error(err)
		case next:
			return "next"
		}
		return golden.DateV(d)
	})
	golden.RunFunc(t, "dayinfo", "free_periods", func(c golden.Case) pyjson.Value {
		out := []pyjson.Value{}
		for _, s := range FreePeriods(spans(c.Arg(0)), spans(c.Arg(1))) {
			out = append(out, []pyjson.Value{s.Start, s.End})
		}
		return out
	})
	golden.RunFunc(t, "dayinfo", "day_info", func(c golden.Case) pyjson.Value {
		if info := DayInfo(pyjson.AsObject(c.Arg(0)), golden.Date(c.Arg(1))); info != nil {
			return info
		}
		return nil
	})
	golden.RunFunc(t, "dayinfo", "format_answer", func(c golden.Case) pyjson.Value {
		return FormatAnswer(pyjson.AsObject(c.Arg(0)), pyjson.AsString(c.Arg(1)))
	})
}
