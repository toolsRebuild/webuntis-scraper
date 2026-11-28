package summary

import (
	"fmt"
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

func renderExams(exams *pyjson.Object, st Style) []string {
	items := slices.Clone(exams.GetList("exams"))
	if len(items) == 0 {
		return nil
	}
	out := []string{"", st.Bold(st.T("Exams"))}
	slices.SortStableFunc(items, func(a, b pyjson.Value) int {
		x, y := pyjson.AsObject(a), pyjson.AsObject(b)
		if c := strings.Compare(pyjson.OrStr(x.Get("date")), pyjson.OrStr(y.Get("date"))); c != 0 {
			return c
		}
		return strings.Compare(pyjson.OrStr(x.Get("start_time")), pyjson.OrStr(y.Get("start_time")))
	})
	for _, ev := range items {
		e := pyjson.AsObject(ev)
		when := "?"
		if pyjson.Truthy(e.Get("date")) {
			when = FmtDay(pyjson.OrStr(e.Get("date")), st.Lang)
		}
		if pyjson.Truthy(e.Get("start_time")) {
			when += " " + pyjson.OrStr(e.Get("start_time"))
		}
		subj := Shorts(e.GetList("subjects"))
		name := pyjson.OrStr(pyjson.Or(e.Get("name"), e.Get("type")))
		rooms := Shorts(e.GetList("rooms"))
		line := "  " + pytext.Ljust(when, 16) + " " + st.Magenta(subj) + "  " + name
		if rooms != "" {
			line += "  " + st.Cyan(rooms)
		}
		out = append(out, line)
	}
	return out
}

func renderHomeworkSection(hw *pyjson.Object, st Style) []string {
	var items []pyjson.Value
	for _, h := range hw.GetList("items") {
		if !pyjson.Truthy(pyjson.AsObject(h).Get("completed")) {
			items = append(items, h)
		}
	}
	if len(items) == 0 {
		return nil
	}
	out := []string{"", st.Bold(st.T("Homework"))}
	slices.SortStableFunc(items, func(a, b pyjson.Value) int {
		return strings.Compare(pyjson.OrStr(pyjson.AsObject(a).Get("due_date")),
			pyjson.OrStr(pyjson.AsObject(b).Get("due_date")))
	})
	for _, hv := range items {
		h := pyjson.AsObject(hv)
		due := "?"
		if pyjson.Truthy(h.Get("due_date")) {
			due = FmtDay(pyjson.OrStr(h.Get("due_date")), st.Lang)
		}
		subj := Shorts(h.GetList("subjects"))
		text := pytext.JoinWords(pyjson.OrStr(h.Get("text")))
		out = append(out, "  "+st.T("due {day}", "day", due)+"  "+st.Bold(subj)+"  "+pytext.Head(text, 80))
	}
	return out
}

func countLine(payload *pyjson.Object, st Style) string {
	var parts []string
	if abs := payload.GetObj("absences"); abs.Has("items") {
		items := abs.GetList("items")
		n := len(items)
		unexcused := 0
		for _, a := range items {
			if !pyjson.Truthy(pyjson.AsObject(a).Get("is_excused")) {
				unexcused++
			}
		}
		key := "{n} absences"
		if n == 1 {
			key = "{n} absence"
		}
		txt := st.T(key, "n", fmt.Sprint(n))
		if unexcused > 0 {
			txt += st.T(" ({n} not excused)", "n", fmt.Sprint(unexcused))
			txt = st.Red(txt)
		}
		parts = append(parts, txt)
	}
	if msgs := payload.GetObj("messages"); msgs.Has("items") {
		unread := 0
		for _, m := range msgs.GetList("items") {
			if !pyjson.Truthy(pyjson.AsObject(m).Get("read")) {
				unread++
			}
		}
		key := "{n} unread messages"
		if unread == 1 {
			key = "{n} unread message"
		}
		txt := st.T(key, "n", fmt.Sprint(unread))
		if unread > 0 {
			txt = st.Yellow(txt)
		}
		parts = append(parts, txt)
	}
	return strings.Join(parts, st.Dim(" · "))
}

// getOr is d.get(key, default) formatted with str() (None -> "None").
func getOr(o *pyjson.Object, key, def string) string {
	if v, ok := o.Lookup(key); ok {
		return pyjson.Str(v)
	}
	return def
}

// RenderSummary renders the day view (layout "days"), --oneline or
// --table. now marks the running lesson; width is the terminal width.
func RenderSummary(payload *pyjson.Object, color bool, now pydate.DateTime, layout string, width int, lang string) string {
	st := NewStyle(color, lang)
	meta := payload.GetObj("meta")
	win := meta.GetObj("window")
	if layout == "oneline" {
		section := payload.GetObj("timetable")
		if section.Has("error") {
			return st.Red("timetable: " + pyjson.Str(section.Get("error")))
		}
		return strings.Join(renderOneline(section, st, win), "\n")
	}
	header := st.Bold(pyjson.OrStr(meta.Get("user"))) + st.Dim(" · "+pyjson.OrStr(meta.Get("school"))+
		" · "+getOr(win, "start", "")+" → "+getOr(win, "end", ""))
	if pyjson.Truthy(meta.Get("cached_at")) {
		header += "  " + st.Yellow("("+CacheAge(pyjson.OrStr(meta.Get("cached_at")), now, lang)+")")
	}
	lines := []string{header}
	for _, name := range []string{"timetable", "exams", "homework"} {
		section := payload.GetObj(name)
		if !pyjson.Truthy(payload.Get(name)) {
			continue
		}
		if section.Has("error") {
			lines = append(lines, "", st.Red(name+": "+pyjson.Str(section.Get("error"))))
			continue
		}
		switch {
		case name == "timetable" && layout == "table":
			lines = append(lines, renderTable(section, st, width, payload.GetObj("absences"), &now)...)
		case name == "timetable":
			lines = append(lines, renderTimetable(section, st, win, &now)...)
		case name == "exams":
			lines = append(lines, renderExams(section, st)...)
		default:
			lines = append(lines, renderHomeworkSection(section, st)...)
		}
	}
	if c := countLine(payload, st); c != "" {
		lines = append(lines, "", c)
	}
	for _, n := range []string{"absences", "messages"} {
		if s := payload.GetObj(n); s.Has("error") {
			lines = append(lines, st.Red(n+": "+pyjson.Str(s.Get("error"))))
		}
	}
	return strings.Join(lines, "\n")
}

type legendRow struct {
	key, subject    string
	teachers, rooms []pyjson.Value
	label           string
}

func el(kv ...pyjson.Value) []pyjson.Value { return []pyjson.Value{pyjson.Obj(kv...)} }

var legendRows = []legendRow{
	{"regular", "MATH", el("short", "TCH1"), el("short", "R101"), ""},
	{"cancelled", "GEO", el("short", "TCH2"), el("short", "R101"), "cancelled"},
	{"removed", "ETH", el("short", "TCH5"), el("short", "R102"), "removed"},
	{"substitute", "ENG", el("short", "TCH4", "status", "ADDED", "replaces", "TCH3"),
		el("short", "R101"), "changed"},
	{"new room", "PROG", el("short", "TCH6"),
		el("short", "R205", "status", "ADDED", "replaces", "R101"), "changed"},
	{"no teacher", "NET", el("short", "TCH7", "status", "REMOVED"), el("short", "R103"), "no teacher"},
	{"exam", "MATH", el("short", "TCH1"), el("short", "R101"), "exam"},
}

// RenderLegend explains the colors and markers of the day view.
func RenderLegend(color bool, lang string) string {
	st := NewStyle(color, lang)
	lines := []string{st.Bold(st.T("Legend"))}
	w := 11
	for _, r := range legendRows {
		w = max(w, pytext.Len(st.T(r.key))+1)
	}
	for _, k := range []string{"event", "now", "absent"} {
		w = max(w, pytext.Len(st.T(k))+1)
	}
	tw, rw := 15, 15
	for _, r := range legendRows {
		tp, _ := Teachers(r.teachers, st)
		rp, _ := Rooms(r.rooms, st)
		tw, rw = max(tw, pytext.Len(tp)), max(rw, pytext.Len(rp))
	}
	for _, r := range legendRows {
		name := st.T(r.key)
		tp, ts := Teachers(r.teachers, st)
		rp, rs := Rooms(r.rooms, st)
		subj := st.Bold(r.subject)
		if isTinted(r.label) {
			subj = st.Role(r.label, r.subject)
		}
		row := pad(subj, r.subject, 5) + "  " + pad(ts, tp, tw) + "  " + pad(rs, rp, rw)
		if r.label == "cancelled" || r.label == "removed" {
			row = st.Role(r.label, Plain(row))
		}
		lines = append(lines, pytext.RStrip("  "+pytext.Ljust(name, w)+" "+row+"  "+labelTag(r.label, st)))
	}
	lines = append(lines, "  "+pytext.Ljust(st.T("event"), w)+" "+st.Role("event", "★ EVENT")+
		"  TCH8, TCH9  "+st.Role("event", st.T("event")))
	lines = append(lines, "  "+pytext.Ljust(st.T("now"), w)+" "+st.Bold(st.Yellow("▶"))+
		st.T(" the running lesson, ")+st.Dim(st.T("dimmed"))+st.T(" = already over"))
	absent := "[MATH]"
	if st.Enabled {
		absent = st.Role("absent", "MATH")
	}
	lines = append(lines, "  "+pytext.Ljust(st.T("absent"), w)+" "+absent+
		st.T(" in --table: a lesson you were absent from"))
	return strings.Join(lines, "\n")
}

func isoOr(v pyjson.Value, today pydate.Date) pydate.Date {
	d, err := pydate.FromISO(pyjson.OrStr(pyjson.Or(v, today.ISO())))
	if err != nil {
		return today
	}
	return d
}

// RenderTests lists the exams of the window (--tests); upcomingOnly hides
// past ones.
func RenderTests(payload *pyjson.Object, color bool, today pydate.Date, now pydate.DateTime, upcomingOnly bool) string {
	st := NewStyle(color, "en")
	section := payload.GetObj("exams")
	if section.Has("error") {
		return st.Red("exams: " + pyjson.Str(section.Get("error")))
	}
	win := payload.GetObj("meta").GetObj("window")
	start, end := isoOr(win.Get("start"), today), isoOr(win.Get("end"), today)
	if upcomingOnly {
		start = pydate.MaxDate(start, today)
	}
	var items []*pyjson.Object
	for _, ev := range section.GetList("exams") {
		e := pyjson.AsObject(ev)
		if pyjson.Truthy(e.Get("date")) && pyjson.OrStr(e.Get("date")) >= start.ISO() {
			items = append(items, e)
		}
	}
	slices.SortStableFunc(items, func(a, b *pyjson.Object) int {
		if c := strings.Compare(pyjson.OrStr(a.Get("date")), pyjson.OrStr(b.Get("date"))); c != 0 {
			return c
		}
		return strings.Compare(pyjson.OrStr(a.Get("start_time")), pyjson.OrStr(b.Get("start_time")))
	})
	n := len(items)
	noun := "tests"
	if n == 1 {
		noun = "test"
	}
	var title string
	if !start.Before(today) {
		title = fmt.Sprintf("Upcoming tests · %d %s in the next %d days", n, noun, end.Sub(today))
	} else {
		title = fmt.Sprintf("Tests · %d %s from %s to %s", n, noun, start.Strftime("%d.%m.%Y"), end.Strftime("%d.%m.%Y"))
	}
	header := st.Bold(title)
	if meta := payload.GetObj("meta"); pyjson.Truthy(meta.Get("cached_at")) {
		header += "  " + st.Yellow("("+CacheAge(pyjson.OrStr(meta.Get("cached_at")), now, "en")+")")
	}
	lines := []string{header}
	if len(items) == 0 {
		return strings.Join(append(lines, "", st.Dim("No tests in this window.")), "\n")
	}
	rows := make([][5]string, n)
	var widths [5]int
	for i, e := range items {
		when := FmtDay(pyjson.OrStr(e.Get("date")), "en")
		if pyjson.Truthy(e.Get("start_time")) {
			when += " " + pyjson.OrStr(e.Get("start_time"))
			if pyjson.Truthy(e.Get("end_time")) {
				when += "–" + pyjson.OrStr(e.Get("end_time"))
			}
		}
		rows[i] = [5]string{when, Shorts(e.GetList("subjects")),
			pyjson.OrStr(pyjson.Or(e.Get("name"), e.Get("type"))),
			Shorts(e.GetList("teachers")), Shorts(e.GetList("rooms"))}
		for k := range widths {
			widths[k] = max(widths[k], pytext.Len(rows[i][k]))
		}
	}
	lines = append(lines, "")
	for i, e := range items {
		day, _ := pydate.FromISO(pyjson.OrStr(e.Get("date")))
		var c [5]string
		for k := range c {
			c[k] = pytext.Ljust(rows[i][k], widths[k])
		}
		line := c[0] + "  " + st.Role("exam", c[1]) + "  " + c[2] + "  " + c[3] + "  " + st.Cyan(c[4]) + "  " +
			RelativeDay(day, today)
		if pyjson.Truthy(e.Get("grade")) {
			line += "  " + st.Bold("grade: "+pyjson.Str(e.Get("grade")))
		}
		if day.Before(today) {
			line = st.Dim(Plain(line))
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// RenderHomework lists all homework of the window (--homework): open by
// due date (overdue in red), then completed ones dimmed with a ✓.
func RenderHomework(payload *pyjson.Object, color bool, today pydate.Date, now pydate.DateTime, width int) string {
	st := NewStyle(color, "en")
	section := payload.GetObj("homework")
	if section.Has("error") {
		return st.Red("homework: " + pyjson.Str(section.Get("error")))
	}
	var items []*pyjson.Object
	for _, h := range section.GetList("items") {
		items = append(items, pyjson.AsObject(h))
	}
	slices.SortStableFunc(items, func(a, b *pyjson.Object) int {
		ca, cb := pyjson.Truthy(a.Get("completed")), pyjson.Truthy(b.Get("completed"))
		if ca != cb {
			if !ca {
				return -1
			}
			return 1
		}
		return strings.Compare(pyjson.OrStr(pyjson.Or(a.Get("due_date"), a.Get("date"))),
			pyjson.OrStr(pyjson.Or(b.Get("due_date"), b.Get("date"))))
	})
	open, overdue := 0, 0
	for _, h := range items {
		if !pyjson.Truthy(h.Get("completed")) {
			open++
			if pyjson.OrStr(pyjson.Or(h.Get("due_date"), "9")) < today.ISO() {
				overdue++
			}
		}
	}
	header := st.Bold(fmt.Sprintf("Homework · %d open · %d overdue · %d done", open, overdue, len(items)-open))
	if meta := payload.GetObj("meta"); pyjson.Truthy(meta.Get("cached_at")) {
		header += "  " + st.Yellow("("+CacheAge(pyjson.OrStr(meta.Get("cached_at")), now, "en")+")")
	}
	lines := []string{header}
	if len(items) == 0 {
		return strings.Join(append(lines, "", st.Dim("No homework in this window.")), "\n")
	}
	subjW := 0
	for _, h := range items {
		subjW = max(subjW, pytext.Len(Shorts(h.GetList("subjects"))))
	}
	indent := "    "
	for _, h := range items {
		due := pyjson.OrStr(h.Get("due_date"))
		subject := Shorts(h.GetList("subjects"))
		teacher := Shorts(h.GetList("teachers"))
		status := "due"
		switch {
		case pyjson.Truthy(h.Get("completed")):
			status = "✓"
		case due != "" && due < today.ISO():
			status = "overdue"
		}
		when := "?"
		if due != "" {
			when = FmtDay(due, "en")
		}
		rel := ""
		if due != "" && status != "✓" {
			if d, err := pydate.FromISO(due); err == nil {
				rel = RelativeDay(d, today)
			}
		}
		row := pytext.Ljust(status, 8) + " " + when + "  " + pytext.Ljust(subject, subjW) + "  " + teacher
		if rel != "" {
			row += "  " + rel
		}
		row = pytext.RStrip(row)
		var body []string
		paras := pytext.Splitlines(pyjson.OrStr(h.Get("text")))
		if len(paras) == 0 {
			paras = []string{""}
		}
		for _, para := range paras {
			wrapped := pytext.Wrap(para, max(width-pytext.Len(indent), 20))
			if len(wrapped) == 0 && para != "" {
				wrapped = []string{""}
			}
			body = append(body, wrapped...)
		}
		var kept []string
		for _, b := range body {
			if pytext.Strip(b) != "" {
				kept = append(kept, indent+b)
			}
		}
		body = kept
		if pyjson.Truthy(h.Get("remark")) {
			body = append(body, indent+"Note: "+pytext.JoinWords(pyjson.OrStr(h.Get("remark"))))
		}
		if att := h.GetList("attachments"); len(att) > 0 {
			s := "s"
			if len(att) == 1 {
				s = ""
			}
			body = append(body, fmt.Sprintf("%s📎 %d attachment%s", indent, len(att), s))
		}
		lines = append(lines, "")
		switch status {
		case "✓":
			for _, b := range append([]string{row}, body...) {
				lines = append(lines, st.Dim(Plain(b)))
			}
		case "overdue":
			lines = append(append(lines, st.Red(row)), body...)
		default:
			lines = append(append(lines, st.Bold(row)), body...)
		}
	}
	return strings.Join(lines, "\n")
}
