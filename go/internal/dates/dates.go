// Package dates is dates.py: date helpers for the CLI shortcuts and the
// school-day logic.
package dates

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

var dotted = regexp.MustCompile(`^(\p{Nd}{1,2})\.(\p{Nd}{1,2})\.?(\p{Nd}{4})?$`)

// HomeworkDate chooses the view's date of a homework item, falling back
// when the preferred one is absent.
func HomeworkDate(hw *pyjson.Object, byDueDate bool) string {
	primary, fallback := "date", "due_date"
	if byDueDate {
		primary, fallback = "due_date", "date"
	}
	return pyjson.OrStr(pyjson.Or(hw.Get(primary), hw.Get(fallback)))
}

func valueErr(format string, a ...any) error {
	return &config.ValueError{Msg: fmt.Sprintf(format, a...)}
}

func atoi(s string) int {
	n, _ := pytext.ParseInt(s)
	return int(n)
}

// ParseDate parses "2026-10-12", "12.10.2026", "12.10." or "12.10"; without
// a year it picks the year that puts the date closest to today.
func ParseDate(text string, today pydate.Date) (pydate.Date, error) {
	text = pytext.Strip(text)
	if d, err := pydate.FromISO(text); err == nil {
		return d, nil
	}
	m := dotted.FindStringSubmatch(text)
	if m == nil {
		return pydate.Date{}, valueErr("invalid date %s (use YYYY-MM-DD or DD.MM.[YYYY])", pyjson.StrRepr(text))
	}
	day, month := atoi(m[1]), atoi(m[2])
	if m[3] != "" {
		d, err := pydate.New(atoi(m[3]), month, day)
		if err != nil {
			return pydate.Date{}, &config.ValueError{Msg: err.Error()}
		}
		return d, nil
	}
	var best pydate.Date
	found := false
	bestDist := 0
	for _, y := range []int{today.Year() - 1, today.Year(), today.Year() + 1} {
		d, err := pydate.New(y, month, day)
		if err != nil {
			continue
		}
		dist := d.Sub(today)
		if dist < 0 {
			dist = -dist
		}
		if !found || dist < bestDist {
			best, bestDist, found = d, dist, true
		}
	}
	if !found {
		return pydate.Date{}, valueErr("invalid date %s", pyjson.StrRepr(text))
	}
	return best, nil
}

// WeekRange is Monday..Sunday of the current week (offset 1: next week).
func WeekRange(today pydate.Date, offset int) (pydate.Date, pydate.Date) {
	monday := today.AddDays(-today.Weekday() + 7*offset)
	return monday, monday.AddDays(6)
}

// Span is a (start, end) pair of "YYYY-MM-DDTHH:MM" (or "HH:MM") strings.
type Span struct{ Start, End string }

// DaySpans is one entry of active_spans: the day key (a string, or nil
// when a day has no date) and its spans, in insertion order.
type DaySpans struct {
	Day   pyjson.Value
	Spans []Span
}

func addSpan(out []DaySpans, day pyjson.Value, s Span) []DaySpans {
	for i := range out {
		if pyjson.Equal(out[i].Day, day) {
			out[i].Spans = append(out[i].Spans, s)
			return out
		}
	}
	return append(out, DaySpans{Day: day, Spans: []Span{s}})
}

// ActiveSpans returns, per day, the spans of entries that take place for
// the user (not cancelled, class not removed).
func ActiveSpans(tt *pyjson.Object) []DaySpans {
	var out []DaySpans
	for _, dv := range tt.GetList("days") {
		day := pyjson.AsObject(dv)
		for _, ev := range day.GetList("entries") {
			e := pyjson.AsObject(ev)
			if pyjson.Truthy(e.Get("is_cancelled")) || pyjson.Truthy(e.Get("is_removed")) {
				continue
			}
			out = addSpan(out, day.Get("date"), Span{pyjson.OrStr(e.Get("start")), pyjson.OrStr(e.Get("end"))})
		}
	}
	for _, lv := range tt.GetList("lessons") {
		l := pyjson.AsObject(lv)
		if pyjson.Truthy(l.Get("is_cancelled")) {
			continue
		}
		d := pyjson.OrStr(l.Get("date"))
		out = addSpan(out, d, Span{d + "T" + pyjson.OrStr(l.Get("start_time")),
			d + "T" + pyjson.OrStr(l.Get("end_time"))})
	}
	return out
}

