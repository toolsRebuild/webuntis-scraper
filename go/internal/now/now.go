// Package now is now.py: the current and the next lesson (--now) as
// text, JSON or a Waybar module.
package now

import (
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/summary"
)

// State is now_state's result.
type State struct {
	Day     string
	Current []*summary.Row
	Next    []*summary.Row
}

// NowState returns the lessons running now and those with the next start
// time on day (only lessons that take place).
func NowState(tt *pyjson.Object, day pydate.Date, now pydate.DateTime) State {
	var rows []*summary.Row
	for _, r := range summary.DaysRows(tt).Get(day.ISO()) {
		if summary.TakesPlace(r) {
			rows = append(rows, r)
		}
	}
	isToday := day.Equal(now.Date())
	hm := "00:00"
	if isToday {
		hm = now.Strftime("%H:%M")
	}
	st := State{Day: day.ISO(), Current: []*summary.Row{}, Next: []*summary.Row{}}
	if isToday {
		for _, r := range rows {
			if r.Start <= hm && hm < r.End {
				st.Current = append(st.Current, r)
			}
		}
	}
	first, found := "", false
	for _, r := range rows {
		if r.Start > hm && (!found || r.Start < first) {
			first, found = r.Start, true
		}
	}
	for _, r := range rows {
		if r.Start > hm && r.Start == first {
			st.Next = append(st.Next, r)
		}
	}
	return st
}

func describe(rows []*summary.Row) *pyjson.Object {
	if len(rows) == 0 {
		return nil
	}
	st := summary.NewStyle(false, "en")
	var labels, subjects, teachers, rooms []string
	end := ""
	for i, x := range rows {
		if l := summary.Label(x); l != "" && !slices.Contains(labels, l) {
			labels = append(labels, l)
		}
		s := x.Subject
		if s == "" {
			s = x.Title
		}
		if s == "" {
			s = "?"
		}
		subjects = append(subjects, s)
		if len(x.Teachers) > 0 {
			p, _ := summary.Teachers(x.Teachers, st)
			teachers = append(teachers, p)
		}
		if len(x.Rooms) > 0 {
			p, _ := summary.Rooms(x.Rooms, st)
			rooms = append(rooms, p)
		}
		if i == 0 || x.End > end {
			end = x.End
		}
	}
	slices.Sort(labels)
	status := ""
	if len(labels) > 0 {
		status = labels[0]
	}
	return pyjson.Obj("subject", strings.Join(subjects, "/"), "teachers", strings.Join(teachers, "/"),
		"rooms", strings.Join(rooms, "/"), "start", rows[0].Start, "end", end, "status", status)
}

// NowData is the --format json answer: {"now": ..., "next": ...}.
func NowData(st State, now pydate.DateTime) *pyjson.Object {
	cur, nxt := describe(st.Current), describe(st.Next)
	hm := now.Strftime("%H:%M")
	if cur != nil {
		cur.Set("minutes_left", int64(summary.MinutesBetween(hm, cur.GetStr("end"))))
	}
	if nxt != nil {
		nxt.Set("date", st.Day)
		if st.Day == now.Date().ISO() {
			nxt.Set("starts_in", int64(summary.MinutesBetween(hm, nxt.GetStr("start"))))
		}
	}
	var curV, nxtV pyjson.Value
	if cur != nil {
		curV = cur
	}
	if nxt != nil {
		nxtV = nxt
	}
	return pyjson.Obj("now", curV, "next", nxtV)
}

func line(what string, d *pyjson.Object, tail string) string {
	var parts []string
	for _, p := range []string{pytext.Ljust(what, 4), d.GetStr("subject"), d.GetStr("teachers"), d.GetStr("rooms")} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	l := strings.Join(parts, "  ") + "   " + tail
	if s := d.GetStr("status"); s != "" {
		l += "   " + s
	}
	return l
}

func intOf(v pyjson.Value) int {
	if i, ok := v.(int64); ok {
		return int(i)
	}
	return 0
}

// FormatText is the two short lines: what's running now and what's next.
func FormatText(data *pyjson.Object, today pydate.Date, idleEmpty bool) string {
	cur, nxt := data.GetObj("now"), data.GetObj("next")
	var lines []string
	if cur != nil {
		lines = append(lines, line("now", cur, "until "+cur.GetStr("end")+" ("+
			summary.FmtMinutes(intOf(cur.Get("minutes_left")))+")"))
	}
	if nxt != nil && !(idleEmpty && cur == nil) {
		when := nxt.GetStr("start") + "–" + nxt.GetStr("end")
		if nxt.GetStr("date") != today.ISO() {
			when = summary.FmtDay(nxt.GetStr("date"), "en") + " " + when
		}
		lines = append(lines, line("next", nxt, when))
	}
	return strings.Join(lines, "\n")
}

// ShortMinutes is the compact duration for status bars: 12m, 1h05m.
func ShortMinutes(minutes int) string {
	minutes = max(minutes, 0)
	if minutes < 60 {
		return pyjson.Str(int64(minutes)) + "m"
	}
	m := pyjson.Str(int64(minutes % 60))
	if len(m) < 2 {
		m = "0" + m
	}
	return pyjson.Str(int64(minutes/60)) + "h" + m + "m"
}

// FormatWaybar is the Waybar custom-module JSON {"text", "tooltip", "class"}.
func FormatWaybar(data *pyjson.Object, today pydate.Date, idleEmpty bool) string {
	cur, nxt := data.GetObj("now"), data.GetObj("next")
	tooltip := FormatText(data, today, false)
	var text, css string
	switch {
	case cur != nil:
		text = pytext.Strip(cur.GetStr("subject")+" "+cur.GetStr("rooms")) + " · " +
			ShortMinutes(intOf(cur.Get("minutes_left")))
		css = cur.GetStr("status")
		if css == "" {
			css = "lesson"
		}
	case nxt != nil && !idleEmpty:
		day := ""
		if nxt.GetStr("date") != today.ISO() {
			day = strings.SplitN(summary.FmtDay(nxt.GetStr("date"), "en"), " ", 2)[0] + " "
		}
		text, css = "next: "+day+nxt.GetStr("start")+" "+nxt.GetStr("subject"), "idle"
	default:
		text, css = "", "idle"
	}
	css = strings.ReplaceAll(css, " ", "-")
	return pyjson.Dumps(pyjson.Obj("text", text, "tooltip", tooltip, "class", css), pyjson.Default)
}

// HasAnything reports whether there is a current or a next lesson.
func HasAnything(data *pyjson.Object) bool {
	return data.Get("now") != nil || data.Get("next") != nil
}

// TargetDay is the window start of the payload (today if missing or invalid).
func TargetDay(payload *pyjson.Object, today pydate.Date) pydate.Date {
	w := payload.GetObj("meta").GetObj("window")
	d, err := pydate.FromISO(pyjson.OrStr(pyjson.Or(w.Get("start"), today.ISO())))
	if err != nil {
		return today
	}
	return d
}

// Answer returns (output, data) for --now in the given format.
func Answer(payload *pyjson.Object, format string, today pydate.Date, now pydate.DateTime, idleEmpty bool) (string, *pyjson.Object) {
	tt := payload.GetObj("timetable")
	data := NowData(NowState(tt, TargetDay(payload, today), now), now)
	switch format {
	case "json":
		return pyjson.Dumps(data, pyjson.Default), data
	case "waybar":
		return FormatWaybar(data, today, idleEmpty), data
	}
	return FormatText(data, today, idleEmpty), data
}
