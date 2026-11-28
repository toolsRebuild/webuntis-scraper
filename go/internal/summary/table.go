package summary

import (
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

const (
	timeW  = 5
	minCol = 6
	maxCol = 24
)

var changeRoles = []string{"changed", "substitution", "extra", "no teacher"}

// AbsenceDays is absences.absence_days: (day, from, to) for every weekday
// an absence covers (it lives here because the table needs it too).
type AbsenceDay struct {
	Day      pydate.Date
	From, To string
}

// AbsenceDays returns the days an absence covers.
func AbsenceDays(item *pyjson.Object) []AbsenceDay {
	if !pyjson.Truthy(item.Get("start_date")) {
		return nil
	}
	first, err := pydate.FromISO(pyjson.OrStr(item.Get("start_date")))
	if err != nil {
		return nil
	}
	last, err := pydate.FromISO(pyjson.OrStr(pyjson.Or(item.Get("end_date"), item.Get("start_date"))))
	if err != nil {
		return nil
	}
	if last.Before(first) {
		last = first
	}
	var out []AbsenceDay
	for day := first; !day.After(last); day = day.AddDays(1) {
		if day.Weekday() < 5 || first.Equal(last) {
			from, to := "00:00", "24:00"
			if day.Equal(first) {
				from = pyjson.OrStr(pyjson.Or(item.Get("start_time"), "00:00"))
			}
			if day.Equal(last) {
				to = pyjson.OrStr(pyjson.Or(item.Get("end_time"), "24:00"))
			}
			out = append(out, AbsenceDay{day, from, to})
		}
	}
	return out
}

type span struct{ from, to string }

func absentSpans(absences *pyjson.Object) map[string][]span {
	out := map[string][]span{}
	for _, iv := range absences.GetList("items") {
		for _, d := range AbsenceDays(pyjson.AsObject(iv)) {
			out[d.Day.ISO()] = append(out[d.Day.ISO()], span{d.From, d.To})
		}
	}
	return out
}

func isAbsent(spans []span, start, end string) bool {
	for _, s := range spans {
		if s.from < end && s.to > start {
			return true
		}
	}
	return false
}

func blockRole(rows []*Row, absent bool) string {
	if len(rows) == 0 {
		return ""
	}
	labels := make([]string, len(rows))
	all := true
	for i, r := range rows {
		labels[i] = Label(r)
		if labels[i] != "cancelled" && labels[i] != "removed" {
			all = false
		}
	}
	if all {
		if slices.Contains(labels, "cancelled") {
			return "cancelled"
		}
		return "removed"
	}
	if absent {
		return "absent"
	}
	for _, role := range append([]string{"exam", "event"}, changeRoles...) {
		if slices.Contains(labels, role) {
			return role
		}
	}
	return ""
}

// cellKey identifies the content of a table cell (nil: empty period).
type cellKey struct{ lesson, rooms, role string }

type tableCell struct {
	lines []string
	key   *cellKey
	mark  string // "current", "past" or ""
}

func tableCellOf(rows []*Row, st Style, absent bool) ([]string, *cellKey) {
	if len(rows) == 0 {
		return nil, nil
	}
	role := blockRole(rows, absent)
	lesson := Plain(cellText(rows, st))
	var seen []pyjson.Value
	var rooms []pyjson.Value
	for _, r := range rows {
		for _, room := range r.Rooms {
			short := pyjson.AsObject(room).Get("short")
			if !slices.ContainsFunc(seen, func(v pyjson.Value) bool { return pyjson.Equal(v, short) }) {
				seen = append(seen, short)
				rooms = append(rooms, room)
			}
		}
	}
	roomPlain, roomStyled := Rooms(rooms, st)
	key := &cellKey{lesson, roomPlain, role}
	if !st.Enabled {
		if absent {
			lesson = "[" + lesson + "]"
		}
		if roomPlain != "" {
			return []string{lesson, roomPlain}, key
		}
		return []string{lesson}, key
	}
	if role != "" {
		lines := []string{st.Role(role, lesson)}
		if roomPlain != "" {
			lines = append(lines, st.Role(role, Plain(roomStyled)))
		}
		return lines, key
	}
	if roomPlain != "" {
		return []string{cellText(rows, st), roomStyled}, key
	}
	return []string{cellText(rows, st)}, key
}

var box = map[[4]bool]string{
	{true, true, true, true}: "┼", {true, true, true, false}: "┤",
	{true, true, false, true}: "├", {true, true, false, false}: "│",
	{false, true, true, true}: "┬", {true, false, true, true}: "┴",
	{false, false, true, true}: "─", {false, true, false, true}: "┌",
	{false, true, true, false}: "┐", {true, false, false, true}: "└",
	{true, false, true, false}:  "┘",
	{true, false, false, false}: "│", {false, true, false, false}: "│",
	{false, false, true, false}: "─", {false, false, false, true}: "─",
}

func junction(up, down, left, right bool) string {
	if s, ok := box[[4]bool{up, down, left, right}]; ok {
		return s
	}
	return " "
}

// floorDiv is Python's // for ints.
func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func columnWidths(heads []string, cells [][]tableCell, width int) []int {
	need := make([]int, len(heads))
	for c, h := range heads {
		w := pytext.Len(Plain(h))
		for _, cell := range cells[c] {
			extra := 0
			if cell.mark == "current" {
				extra = 2
			}
			for k, l := range cell.lines {
				n := pytext.Len(Plain(l))
				if k == 0 {
					n += extra
				}
				w = max(w, n)
			}
		}
		need[c] = min(max(w, minCol), maxCol)
	}
	fixed := timeW + 4
	total := fixed
	for _, w := range need {
		total += w + 3
	}
	if total > width {
		budget := max(floorDiv(width-fixed, max(len(need), 1))-3, minCol)
		for i := range need {
			need[i] = min(need[i], budget)
		}
	}
	return need
}

func blockMark(marks []string) string {
	if slices.Contains(marks, "current") {
		return "current"
	}
	if len(marks) > 0 {
		for _, m := range marks {
			if m != "past" {
				return ""
			}
		}
		return "past"
	}
	return ""
}

func markLines(lines []string, mark, role string, st Style) []string {
	if mark == "current" && len(lines) > 0 {
		first := lines[0]
		if Plain(first) == first {
			first = st.Bold(st.Yellow(first))
		}
		return append([]string{st.Bold(st.Yellow("▶ ")) + first}, lines[1:]...)
	}
	if mark == "past" && role != "cancelled" && role != "removed" {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = st.Dim(Plain(l))
		}
		return out
	}
	return lines
}