// sortedSpans sorts by day (a missing date sorts first, where Python would
// raise TypeError when mixed with dated days).
func sortedSpans(s []DaySpans) []DaySpans {
	out := slices.Clone(s)
	slices.SortStableFunc(out, func(a, b DaySpans) int {
		return strings.Compare(keyStr(a.Day), keyStr(b.Day))
	})
	return out
}

func keyStr(v pyjson.Value) string {
	if v == nil {
		return ""
	}
	return pyjson.Str(v)
}

// PickSchoolDay returns the first day >= first with lessons that take
// place; with after, the day's last lesson must end after that moment.
func PickSchoolDay(tt *pyjson.Object, first pydate.Date, after *pydate.DateTime) (pydate.Date, bool) {
	cutoff := ""
	if after != nil {
		cutoff = after.Strftime("%Y-%m-%dT%H:%M")
	}
	for _, ds := range sortedSpans(ActiveSpans(tt)) {
		iso := keyStr(ds.Day)
		if !pyjson.Truthy(ds.Day) || iso < first.ISO() {
			continue
		}
		last := ""
		for i, s := range ds.Spans {
			if i == 0 || s.End > last {
				last = s.End
			}
		}
		if last > cutoff {
			d, err := pydate.FromISO(iso)
			if err != nil {
				return pydate.Date{}, false
			}
			return d, true
		}
	}
	return pydate.Date{}, false
}

func dateIn(v pyjson.Value, s, e string) bool {
	d := pyjson.OrStr(v)
	return s <= d && d <= e
}

func filterByDate(items []pyjson.Value, s, e string) []pyjson.Value {
	out := []pyjson.Value{}
	for _, x := range items {
		if dateIn(pyjson.AsObject(x).Get("date"), s, e) {
			out = append(out, x)
		}
	}
	return out
}

// TrimTimetable is a copy of a normalized timetable restricted to start..end.
func TrimTimetable(tt *pyjson.Object, start, end pydate.Date) *pyjson.Object {
	s, e := start.ISO(), end.ISO()
	out := tt.Copy()
	out.Set("start", s)
	out.Set("end", e)
	if tt.Has("days") {
		out.Set("days", filterByDate(tt.GetList("days"), s, e))
	}
	if tt.Has("lessons") {
		out.Set("lessons", filterByDate(tt.GetList("lessons"), s, e))
	}
	if raw := tt.GetObj("raw"); raw != nil && raw.Has("days") {
		r := raw.Copy()
		r.Set("days", filterByDate(raw.GetList("days"), s, e))
		out.Set("raw", r)
	}
	return out
}

// SchoolDays returns the sorted days on which at least one entry takes place.
func SchoolDays(tt *pyjson.Object) []pydate.Date {
	var out []pydate.Date
	for _, ds := range sortedSpans(ActiveSpans(tt)) {
		if !pyjson.Truthy(ds.Day) {
			continue
		}
		if d, err := pydate.FromISO(keyStr(ds.Day)); err == nil {
			out = append(out, d)
		}
	}
	return out
}

// SchoolDaySpan is the number of calendar days that usually contain n
// school days.
func SchoolDaySpan(n int) int {
	if n <= 0 {
		return 0
	}
	return n + 2*((n+4)/5) + 2
}

// MergeTimetables combines two normalized timetables of adjacent ranges.
func MergeTimetables(a, b *pyjson.Object) *pyjson.Object {
	out := b.Copy()
	out.Update(a)
	for _, key := range []string{"days", "lessons"} {
		if a.Has(key) || b.Has(key) {
			items := append(slices.Clone(a.GetList(key)), b.GetList(key)...)
			if items == nil {
				items = []pyjson.Value{}
			}
			slices.SortStableFunc(items, func(x, y pyjson.Value) int {
				xo, yo := pyjson.AsObject(x), pyjson.AsObject(y)
				if c := strings.Compare(pyjson.OrStr(xo.Get("date")), pyjson.OrStr(yo.Get("date"))); c != 0 {
					return c
				}
				return strings.Compare(pyjson.OrStr(xo.Get("start_time")), pyjson.OrStr(yo.Get("start_time")))
			})
			out.Set(key, items)
		}
	}
	out.Set("start", min(pyjson.OrStr(pyjson.Or(a.Get("start"), "9")), pyjson.OrStr(pyjson.Or(b.Get("start"), "9"))))
	out.Set("end", max(pyjson.OrStr(a.Get("end")), pyjson.OrStr(b.Get("end"))))
	ra, rb := a.GetObj("raw"), b.GetObj("raw")
	if ra != nil && rb != nil {
		days := append(slices.Clone(ra.GetList("days")), rb.GetList("days")...)
		if days == nil {
			days = []pyjson.Value{}
		}
		out.Set("raw", pyjson.Obj("days", days))
	}
	return out
}

