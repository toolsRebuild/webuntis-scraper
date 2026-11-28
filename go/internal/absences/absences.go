// Package absences is absences.py: the --absences view with totals.
// Lessons are counted with the school's time grid; absences over several
// days are split per weekday.
package absences

import (
	"fmt"
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/summary"
)

// Day is (day, from, to) of an absence.
type Day = summary.AbsenceDay

// AbsenceDays returns (day, from, to) for every weekday the absence covers.
func AbsenceDays(item *pyjson.Object) []Day { return summary.AbsenceDays(item) }

func minutes(hm string) int {
	h, m, _ := strings.Cut(hm, ":")
	hh, _ := pytext.ParseInt(h)
	mm, _ := pytext.ParseInt(m)
	return int(hh*60 + mm)
}

// CountLessons returns how many periods of the grid the absence overlaps
// (nil without a grid).
func CountLessons(item *pyjson.Object, grid []pyjson.Value) *int {
	if len(grid) == 0 {
		return nil
	}
	type unit struct{ s, e int }
	var units []unit
	for _, uv := range grid {
		u := pyjson.AsObject(uv)
		if pyjson.Truthy(u.Get("start")) && pyjson.Truthy(u.Get("end")) {
			units = append(units, unit{minutes(pyjson.OrStr(u.Get("start"))), minutes(pyjson.OrStr(u.Get("end")))})
		}
	}
	n := 0
	for _, d := range AbsenceDays(item) {
		lo, hi := minutes(d.From), minutes(d.To)
		for _, u := range units {
			if u.s < hi && u.e > lo {
				n++
			}
		}
	}
	return &n
}

// Totals are the numbers in the header.
type Totals struct {
	Absences, Days, NotExcused int
	Lessons                    *int
}

// Value is the totals dict.
func (t Totals) Value() *pyjson.Object {
	var lessons pyjson.Value
	if t.Lessons != nil {
		lessons = int64(*t.Lessons)
	}
	return pyjson.Obj("absences", int64(t.Absences), "days", int64(t.Days), "lessons", lessons,
		"not_excused", int64(t.NotExcused))
}

// ComputeTotals returns the totals; days are distinct days.
func ComputeTotals(items []*pyjson.Object, grid []pyjson.Value) Totals {
	var days []string
	t := Totals{Absences: len(items)}
	sum := 0
	for _, it := range items {
		for _, d := range AbsenceDays(it) {
			if !slices.Contains(days, d.Day.ISO()) {
				days = append(days, d.Day.ISO())
			}
		}
		if c := CountLessons(it, grid); c != nil {
			sum += *c
		}
		if !pyjson.Truthy(it.Get("is_excused")) {
			t.NotExcused++
		}
	}
	t.Days = len(days)
	if len(grid) > 0 {
		t.Lessons = &sum
	}
	return t
}

// Status is "excused", "not excused" or the school's own excuse status.
func Status(item *pyjson.Object) string {
	if pyjson.Truthy(item.Get("is_excused")) {
		return "excused"
	}
	if s := pytext.Strip(pyjson.OrStr(item.Get("excuse_status"))); s != "" {
		return s
	}
	return "not excused"
}

// RangeLabel is "since 01.09.2026" while the window reaches today, else
// "01.09.–20.11.2026"; "" without a start.
func RangeLabel(start, end string, today pydate.Date) string {
	if start == "" {
		return ""
	}
	s, err := pydate.FromISO(start)
	if err != nil {
		return ""
	}
	if end == "" {
		return "since " + s.Strftime("%d.%m.%Y")
	}
	e, err := pydate.FromISO(end)
	if err != nil || !e.Before(today) {
		return "since " + s.Strftime("%d.%m.%Y")
	}
	if s.Year() == e.Year() {
		return s.Strftime("%d.%m.") + "–" + e.Strftime("%d.%m.%Y")
	}
	return s.Strftime("%d.%m.%Y") + "–" + e.Strftime("%d.%m.%Y")
}