// A body line of a table column: text, a horizontal line or open space.
type lineKind int

const (
	lineText lineKind = iota
	lineRule
	lineOpen
)

type colLine struct {
	kind lineKind
	text string
}

func drawTable(st Style, units []Unit, heads []string, cells [][]tableCell, width int,
	periods []string, today int) []string {
	widths := append([]int{timeW}, columnWidths(heads, cells, width)...)
	n := len(units)
	if len(periods) == 0 {
		periods = make([]string, n)
	}
	cols := [][]colLine{{}}
	for i, u := range units {
		var times []string
		switch periods[i] {
		case "current":
			times = []string{st.Bold(st.Yellow(u.Start)), st.Bold(st.Yellow(u.End))}
		case "past":
			times = []string{st.Dim(u.Start), st.Dim(u.End)}
		default:
			times = []string{u.Start, st.Dim(u.End)}
		}
		for _, t := range times {
			cols[0] = append(cols[0], colLine{lineText, t})
		}
		if i < n-1 {
			cols[0] = append(cols[0], colLine{kind: lineRule})
		}
	}
	for _, col := range cells {
		var lines []colLine
		last := -1
		for i, c := range col {
			if c.key != nil {
				last = i
			}
		}
		for i := 0; i < n; {
			content, key := col[i].lines, col[i].key
			if key == nil && i > last {
				for k := 0; k < (n-1-i)*3+2; k++ {
					lines = append(lines, colLine{kind: lineOpen})
				}
				break
			}
			j := i
			for key != nil && j+1 < n && col[j+1].key != nil && *col[j+1].key == *key {
				j++
			}
			if key != nil {
				var marks []string
				for _, c := range col[i : j+1] {
					marks = append(marks, c.mark)
				}
				content = markLines(content, blockMark(marks), key.role, st)
			}
			height := (j-i)*3 + 2
			for k := 0; k < height; k++ {
				t := ""
				if k < len(content) {
					t = content[k]
				}
				lines = append(lines, colLine{lineText, t})
			}
			if j < n-1 {
				lines = append(lines, colLine{kind: lineRule})
			}
			i = j + 1
		}
		cols = append(cols, lines)
	}
	height := len(cols[0])
	state := func(k, y int) colLine {
		if k < 0 || k >= len(cols) {
			return colLine{kind: lineOpen}
		}
		c := cols[k]
		if y < 0 {
			y += len(c)
		}
		return c[y]
	}
	vertical := func(k, y int) bool {
		return state(k-1, y).kind != lineOpen || state(k, y).kind != lineOpen
	}
	rule := func(left, mid, right string) string {
		parts := make([]string, len(widths))
		for i, w := range widths {
			parts[i] = strings.Repeat("─", w+2)
		}
		return left + strings.Join(parts, mid) + right
	}
	headCells := []string{st.Bold(st.T("Time"))}
	for c, h := range heads {
		if c == today {
			headCells = append(headCells, st.Bold(st.Yellow(h)))
		} else {
			headCells = append(headCells, st.Bold(h))
		}
	}
	parts := make([]string, len(headCells))
	for i, h := range headCells {
		parts[i] = " " + Fit(h, widths[i]) + " "
	}
	var sep strings.Builder
	for k := 0; k <= len(cols); k++ {
		sep.WriteString(junction(true, vertical(k, 0), k > 0, k < len(cols)))
		if k < len(cols) {
			sep.WriteString(strings.Repeat("─", widths[k]+2))
		}
	}
	out := []string{rule("┌", "┬", "┐"), "│" + strings.Join(parts, "│") + "│", sep.String()}
	for y := 0; y < height; y++ {
		var line strings.Builder
		for k := 0; k <= len(cols); k++ {
			left, right := state(k-1, y).kind == lineRule, state(k, y).kind == lineRule
			switch {
			case left || right:
				line.WriteString(junction(vertical(k, y-1), vertical(k, y+1), left, right))
			case vertical(k, y):
				line.WriteString("│")
			default:
				line.WriteString(" ")
			}
			if k < len(cols) {
				switch t := state(k, y); t.kind {
				case lineRule:
					line.WriteString(strings.Repeat("─", widths[k]+2))
				case lineOpen:
					line.WriteString(strings.Repeat(" ", widths[k]+2))
				default:
					line.WriteString(" " + Fit(t.text, widths[k]) + " ")
				}
			}
		}
		out = append(out, pytext.RStrip(line.String()))
	}
	closed := make([]bool, len(cols))
	for k := range cols {
		closed[k] = state(k, height-1).kind != lineOpen
	}
	var bottom strings.Builder
	for k := 0; k <= len(cols); k++ {
		bottom.WriteString(junction(vertical(k, height-1), false, k > 0 && closed[k-1], k < len(cols) && closed[k]))
		if k < len(cols) {
			ch := " "
			if closed[k] {
				ch = "─"
			}
			bottom.WriteString(strings.Repeat(ch, widths[k]+2))
		}
	}
	return append(out, pytext.RStrip(bottom.String()))
}

