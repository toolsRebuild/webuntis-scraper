package summary

import (
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// Row is one lesson of a day as the views see it (_rows_from_grid /
// _rows_from_lessons).
type Row struct {
	Start, End  string
	Status      string
	IsCancelled bool
	IsExam      bool
	Subject     string
	Title       string
	Teachers    []pyjson.Value
	Rooms       []pyjson.Value
	Note        string
	IsEvent     bool
	IsRemoved   bool
	NoTeacher   bool
	fromGrid    bool // built by _rows_from_grid (which has the last three keys)
}

// Value is the row as the Python dict (for golden comparisons).
func (r *Row) Value() *pyjson.Object {
	list := func(l []pyjson.Value) []pyjson.Value {
		if l == nil {
			return []pyjson.Value{}
		}
		return l
	}
	o := pyjson.Obj("start", r.Start, "end", r.End, "status", r.Status, "is_cancelled", r.IsCancelled,
		"is_exam", r.IsExam, "subject", r.Subject, "title", r.Title, "teachers", list(r.Teachers),
		"rooms", list(r.Rooms), "note", r.Note)
	if r.fromGrid {
		o.Set("is_event", r.IsEvent)
		o.Set("is_removed", r.IsRemoved)
		o.Set("no_teacher", r.NoTeacher)
	}
	return o
}

// Day is a day key and its rows.
type Day struct {
	Date pyjson.Value
	Rows []*Row
}

// Days is an insertion-ordered map of day -> rows.
type Days []Day

func (d Days) find(key pyjson.Value) int {
	for i := range d {
		if pyjson.Equal(d[i].Date, key) {
			return i
		}
	}
	return -1
}

// Get returns the rows of an ISO day.
func (d Days) Get(iso string) []*Row {
	if i := d.find(iso); i >= 0 {
		return d[i].Rows
	}
	return nil
}

// Has reports whether an ISO day is present.
func (d Days) Has(iso string) bool { return d.find(iso) >= 0 }

// Sorted returns the days sorted by date.
func (d Days) Sorted() Days {
	out := slices.Clone(d)
	slices.SortStableFunc(out, func(a, b Day) int { return strings.Compare(isoOf(a.Date), isoOf(b.Date)) })
	return out
}

func isoOf(v pyjson.Value) string {
	if v == nil {
		return ""
	}
	return pyjson.Str(v)
}

func rowsFromGrid(tt *pyjson.Object) Days {
	var days Days
	for _, dv := range tt.GetList("days") {
		day := pyjson.AsObject(dv)
		rows := []*Row{}
		for _, ev := range day.GetList("entries") {
			e := pyjson.AsObject(ev)
			title := pyjson.OrStr(pyjson.Or(e.Get("info"), e.Get("lesson_text")))
			if title == "" {
				title = pytext.Title(strings.ReplaceAll(pyjson.OrStr(e.Get("type")), "_", " "))
			}
			rows = append(rows, &Row{
				Start:       pytext.Slice(pyjson.OrStr(e.Get("start")), 11, 16),
				End:         pytext.Slice(pyjson.OrStr(e.Get("end")), 11, 16),
				Status:      pyjson.OrStr(pyjson.Or(e.Get("status"), "REGULAR")),
				IsCancelled: pyjson.Truthy(e.Get("is_cancelled")),
				IsExam:      pyjson.Truthy(e.Get("is_exam")),
				Subject:     Shorts(e.GetList("subjects")),
				Title:       title,
				Teachers:    e.GetList("teachers"),
				Rooms:       e.GetList("rooms"),
				Note:        pyjson.OrStr(pyjson.Or(e.Get("substitution_text"), e.Get("lesson_text"))),
				IsEvent:     pyjson.Truthy(e.Get("is_event")),
				IsRemoved:   pyjson.Truthy(e.Get("is_removed")),
				NoTeacher:   pyjson.Truthy(e.Get("no_teacher")),
				fromGrid:    true,
			})
		}
		key := day.Get("date")
		if i := days.find(key); i >= 0 {
			days[i].Rows = rows
		} else {
			days = append(days, Day{key, rows})
		}
	}
	return days
}

func rowsFromLessons(tt *pyjson.Object) Days {
	var days Days
	for _, lv := range tt.GetList("lessons") {
		l := pyjson.AsObject(lv)
		status := "REGULAR"
		if pyjson.Truthy(l.Get("is_cancelled")) {
			status = "CANCELLED"
		} else if pyjson.Truthy(l.Get("is_substitution")) {
			status = "CHANGED"
		}
		r := &Row{
			Start:       pyjson.OrStr(l.Get("start_time")),
			End:         pyjson.OrStr(l.Get("end_time")),
			Status:      status,
			IsCancelled: pyjson.Truthy(l.Get("is_cancelled")),
			IsExam:      pyjson.Truthy(l.Get("is_exam")),
			Subject:     Shorts(l.GetList("subjects")),
			Title:       pyjson.OrStr(l.Get("type")),
			Teachers:    l.GetList("teachers"),
			Rooms:       l.GetList("rooms"),
			Note:        pyjson.OrStr(pyjson.Or(l.Get("substitution_text"), l.Get("text"))),
		}
		key := l.Get("date")
		if i := days.find(key); i >= 0 {
			days[i].Rows = append(days[i].Rows, r)
		} else {
			days = append(days, Day{key, []*Row{r}})
		}
	}
	return days
}

func rawDays(tt *pyjson.Object) Days {
	if tt.Has("days") {
		return rowsFromGrid(tt)
	}
	return rowsFromLessons(tt)
}

func nonEmpty(days Days) Days {
	var out Days
	for _, d := range days {
		if pyjson.Truthy(d.Date) && len(d.Rows) > 0 {
			out = append(out, d)
		}
	}
	return out
}

func sortRows(rows []*Row) []*Row {
	out := slices.Clone(rows)
	slices.SortStableFunc(out, func(a, b *Row) int {
		if c := strings.Compare(a.Start, b.Start); c != 0 {
			return c
		}
		return strings.Compare(a.Subject, b.Subject)
	})
	return out
}

// DaysRows is _days_rows: the days with lessons, each sorted by (start, subject).
func DaysRows(tt *pyjson.Object) Days {
	days := nonEmpty(rawDays(tt))
	for i := range days {
		days[i].Rows = sortRows(days[i].Rows)
	}
	return days
}

// Label is the most specific label of a row ("" for a regular lesson).
func Label(r *Row) string {
	switch {
	case r.IsCancelled:
		return "cancelled"
	case r.IsRemoved:
		return "removed"
	case r.IsExam:
		return "exam"
	case r.IsEvent:
		return "event"
	case r.NoTeacher:
		return "no teacher"
	}
	return statusLabels[r.Status]
}

// TakesPlace reports whether a row isn't cancelled and the class wasn't removed.
func TakesPlace(r *Row) bool { return !r.IsCancelled && !r.IsRemoved }

// liveState is _live_state's result.
type liveState struct {
	Now        string
	Past       map[int]bool
	Current    map[int]bool
	LineBefore int // -1: none
	NextIn     int
	HasNext    bool
}

func liveStateOf(dayISO string, rows []*Row, now *pydate.DateTime) *liveState {
	if now == nil || dayISO != now.Date().ISO() {
		return nil
	}
	hm := now.Strftime("%H:%M")
	lastEnd, any := "", false
	for _, r := range rows {
		if TakesPlace(r) && r.Start != "" && r.End != "" {
			if !any || r.End > lastEnd {
				lastEnd = r.End
			}
			any = true
		}
	}
	if !any || hm >= lastEnd {
		return nil
	}
	st := &liveState{Now: hm, Past: map[int]bool{}, Current: map[int]bool{}, LineBefore: -1}
	for i, r := range rows {
		if r.End != "" && r.End <= hm {
			st.Past[i] = true
		} else if TakesPlace(r) && r.Start != "" && r.Start <= hm && hm < r.End {
			st.Current[i] = true
		}
	}
	if len(st.Current) == 0 {
		for _, r := range rows {
			if TakesPlace(r) && r.Start > hm {
				for j, x := range rows {
					if x.Start > hm {
						st.LineBefore = j
						break
					}
				}
				st.NextIn, st.HasNext = MinutesBetween(hm, r.Start), true
				break
			}
		}
	}
	return st
}

func dayHeader(dayISO string, rows []*Row, note string, st Style) string {
	header := st.Bold(FmtDay(dayISO, st.Lang))
	first, last, any := "", "", false
	for _, r := range rows {
		if !r.IsCancelled && !r.IsRemoved {
			if !any || r.Start < first {
				first = r.Start
			}
			if !any || r.End > last {
				last = r.End
			}
			any = true
		}
	}
	if any {
		header += st.Dim("  " + first + "–" + last)
	}
	if note != "" {
		header += "  " + st.Yellow("("+note+")")
	}
	return header
}

// window is the meta.window of the payload.
type window struct{ start, note pyjson.Value }

func windowOf(w *pyjson.Object) window { return window{w.Get("start"), w.Get("note")} }

// noteFor is window.get("note", "") on the window's first day.
func (w window) noteFor(day string) string {
	if pyjson.Equal(w.start, day) {
		return pyjson.OrStr(w.note)
	}
	return ""
}

func renderTimetable(tt *pyjson.Object, st Style, w *pyjson.Object, now *pydate.DateTime) []string {
	days := nonEmpty(rawDays(tt))
	win := windowOf(w)
	if len(days) == 0 {
		note := ""
		if pyjson.Truthy(w.Get("note")) {
			note = " (" + pyjson.Str(w.Get("note")) + ")"
		}
		return []string{"", st.Dim("  " + st.T("No lessons in this window.") + note)}
	}
	subjW, teachW, roomW := 0, 0, 0
	for _, d := range days {
		for _, r := range d.Rows {
			if r.Subject == "" {
				continue
			}
			tp, _ := Teachers(r.Teachers, st)
			rp, _ := Rooms(r.Rooms, st)
			subjW = max(subjW, pytext.Len(r.Subject))
			teachW = max(teachW, pytext.Len(tp))
			roomW = max(roomW, pytext.Len(rp))
		}
	}
	var out []string
	for _, d := range days.Sorted() {
		dayISO := isoOf(d.Date)
		out = append(out, "", dayHeader(dayISO, d.Rows, win.noteFor(dayISO), st))
		rows := sortRows(d.Rows)
		live := liveStateOf(dayISO, rows, now)
		prevSlot, hasPrev := [2]string{}, false
		for idx, r := range rows {
			if live != nil && live.LineBefore == idx {
				out = append(out, "  "+st.Cyan(st.T("──── now {now} · next in {left} ────",
					"now", live.Now, "left", FmtMinutes(live.NextIn))))
			}
			isCurrent := live != nil && live.Current[idx]
			isPast := live != nil && live.Past[idx]
			slot := [2]string{r.Start, r.End}
			tm := ""
			if !hasPrev || slot != prevSlot {
				tm = r.Start + "–" + r.End
			}
			prevSlot, hasPrev = slot, true
			label := Label(r)
			tPlain, tStyled := Teachers(r.Teachers, st)
			rPlain, rStyled := Rooms(r.Rooms, st)
			gutter := "  "
			if isCurrent {
				gutter = st.Bold(st.Yellow("▶")) + " "
			}
			cell := tm
			if isCurrent {
				cell = st.Bold(tm)
			}
			line := gutter + cell + strings.Repeat(" ", max(11-pytext.Len(tm), 0)) + "  "
			if r.Subject != "" && !r.IsEvent {
				subject := st.Bold(r.Subject)
				if isTinted(label) {
					subject = st.Role(label, r.Subject)
				}
				line += pad(subject, r.Subject, subjW) + "  "
				line += pad(tStyled, tPlain, teachW) + "  "
				line += pad(rStyled, rPlain, roomW)
			} else {
				title := r.Title
				if title == "" {
					title = r.Subject
				}
				line += st.Role("event", "★ "+title)
				if tPlain != "" {
					line += "  " + tStyled
				}
				if rPlain != "" {
					line += "  " + rStyled
				}
			}
			if r.Note != "" {
				line += "  " + st.Dim(r.Note)
			}
			if label == "" {
				line = pytext.RStrip(line)
			}
			if label == "cancelled" || label == "removed" {
				line = st.Role(label, Plain(line)) + "  " + labelTag(label, st)
			} else if label != "" {
				line += "  " + labelTag(label, st)
			}
			if isCurrent {
				left := MinutesBetween(live.Now, r.End)
				line += "  " + st.Bold(st.Yellow(st.T("now · {left} left", "left", FmtMinutes(left))))
			} else if isPast && label != "cancelled" && label != "removed" {
				line = st.Dim(Plain(line))
			}
			out = append(out, line)
		}
	}
	return out
}

// Unit is a period (start, end) "HH:MM".
type Unit struct{ Start, End string }

func gridUnits(tt *pyjson.Object, days Days) []Unit {
	var grid []Unit
	for _, uv := range tt.GetList("time_grid") {
		u := pyjson.AsObject(uv)
		if pyjson.Truthy(u.Get("start")) && pyjson.Truthy(u.Get("end")) {
			grid = append(grid, Unit{pyjson.OrStr(u.Get("start")), pyjson.OrStr(u.Get("end"))})
		}
	}
	if len(grid) > 0 {
		return grid
	}
	var units []Unit
	for _, d := range days {
		for _, r := range d.Rows {
			u := Unit{r.Start, r.End}
			if r.Start != "" && r.End != "" && !slices.Contains(units, u) {
				units = append(units, u)
			}
		}
	}
	slices.SortFunc(units, func(a, b Unit) int {
		if c := strings.Compare(a.Start, b.Start); c != 0 {
			return c
		}
		return strings.Compare(a.End, b.End)
	})
	return units
}

func slots(rows []*Row, units []Unit) [][]*Row {
	out := make([][]*Row, len(units))
	for i, u := range units {
		for _, r := range rows {
			if r.Start < u.End && r.End > u.Start {
				out[i] = append(out[i], r)
			}
		}
	}
	return out
}

func token(r *Row, st Style) string {
	if r.IsEvent || r.Subject == "" {
		t := r.Title
		if t == "" {
			t = r.Subject
		}
		return st.Role("event", "★ "+t)
	}
	name, label := r.Subject, Label(r)
	switch label {
	case "cancelled", "removed":
		if st.Enabled {
			return st.Role(label, name)
		}
		return "~" + name + "~"
	case "exam":
		return st.Role("exam", name) + "!"
	case "changed", "substitution", "extra", "no teacher":
		return st.Role(label, name) + "*"
	}
	return name
}

func cellText(rows []*Row, st Style) string {
	type key struct{ subject, title, label string }
	var parts []string
	var seen []key
	for _, r := range rows {
		k := key{r.Subject, r.Title, Label(r)}
		if slices.Contains(seen, k) {
			continue
		}
		seen = append(seen, k)
		parts = append(parts, token(r, st))
	}
	return strings.Join(parts, "/")
}

// Fit pads styled to width visible characters, or cuts it with "…".
func Fit(styled string, width int) string {
	plain := Plain(styled)
	if n := pytext.Len(plain); n <= width {
		return styled + strings.Repeat(" ", width-n)
	}
	return pytext.Head(plain, max(width-1, 0)) + "…"
}

func renderOneline(tt *pyjson.Object, st Style, w *pyjson.Object) []string {
	days := DaysRows(tt)
	if len(days) == 0 {
		return []string{st.Dim(st.T("No lessons in this window."))}
	}
	units := gridUnits(tt, days)
	win := windowOf(w)
	var out []string
	for _, d := range days.Sorted() {
		s := slots(d.Rows, units)
		first, last := -1, -1
		for i, sl := range s {
			if len(sl) > 0 {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		var tokens []string
		if first >= 0 {
			for _, sl := range s[first : last+1] {
				if len(sl) > 0 {
					tokens = append(tokens, cellText(sl, st))
				} else {
					tokens = append(tokens, st.Dim("-"))
				}
			}
		}
		placed := map[*Row]bool{}
		for _, sl := range s {
			for _, r := range sl {
				placed[r] = true
			}
		}
		for _, r := range d.Rows {
			if !placed[r] {
				tokens = append(tokens, token(r, st))
			}
		}
		iso := isoOf(d.Date)
		out = append(out, dayHeader(iso, d.Rows, win.noteFor(iso), st)+"  "+strings.Join(tokens, " "))
	}
	return out
}
