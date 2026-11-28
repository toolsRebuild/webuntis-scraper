package holidays

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

func list(v pyjson.Value) []Holiday {
	var out []Holiday
	for _, h := range pyjson.AsList(v) {
		out = append(out, FromValue(h))
	}
	return out
}

func values(hs []Holiday) []pyjson.Value {
	out := []pyjson.Value{}
	for _, h := range hs {
		out = append(out, h.Value())
	}
	return out
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "holidays", "normalize_holiday", func(c golden.Case) pyjson.Value {
		if n := NormalizeHoliday(pyjson.AsObject(c.Arg(0))); n != nil {
			return n
		}
		return nil
	})
	golden.RunFunc(t, "holidays", "normalize_holidays", func(c golden.Case) pyjson.Value {
		var since *pydate.Date
		if d, ok := golden.OptDate(c.Arg(1)); ok {
			since = &d
		}
		out := []pyjson.Value{}
		for _, h := range NormalizeHolidays(pyjson.AsList(c.Arg(0)), since) {
			out = append(out, h)
		}
		return out
	})
	golden.RunFunc(t, "holidays", "merge_breaks", func(c golden.Case) pyjson.Value {
		return values(MergeBreaks(list(c.Arg(0))))
	})
	golden.RunFunc(t, "holidays", "upcoming", func(c golden.Case) pyjson.Value {
		return values(Upcoming(list(c.Arg(0)), golden.Date(c.Arg(1))))
	})
	golden.RunFunc(t, "holidays", "is_holiday", func(c golden.Case) pyjson.Value {
		return IsHoliday(golden.Date(c.Arg(0)), list(c.Arg(1)))
	})
	golden.RunFunc(t, "holidays", "school_days_until", func(c golden.Case) pyjson.Value {
		return int64(SchoolDaysUntil(golden.Date(c.Arg(0)), golden.Date(c.Arg(1)), list(c.Arg(2))))
	})
	golden.RunFunc(t, "holidays", "countdown", func(c golden.Case) pyjson.Value {
		return Countdown(FromValue(c.Arg(0)), golden.Date(c.Arg(1)), list(c.Arg(2)))
	})
	golden.RunFunc(t, "holidays", "render_holidays", func(c golden.Case) pyjson.Value {
		var now *pydate.DateTime
		if v, ok := c.Kw("now"); ok && v != nil {
			t := golden.DateTime(v)
			now = &t
		}
		return Render(pyjson.AsObject(c.Arg(0)), c.KwBool("color", false), c.KwDate("today"), now,
			c.KwBool("next_only", false))
	})
}