func uniqueJoin(names []string) string {
	var out []string
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return strings.Join(out, "/")
}

func subjectOrTitle(r *Row) string {
	if r.Subject != "" {
		return r.Subject
	}
	return r.Title
}

func nowLine(rows []*Row, live *liveState, st Style) string {
	if len(live.Current) > 0 {
		var idx []int
		for i := range live.Current {
			idx = append(idx, i)
		}
		slices.Sort(idx)
		var names []string
		end := ""
		for k, i := range idx {
			names = append(names, subjectOrTitle(rows[i]))
			if k == 0 || rows[i].End < end {
				end = rows[i].End
			}
		}
		return st.Bold(st.Yellow(st.T("▶ now {now} · {names} · {left} left", "now", live.Now,
			"names", uniqueJoin(names), "left", FmtMinutes(MinutesBetween(live.Now, end)))))
	}
	var next []*Row
	first := ""
	for _, r := range rows {
		if TakesPlace(r) && r.Start > live.Now {
			if len(next) == 0 || r.Start < first {
				first = r.Start
			}
			next = append(next, r)
		}
	}
	var names []string
	for _, r := range next {
		if r.Start == first {
			names = append(names, subjectOrTitle(r))
		}
	}
	return st.Cyan(st.T("now {now} · next: {names} at {first} (in {left})", "now", live.Now,
		"names", uniqueJoin(names), "first", first, "left", FmtMinutes(live.NextIn)))
}

