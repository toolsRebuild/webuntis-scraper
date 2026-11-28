package cache

import (
	"testing"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/golden"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

// The offline_window / from_cache cases construct ScraperConfig(**kw) in
// Python; this builds the same config.
func cfgFrom(kw *pyjson.Object) *config.ScraperConfig {
	cfg := config.Defaults(config.NewPaths(func(string) string { return "" }))
	for _, k := range kw.Keys() {
		v := kw.Get(k)
		switch k {
		case "server":
			cfg.Server = pyjson.AsString(v)
		case "school":
			cfg.School = pyjson.AsString(v)
		case "username":
			cfg.Username = pyjson.AsString(v)
		case "days_forward":
			cfg.DaysForward = golden.Int(v)
		case "days_back":
			cfg.DaysBack = golden.Int(v)
		case "calendar_days":
			cfg.CalendarDays = v.(bool)
		case "start_date":
			cfg.StartDate, cfg.HasStart = golden.Date(v), true
		case "end_date":
			cfg.EndDate, cfg.HasEnd = golden.Date(v), true
		case "until_school_year_end":
			cfg.UntilSchoolYearEnd = v.(bool)
		case "from_school_year_start":
			cfg.FromSchoolYearStart = v.(bool)
		case "pick_day":
			cfg.PickDay = pyjson.AsString(v)
		case "scrape_holidays":
			cfg.ScrapeHolidays = v.(bool)
		case "scrape_messages":
			cfg.ScrapeMessages = v.(bool)
		case "scrape_absences":
			cfg.ScrapeAbsences = v.(bool)
		default:
			panic("unhandled config key " + k)
		}
	}
	return cfg
}

func windowV(s, e pydate.Date, note string, err error) pyjson.Value {
	if err != nil {
		return golden.Error(err)
	}
	return []pyjson.Value{golden.DateV(s), golden.DateV(e), note}
}

func TestGolden(t *testing.T) {
	golden.RunFunc(t, "cache", "parse_duration", func(c golden.Case) pyjson.Value {
		var s *string
		if v := c.Arg(0); v != nil {
			x := pyjson.AsString(v)
			s = &x
		}
		n, err := ParseDuration(s)
		return golden.Result(int64(n), err)
	})
	golden.RunFunc(t, "cache", "slice_payload", func(c golden.Case) pyjson.Value {
		return SlicePayload(pyjson.AsObject(c.Arg(0)), golden.Date(c.Arg(1)), golden.Date(c.Arg(2)),
			pyjson.AsString(c.Arg(3)), pyjson.AsString(c.Arg(4)), c.KwBool("homework_by_due_date", false))
	})
	golden.RunFunc(t, "cache", "offline_window_cfg", func(c golden.Case) pyjson.Value {
		p := pyjson.DeepCopy(c.Arg(0)).(*pyjson.Object)
		p.GetObj("meta").Set("window", pyjson.Obj("start", "2026-10-01", "end", "2026-10-20"))
		today, now := pydate.MustDate(2026, 10, 6), pydate.NewDateTime(2026, 10, 6, 10, 0, 0)
		var out []pyjson.Value
		for _, kw := range []*pyjson.Object{
			pyjson.Obj(), pyjson.Obj("days_forward", int64(0)), pyjson.Obj("days_forward", int64(2), "days_back", int64(1)),
			pyjson.Obj("days_forward", int64(30)), pyjson.Obj("calendar_days", true, "days_forward", int64(3)),
			pyjson.Obj("start_date", golden.DateV(pydate.MustDate(2026, 10, 7))),
			pyjson.Obj("start_date", golden.DateV(pydate.MustDate(2026, 10, 7)), "end_date", golden.DateV(pydate.MustDate(2026, 10, 9))),
			pyjson.Obj("until_school_year_end", true),
			pyjson.Obj("until_school_year_end", true, "from_school_year_start", true),
			pyjson.Obj("pick_day", "tomorrow"), pyjson.Obj("pick_day", "next"), pyjson.Obj("pick_day", "other"),
		} {
			s, e, note, err := OfflineWindow(cfgFrom(kw), p, today, now)
			out = append(out, []pyjson.Value{kw, windowV(s, e, note, err)})
		}
		late := pydate.NewDateTime(2026, 10, 6, 23, 0, 0)
		s, e, note, err := OfflineWindow(cfgFrom(pyjson.Obj("pick_day", "next")), p, today, late)
		out = append(out, []pyjson.Value{"late", windowV(s, e, note, err)})
		empty := pyjson.Obj("meta", pyjson.Obj(), "timetable", pyjson.Obj("days", []pyjson.Value{}))
		for _, pd := range []string{"tomorrow", "next"} {
			s, e, note, err := OfflineWindow(cfgFrom(pyjson.Obj("pick_day", pd)), empty, today, now)
			out = append(out, []pyjson.Value{pd, windowV(s, e, note, err)})
		}
		return out
	})
	golden.RunFunc(t, "cache", "from_cache_cfg", func(c golden.Case) pyjson.Value {
		p := pyjson.DeepCopy(c.Arg(0)).(*pyjson.Object)
		p.GetObj("meta").Set("window", pyjson.Obj("start", "2026-10-01", "end", "2026-10-20"))
		entry := pyjson.Obj("version", int64(1), "saved_at", "2026-10-06T09:50:00", "account", "x/s/u", "payload", p)
		today, now := pydate.MustDate(2026, 10, 6), pydate.NewDateTime(2026, 10, 6, 10, 0, 0)
		base := func(kw *pyjson.Object) *pyjson.Object {
			o := pyjson.Obj("server", "x", "school", "s", "username", "u")
			o.Update(kw)
			return o
		}
		var out []pyjson.Value
		type tc struct {
			kw     *pyjson.Object
			maxAge pyjson.Value
		}
		for _, x := range []tc{{pyjson.Obj(), nil}, {pyjson.Obj("days_forward", int64(2)), int64(600)},
			{pyjson.Obj("days_forward", int64(2)), int64(599)}, {pyjson.Obj("days_forward", int64(2)), int64(60)},
			{pyjson.Obj("username", "other"), nil}, {pyjson.Obj("scrape_holidays", true), nil},
			{pyjson.Obj("start_date", golden.DateV(pydate.MustDate(2026, 9, 1))), nil},
			{pyjson.Obj("scrape_messages", false, "scrape_absences", false,
				"start_date", golden.DateV(pydate.MustDate(2026, 10, 7))), nil}} {
			maxAge := -1
			if x.maxAge != nil {
				maxAge = golden.Int(x.maxAge)
			}
			res, err := FromCache(cfgFrom(base(x.kw)), entry, today, now, maxAge)
			out = append(out, []pyjson.Value{x.kw, x.maxAge, golden.Result(res, err)})
		}
		bad := entry.Copy()
		bp := p.Copy()
		bp.Set("exams", pyjson.Obj("error", "x"))
		bad.Set("payload", bp)
		res, err := FromCache(cfgFrom(base(pyjson.Obj())), bad, today, now, -1)
		out = append(out, []pyjson.Value{"err", golden.Result(res, err)})
		return out
	})
}
