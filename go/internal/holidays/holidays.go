// Package holidays is holidays.py: upcoming school holidays and a
// countdown (--holidays).
package holidays

import (
	"fmt"
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/summary"
)

// NormalizeHoliday turns an /app/data holiday into {"id", "name", "start",
// "end"} with ISO dates; nil without usable dates.
func NormalizeHoliday(h *pyjson.Object) *pyjson.Object {
	start, err := pydate.FromISO(pytext.Head(pyjson.Str(pyjson.Or(h.Get("start"), "")), 10))
	if err != nil {
		return nil
	}
	end, err := pydate.FromISO(pytext.Head(pyjson.Str(pyjson.Or(h.Get("end"), "")), 10))
	if err != nil {
		return nil
	}
	if end.Before(start) {
		start, end = end, start
	}
	return pyjson.Obj("id", h.Get("id"),
		"name", pyjson.Or(h.Get("longName"), pyjson.Or(h.Get("name"), "Holidays")),
		"start", start.ISO(), "end", end.ISO())
}

// Holiday is a normalized holiday.
type Holiday struct {
	ID         pyjson.Value
	Name       string
	Start, End string
}

// FromValue reads a normalized holiday object.
func FromValue(v pyjson.Value) Holiday {
	o := pyjson.AsObject(v)
	return Holiday{o.Get("id"), pyjson.OrStr(o.Get("name")), o.GetStr("start"), o.GetStr("end")}
}

// Value is the holiday as an object.
func (h Holiday) Value() *pyjson.Object {
	return pyjson.Obj("id", h.ID, "name", h.Name, "start", h.Start, "end", h.End)
}

func sortHolidays(items []*pyjson.Object) {
	slices.SortStableFunc(items, func(a, b *pyjson.Object) int {
		if c := strings.Compare(a.GetStr("start"), b.GetStr("start")); c != 0 {
			return c
		}
		return strings.Compare(a.GetStr("end"), b.GetStr("end"))
	})
}

// NormalizeHolidays returns all usable holidays sorted by start; with
// since only those that end on or after it.
func NormalizeHolidays(raw []pyjson.Value, since *pydate.Date) []*pyjson.Object {
	var items []*pyjson.Object
	for _, h := range raw {
		o, ok := h.(*pyjson.Object)
		if !ok {
			continue
		}
		if n := NormalizeHoliday(o); n != nil {
			if since == nil || n.GetStr("end") >= since.ISO() {
				items = append(items, n)
			}
		}
	}
	sortHolidays(items)
	return items
}

func touches(prevEnd, start pydate.Date) bool {
	for day := prevEnd.AddDays(1); day.Before(start); day = day.AddDays(1) {
		if day.Weekday() < 5 {
			return false
		}
	}
	return true
}

func mustDate(iso string) pydate.Date {
	d, _ := pydate.FromISO(iso)
	return d
}

// MergeBreaks merges holidays that overlap or touch into one break,
// named after its longest part.
func MergeBreaks(items []Holiday) []Holiday {
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b Holiday) int {
		if c := strings.Compare(a.Start, b.Start); c != 0 {
			return c
		}
		return strings.Compare(a.End, b.End)
	})
	var out []Holiday
	var longest []int
	for _, h := range sorted {
		start, end := mustDate(h.Start), mustDate(h.End)
		length := end.Sub(start)
		if len(out) > 0 && touches(mustDate(out[len(out)-1].End), start) {
			last := &out[len(out)-1]
			if length > longest[len(longest)-1] {
				last.Name, longest[len(longest)-1] = h.Name, length
			}
			last.End = max(last.End, h.End)
			continue
		}
		out = append(out, h)
		longest = append(longest, length)
	}
	return out
}

// Upcoming returns the breaks that haven't ended yet.
func Upcoming(items []Holiday, today pydate.Date) []Holiday {
	var out []Holiday
	for _, h := range MergeBreaks(items) {
		if h.End >= today.ISO() {
			out = append(out, h)
		}
	}
	return out
}