func periodMark(u Unit, hm string) string {
	if u.End <= hm {
		return "past"
	}
	if u.Start <= hm && hm < u.End {
		return "current"
	}
	return ""
}

func renderTable(tt *pyjson.Object, st Style, width int, absences *pyjson.Object, now *pydate.DateTime) []string {
	days := DaysRows(tt)
	if len(days) == 0 {
		return []string{"", st.Dim("  " + st.T("No lessons in this window."))}
	}
	units := gridUnits(tt, days)
	absent := absentSpans(absences)
	type week struct {
		key  [2]int
		days []string
	}
	var weeks []week
	for _, d := range days.Sorted() {
		iso := isoOf(d.Date)
		dt, err := pydate.FromISO(iso)
		var key [2]int
		if err == nil {
			y, w := dt.ISOCalendar()
			key = [2]int{y, w}
		}
		if i := slices.IndexFunc(weeks, func(w week) bool { return w.key == key }); i >= 0 {
			weeks[i].days = append(weeks[i].days, iso)
		} else {
			weeks = append(weeks, week{key, []string{iso}})
		}
	}
	today := ""
	if now != nil {
		today = now.Date().ISO()
	}
	var out []string
	for _, wk := range weeks {
		sl := map[string][][]*Row{}
		for _, d := range wk.days {
			sl[d] = slots(days.Get(d), units)
		}
		var used []int
		for i := range units {
			for _, d := range wk.days {
				if len(sl[d][i]) > 0 {
					used = append(used, i)
					break
				}
			}
		}
		if len(used) == 0 {
			continue
		}
		var rows []int
		for i := used[0]; i <= used[len(used)-1]; i++ {
			rows = append(rows, i)
		}
		todayIdx := slices.Index(wk.days, today)
		var live *liveState
		if today != "" && todayIdx >= 0 {
			live = liveStateOf(today, days.Get(today), now)
		}
		periods := make([]string, len(rows))
		if live != nil {
			for k, i := range rows {
				periods[k] = periodMark(units[i], live.Now)
			}
		}
		mark := func(d string, k, i int) string {
			if live == nil || d != today || len(sl[d][i]) == 0 {
				return ""
			}
			if periods[k] == "current" && !slices.ContainsFunc(sl[d][i], TakesPlace) {
				return ""
			}
			return periods[k]
		}
		cells := make([][]tableCell, len(wk.days))
		for c, d := range wk.days {
			for k, i := range rows {
				abs := len(sl[d][i]) > 0 && isAbsent(absent[d], units[i].Start, units[i].End)
				lines, key := tableCellOf(sl[d][i], st, abs)
				cells[c] = append(cells[c], tableCell{lines, key, mark(d, k, i)})
			}
		}
		heads := make([]string, len(wk.days))
		for i, d := range wk.days {
			heads[i] = FmtDay(d, st.Lang)
		}
		var us []Unit
		for _, i := range rows {
			us = append(us, units[i])
		}
		out = append(out, "")
		out = append(out, drawTable(st, us, heads, cells, width, periods, todayIdx)...)
		if live != nil {
			out = append(out, nowLine(days.Get(today), live, st))
		}
	}
	return out
}
