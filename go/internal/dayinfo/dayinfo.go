// Package dayinfo is dayinfo.py: when school starts / ends on a day and
// where the gaps are (--start / --end / --free).
package dayinfo

import (
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/dates"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// MinGapMinutes: without the school's time grid, shorter gaps are breaks.
const MinGapMinutes = 15

// QueryDay is the day of --start/--end/--free: next (isNext) or a date.
// Weekday names mean the next such day, today included.
func QueryDay(text string, today pydate.Date) (day pydate.Date, isNext bool, err error) {
	key := strings.TrimRight(pytext.Lower(pytext.Strip(text)), ".")
	switch key {
	case "next", "nächster", "naechster":
		return pydate.Date{}, true, nil
	}
	if wd, ok := dates.WeekdayNames[key]; ok {
		return today.AddDays(((wd-today.Weekday())%7 + 7) % 7), false, nil
	}
	spec, err := dates.ParseDaySpec(text, today)
	if err != nil {
		return pydate.Date{}, false, err
	}
	return spec.Date, false, nil
}

func minutes(hm string) int {
	h, m, _ := strings.Cut(hm, ":")
	hh, _ := pytext.ParseInt(h)
	mm, _ := pytext.ParseInt(m)
	return int(hh*60 + mm)
}

// Span is a (start, end) "HH:MM" pair.
type Span struct{ Start, End string }

func cmpSpan(a, b Span) int {
	if c := strings.Compare(a.Start, b.Start); c != 0 {
		return c
	}
	return strings.Compare(a.End, b.End)
}

func merge(spans []Span) []Span {
	s := slices.Clone(spans)
	slices.SortFunc(s, cmpSpan)
	var out []Span
	for _, x := range s {
		if len(out) > 0 && x.Start <= out[len(out)-1].End {
			out[len(out)-1].End = max(out[len(out)-1].End, x.End)
		} else {
			out = append(out, x)
		}
	}
	return out
}

// FreePeriods returns the free time between the first and the last lesson:
// with the time grid the periods no lesson touches (merged), otherwise
// gaps of at least MinGapMinutes.
func FreePeriods(spans, units []Span) []Span {
	if len(spans) == 0 {
		return nil
	}
	first, last := spans[0].Start, spans[0].End
	for _, s := range spans {
		first, last = min(first, s.Start), max(last, s.End)
	}
	if len(units) > 0 {
		var merged []Span
		for _, u := range units {
			if !(u.Start >= first && u.End <= last) {
				continue
			}
			touched := false
			for _, s := range spans {
				if s.Start < u.End && s.End > u.Start {
					touched = true
					break
				}
			}
			if touched {
				continue
			}
			if len(merged) > 0 && minutes(u.Start)-minutes(merged[len(merged)-1].End) <= MinGapMinutes {
				merged[len(merged)-1].End = u.End
			} else {
				merged = append(merged, u)
			}
		}
		return merged
	}
	taken := merge(spans)
	var out []Span
	for i := 0; i+1 < len(taken); i++ {
		if minutes(taken[i+1].Start)-minutes(taken[i].End) >= MinGapMinutes {
			out = append(out, Span{taken[i].End, taken[i+1].Start})
		}
	}
	return out
}

type lesson struct{ start, end, name string }

func names(subjects []pyjson.Value) string {
	parts := make([]string, len(subjects))
	for i, s := range subjects {
		parts[i] = pyjson.OrStr(pyjson.Or(pyjson.AsObject(s).Get("short"), "?"))
	}
	return strings.Join(parts, ", ")
}

// DayInfo returns {"date", "start", "end", "first", "free"} for day, or
// nil if no lesson takes place.
func DayInfo(tt *pyjson.Object, day pydate.Date) *pyjson.Object {
	iso := day.ISO()
	var lessons []lesson
	for _, dv := range tt.GetList("days") {
		d := pyjson.AsObject(dv)
		if !pyjson.Equal(d.Get("date"), iso) {
			continue
		}
		for _, ev := range d.GetList("entries") {
			e := pyjson.AsObject(ev)
			if pyjson.Truthy(e.Get("is_cancelled")) || pyjson.Truthy(e.Get("is_removed")) {
				continue
			}
			start := pytext.Slice(pyjson.OrStr(e.Get("start")), 11, 16)
			end := pytext.Slice(pyjson.OrStr(e.Get("end")), 11, 16)
			if start != "" && end != "" {
				name := names(e.GetList("subjects"))
				if name == "" {
					name = pyjson.OrStr(pyjson.Or(e.Get("info"), e.Get("lesson_text")))
				}
				lessons = append(lessons, lesson{start, end, name})
			}
		}
	}
	for _, lv := range tt.GetList("lessons") {
		l := pyjson.AsObject(lv)
		if pyjson.Equal(l.Get("date"), iso) && !pyjson.Truthy(l.Get("is_cancelled")) {
			lessons = append(lessons, lesson{pyjson.OrStr(l.Get("start_time")),
				pyjson.OrStr(l.Get("end_time")), names(l.GetList("subjects"))})
		}
	}
	lessons = slices.DeleteFunc(lessons, func(x lesson) bool { return x.start == "" || x.end == "" })
	if len(lessons) == 0 {
		return nil
	}
	slices.SortFunc(lessons, func(a, b lesson) int {
		if c := strings.Compare(a.start, b.start); c != 0 {
			return c
		}
		if c := strings.Compare(a.end, b.end); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	var units []Span
	for _, uv := range tt.GetList("time_grid") {
		u := pyjson.AsObject(uv)
		if pyjson.Truthy(u.Get("start")) && pyjson.Truthy(u.Get("end")) {
			units = append(units, Span{pyjson.OrStr(u.Get("start")), pyjson.OrStr(u.Get("end"))})
		}
	}
	spans := make([]Span, len(lessons))
	end := lessons[0].end
	for i, l := range lessons {
		spans[i] = Span{l.start, l.end}
		end = max(end, l.end)
	}
	free := []pyjson.Value{}
	for _, f := range FreePeriods(spans, units) {
		free = append(free, pyjson.Obj("start", f.Start, "end", f.End))
	}
	return pyjson.Obj("date", iso, "start", lessons[0].start, "end", end, "first", lessons[0].name,
		"free", free)
}

// FormatAnswer is the one-word answer: a time, free spans one per line,
// or "-" without school.
func FormatAnswer(info *pyjson.Object, what string) string {
	if info == nil {
		return "-"
	}
	if what == "free" {
		var lines []string
		for _, f := range info.GetList("free") {
			o := pyjson.AsObject(f)
			lines = append(lines, pyjson.Str(o.Get("start"))+"–"+pyjson.Str(o.Get("end")))
		}
		return strings.Join(lines, "\n")
	}
	return pyjson.Str(info.Get(what))
}