// IsHoliday reports whether day falls into one of the holidays.
func IsHoliday(day pydate.Date, items []Holiday) bool {
	iso := day.ISO()
	for _, h := range items {
		if h.Start <= iso && iso <= h.End {
			return true
		}
	}
	return false
}

// SchoolDaysUntil counts school days from today (included) to start
// (excluded): Monday to Friday, minus holidays.
func SchoolDaysUntil(start, today pydate.Date, items []Holiday) int {
	n := 0
	for day := today; day.Before(start); day = day.AddDays(1) {
		if day.Weekday() < 5 && !IsHoliday(day, items) {
			n++
		}
	}
	return n
}

func span(h Holiday) string {
	s, e := mustDate(h.Start), mustDate(h.End)
	if s.Equal(e) {
		return s.Strftime("%d.%m.")
	}
	return s.Strftime("%d.%m.") + " – " + e.Strftime("%d.%m.")
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Countdown is "in 24 days (17 school days)", "tomorrow (1 school day)"
// or, for a running break, "now, until 08.11.".
func Countdown(h Holiday, today pydate.Date, items []Holiday) string {
	start, end := mustDate(h.Start), mustDate(h.End)
	if !start.After(today) {
		if end.After(today) {
			return "now, until " + end.Strftime("%d.%m.")
		}
		return "now, last day"
	}
	days := start.Sub(today)
	when := fmt.Sprintf("in %d days", days)
	if days == 1 {
		when = "tomorrow"
	}
	return when + " (" + plural(SchoolDaysUntil(start, today, items), "school day") + ")"
}

// Render is render_holidays: the upcoming holidays with a countdown, or
// with nextOnly one sentence about the next one. now may be nil.
func Render(payload *pyjson.Object, color bool, today pydate.Date, now *pydate.DateTime, nextOnly bool) string {
	st := summary.NewStyle(color, "en")
	section := payload.GetObj("holidays")
	if section.Has("error") {
		return st.Red("holidays: " + pyjson.Str(section.Get("error")))
	}
	var items []Holiday
	for _, h := range section.GetList("items") {
		items = append(items, FromValue(h))
	}
	coming := Upcoming(items, today)
	if nextOnly {
		if len(coming) == 0 {
			return st.Dim("No upcoming holidays known.")
		}
		h := coming[0]
		start := mustDate(h.Start)
		if !start.After(today) {
			return st.Bold(h.Name) + " is on now, until " + mustDate(h.End).Strftime("%d.%m.")
		}
		days := start.Sub(today)
		when := fmt.Sprintf("in %d days", days)
		if days == 1 {
			when = "tomorrow"
		}
		return st.Bold(h.Name) + " starts " + when + " (" +
			plural(SchoolDaysUntil(start, today, items), "school day") + " left)."
	}
	header := st.Bold(fmt.Sprintf("Holidays · %d upcoming", len(coming)))
	meta := payload.GetObj("meta")
	if pyjson.Truthy(meta.Get("cached_at")) && now != nil {
		header += "  " + st.Yellow("("+summary.CacheAge(pyjson.OrStr(meta.Get("cached_at")), *now, "en")+")")
	}
	lines := []string{header}
	if len(coming) == 0 {
		return strings.Join(append(lines, "", st.Dim("No upcoming holidays known.")), "\n")
	}
	nameW, spanW := 0, 0
	for _, h := range coming {
		nameW, spanW = max(nameW, pytext.Len(h.Name)), max(spanW, pytext.Len(span(h)))
	}
	lines = append(lines, "")
	for _, h := range coming {
		when := Countdown(h, today, items)
		line := pytext.Ljust(h.Name, nameW) + "  " + pytext.Ljust(span(h), spanW) + "  "
		if strings.HasPrefix(when, "now") {
			line += st.Yellow(when)
		} else {
			line += when
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