func when(item *pyjson.Object) string {
	start := pyjson.OrStr(item.Get("start_date"))
	end := pyjson.OrStr(pyjson.Or(item.Get("end_date"), item.Get("start_date")))
	from, to := pyjson.OrStr(item.Get("start_time")), pyjson.OrStr(item.Get("end_time"))
	if start == end {
		times := from + to
		if from != "" && to != "" {
			times = from + "–" + to
		}
		return pytext.RStrip(summary.FmtDay(start, "en") + "  " + times)
	}
	s := summary.FmtDay(start, "en") + " " + from + " – " + summary.FmtDay(end, "en") + " " + to
	return pytext.Strip(strings.ReplaceAll(s, "  ", " "))
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Render is render_absences: all absences of the window, oldest first,
// with totals in the header; now is used for the cache age.
func Render(payload *pyjson.Object, color bool, today pydate.Date, now pydate.DateTime, width int) string {
	st := summary.NewStyle(color, "en")
	section := payload.GetObj("absences")
	if section.Has("error") {
		return st.Red("absences: " + pyjson.Str(section.Get("error")))
	}
	var items []*pyjson.Object
	for _, a := range section.GetList("items") {
		items = append(items, pyjson.AsObject(a))
	}
	slices.SortStableFunc(items, func(a, b *pyjson.Object) int {
		if c := strings.Compare(pyjson.OrStr(a.Get("start_date")), pyjson.OrStr(b.Get("start_date"))); c != 0 {
			return c
		}
		return strings.Compare(pyjson.OrStr(a.Get("start_time")), pyjson.OrStr(b.Get("start_time")))
	})
	grid := section.GetList("time_grid")
	t := ComputeTotals(items, grid)
	head := "Absences"
	if r := RangeLabel(pyjson.OrStr(section.Get("start")), pyjson.OrStr(section.Get("end")), today); r != "" {
		head += " " + r
	}
	parts := []string{head, plural(t.Days, "day")}
	if t.Lessons != nil {
		parts = append(parts, plural(*t.Lessons, "lesson"))
	}
	parts = append(parts, fmt.Sprintf("%d not excused", t.NotExcused))
	header := st.Bold(strings.Join(parts, " · "))
	if meta := payload.GetObj("meta"); pyjson.Truthy(meta.Get("cached_at")) {
		header += "  " + st.Yellow("("+summary.CacheAge(pyjson.OrStr(meta.Get("cached_at")), now, "en")+")")
	}
	lines := []string{header}
	if len(items) == 0 {
		return strings.Join(append(lines, "", st.Dim("No absences in this window.")), "\n")
	}
	whens := make([]string, len(items))
	counts := make([]*int, len(items))
	whenW, countW, statW := 0, 0, 0
	for i, a := range items {
		whens[i] = when(a)
		counts[i] = CountLessons(a, grid)
		whenW = max(whenW, pytext.Len(whens[i]))
		if counts[i] != nil {
			countW = max(countW, pytext.Len(plural(*counts[i], "lesson")))
		}
		statW = max(statW, pytext.Len(Status(a)))
	}
	indent := "    "
	for i, a := range items {
		cols := []string{pytext.Ljust(whens[i], whenW)}
		if countW > 0 {
			c := ""
			if counts[i] != nil {
				c = plural(*counts[i], "lesson")
			}
			cols = append(cols, pytext.Ljust(c, countW))
		}
		cols = append(cols, pytext.Ljust(Status(a), statW), pytext.Strip(pyjson.OrStr(a.Get("reason"))))
		row := pytext.RStrip(strings.Join(cols, "  "))
		var body []string
		for _, lt := range [][2]string{{"", pyjson.OrStr(a.Get("text"))}, {"Excuse: ", pyjson.OrStr(a.Get("excuse_text"))}} {
			text := pytext.JoinWords(lt[1])
			if text != "" {
				for _, b := range pytext.Wrap(lt[0]+text, max(width-len(indent), 20)) {
					body = append(body, indent+b)
				}
			}
		}
		lines = append(lines, "")
		if pyjson.Truthy(a.Get("is_excused")) {
			lines = append(lines, row)
			for _, b := range body {
				lines = append(lines, st.Dim(summary.Plain(b)))
			}
		} else {
			lines = append(append(lines, st.Red(row)), body...)
		}
	}
	return strings.Join(lines, "\n")
}