// WeekdayNames maps --from/--to weekday names (English/German) to 0..6.
var WeekdayNames = func() map[string]int {
	m := map[string]int{}
	for i, names := range [][]string{
		{"mon", "monday", "mo", "montag"},
		{"tue", "tues", "tuesday", "di", "dienstag"},
		{"wed", "wednesday", "mi", "mittwoch"},
		{"thu", "thur", "thurs", "thursday", "do", "donnerstag"},
		{"fri", "friday", "fr", "freitag"},
		{"sat", "saturday", "sa", "samstag"},
		{"sun", "sunday", "so", "sonntag"},
	} {
		for _, n := range names {
			m[n] = i
		}
	}
	return m
}()

// RelativeDays maps today/tomorrow (also German) to day offsets.
var RelativeDays = map[string]int{"today": 0, "heute": 0, "tomorrow": 1, "morgen": 1}

// DaySpec is a parsed --from/--to value: a date, or a weekday (0..6).
type DaySpec struct {
	IsWeekday bool
	Weekday   int
	Date      pydate.Date
}

// ParseDaySpec parses a --from/--to value.
func ParseDaySpec(text string, today pydate.Date) (DaySpec, error) {
	key := strings.TrimRight(pytext.Lower(pytext.Strip(text)), ".")
	if n, ok := RelativeDays[key]; ok {
		return DaySpec{Date: today.AddDays(n)}, nil
	}
	if n, ok := WeekdayNames[key]; ok {
		return DaySpec{IsWeekday: true, Weekday: n}, nil
	}
	d, err := ParseDate(text, today)
	if err != nil {
		return DaySpec{}, valueErr("invalid day %s (use a date like 12.10. / 2026-10-12, "+
			"today, tomorrow, or a weekday like mon / montag)", pyjson.StrRepr(text))
	}
	return DaySpec{Date: d}, nil
}

// ResolveFromTo turns --from/--to into a (start, end) window (nil: not given).
func ResolveFromTo(from, to *string, today pydate.Date) (pydate.Date, pydate.Date, error) {
	if from == nil && to == nil {
		return pydate.Date{}, pydate.Date{}, valueErr("--from or --to is required")
	}
	monday := today.AddDays(-today.Weekday())
	start := today
	if from != nil {
		spec, err := ParseDaySpec(*from, today)
		if err != nil {
			return pydate.Date{}, pydate.Date{}, err
		}
		start = spec.Date
		if spec.IsWeekday {
			start = monday.AddDays(spec.Weekday)
		}
	}
	if to == nil {
		return start, start, nil
	}
	spec, err := ParseDaySpec(*to, today)
	if err != nil {
		return pydate.Date{}, pydate.Date{}, err
	}
	var end pydate.Date
	if spec.IsWeekday {
		end = monday.AddDays(spec.Weekday)
		for end.Before(start) {
			end = end.AddDays(7)
		}
	} else {
		end = spec.Date
		if end.Before(start) {
			return pydate.Date{}, pydate.Date{}, valueErr("--to (%s) is before --from (%s)",
				end.Strftime("%d.%m.%Y"), start.Strftime("%d.%m.%Y"))
		}
	}
	return start, end, nil
}

// SchoolDayWindow is today plus the next fwd / previous back school days
// from a timetable covering lo..hi, with a note when there are too few.
func SchoolDayWindow(tt *pyjson.Object, today pydate.Date, back, fwd int, lo, hi pydate.Date) (pydate.Date, pydate.Date, string) {
	days := SchoolDays(tt)
	var after, before []pydate.Date
	for _, d := range days {
		if d.After(today) {
			after = append(after, d)
		}
		if d.Before(today) {
			before = append(before, d)
		}
	}
	var notes []string
	if fwd != 0 && len(after) < fwd {
		notes = append(notes, fmt.Sprintf("only %d school days in the next %d days", len(after), hi.Sub(today)))
	}
	if back != 0 && len(before) < back {
		notes = append(notes, fmt.Sprintf("only %d school days in the last %d days", len(before), today.Sub(lo)))
	}
	end := today
	switch {
	case fwd > 0 && len(after) >= fwd:
		end = after[fwd-1]
	case fwd != 0:
		end = hi
	}
	start := today
	switch {
	case back > 0 && len(before) >= back:
		start = before[len(before)-back]
	case back != 0:
		start = lo
	}
	return start, end, strings.Join(notes, "; ")
}
