// Package summary is summary.py: the payload rendered as terminal views
// (day view, --oneline, --table, --legend, --tests, --homework).
package summary

import (
	"math"
	"regexp"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

// Weekdays are the English weekday abbreviations (Monday first).
var Weekdays = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

var weekdaysByLang = map[string][]string{"de": {"Mo", "Di", "Mi", "Do", "Fr", "Sa", "So"}}

var texts = map[string]map[string]string{"de": {
	"cancelled":                  "entfällt",
	"removed":                    "ausgetragen",
	"no teacher":                 "kein Lehrer",
	"changed":                    "geändert",
	"substitution":               "Supplierung",
	"extra":                      "zusätzlich",
	"exam":                       "Prüfung",
	"event":                      "Veranstaltung",
	" (for {name})":              " (statt {name})",
	"No lessons in this window.": "Keine Stunden in diesem Zeitraum.",
	"──── now {now} · next in {left} ────": "──── jetzt {now} · nächste in {left} ────",
	"now · {left} left":   "jetzt · noch {left}",
	"cached, just now":    "zwischengespeichert, gerade eben",
	"cached, {age} old":   "zwischengespeichert, {age} alt",
	"Exams":               "Prüfungen",
	"Homework":            "Hausübungen",
	"due {day}":           "fällig {day}",
	"{n} absence":         "{n} Abwesenheit",
	"{n} absences":        "{n} Abwesenheiten",
	" ({n} not excused)":  " ({n} nicht entschuldigt)",
	"{n} unread message":  "{n} ungelesene Nachricht",
	"{n} unread messages": "{n} ungelesene Nachrichten",
	"Time":                "Zeit",
	"▶ now {now} · {names} · {left} left":              "▶ jetzt {now} · {names} · noch {left}",
	"now {now} · next: {names} at {first} (in {left})": "jetzt {now} · als Nächstes: {names} um {first} (in {left})",
	"Legend":                "Legende",
	"regular":               "normal",
	"substitute":            "Vertretung",
	"new room":              "neuer Raum",
	"now":                   "jetzt",
	"absent":                "abwesend",
	" the running lesson, ": " die laufende Stunde, ",
	"dimmed":                "abgedunkelt",
	" = already over":       " = schon vorbei",
	" in --table: a lesson you were absent from": " in --table: eine Stunde, in der du gefehlt hast",
}}

// Tr is tr(text, lang, **values): the translation of text (English if
// there is none) with {placeholders} filled in from kv (name, value, …).
func Tr(text, lang string, kv ...string) string {
	out := text
	if m, ok := texts[lang]; ok {
		if t, ok := m[text]; ok {
			out = t
		}
	}
	if len(kv) == 0 {
		return out
	}
	pairs := make([]string, 0, len(kv))
	for i := 0; i+1 < len(kv); i += 2 {
		pairs = append(pairs, "{"+kv[i]+"}", kv[i+1])
	}
	return strings.NewReplacer(pairs...).Replace(out)
}

var statusLabels = map[string]string{"CHANGED": "changed", "SUBSTITUTION": "substitution",
	"CANCEL": "cancelled", "CANCELLED": "cancelled", "ADDITIONAL": "extra", "EXAM": "exam"}

// RoleStyles maps a status to its ANSI SGR codes.
var RoleStyles = map[string]string{
	"cancelled": "31;9", "removed": "2;9", "changed": "32", "substitution": "32", "extra": "32",
	"no teacher": "33", "exam": "1;35", "event": "1;34", "added": "1;32", "gone": "31;9",
	"absent": "2",
}

// Style is _Style: ANSI styling (when enabled) and the view language.
type Style struct {
	Enabled bool
	Lang    string
}

// NewStyle returns a style; lang "" means English.
func NewStyle(enabled bool, lang string) Style {
	if lang == "" {
		lang = "en"
	}
	return Style{enabled, lang}
}

// T translates a view text into the style's language.
func (s Style) T(text string, kv ...string) string { return Tr(text, s.Lang, kv...) }

func (s Style) wrap(code, t string) string {
	if s.Enabled && t != "" {
		return "\x1b[" + code + "m" + t + "\x1b[0m"
	}
	return t
}

// Bold and friends wrap t in the respective ANSI style.
func (s Style) Bold(t string) string    { return s.wrap("1", t) }
func (s Style) Dim(t string) string     { return s.wrap("2", t) }
func (s Style) Red(t string) string     { return s.wrap("31", t) }
func (s Style) Yellow(t string) string  { return s.wrap("33", t) }
func (s Style) Magenta(t string) string { return s.wrap("35", t) }
func (s Style) Blue(t string) string    { return s.wrap("34", t) }
func (s Style) Cyan(t string) string    { return s.wrap("36", t) }
func (s Style) Strike(t string) string  { return s.wrap("9", t) }
func (s Style) Green(t string) string   { return s.wrap("32", t) }

// Role styles t for a status from RoleStyles (unknown: unchanged).
func (s Style) Role(name, t string) string {
	if code, ok := RoleStyles[name]; ok {
		return s.wrap(code, t)
	}
	return t
}

// ResolveColor maps --color to the color argument: true, false, or nil (auto).
func ResolveColor(mode string) *bool {
	switch mode {
	case "always":
		t := true
		return &t
	case "never":
		f := false
		return &f
	}
	return nil
}

// Plain strips ANSI codes.
func Plain(text string) string { return ansi.ReplaceAllString(text, "") }

// FmtDay is "Mon 05.10." for an ISO date (the input as is if it isn't one).
func FmtDay(iso, lang string) string {
	d, err := pydate.FromISO(iso)
	if err != nil {
		return iso
	}
	names, ok := weekdaysByLang[lang]
	if !ok {
		names = Weekdays
	}
	return names[d.Weekday()] + " " + d.Strftime("%d.%m.")
}

// Shorts joins the short names of elements ("?" for missing ones).
func Shorts(items []pyjson.Value) string {
	parts := make([]string, len(items))
	for i, x := range items {
		parts[i] = pyjson.OrStr(pyjson.Or(pyjson.AsObject(x).Get("short"), "?"))
	}
	return strings.Join(parts, ", ")
}

func elements(items []pyjson.Value, st Style, base func(string) string) (string, string) {
	var plain, styled []string
	for _, x := range items {
		t := pyjson.AsObject(x)
		name := pyjson.OrStr(pyjson.Or(t.Get("short"), "?"))
		switch {
		case pyjson.Equal(t.Get("status"), "REMOVED"):
			if st.Enabled {
				plain = append(plain, name)
				styled = append(styled, st.Role("gone", name))
			} else {
				plain = append(plain, "~"+name+"~")
				styled = append(styled, "~"+name+"~")
			}
		case pyjson.Truthy(t.Get("replaces")) || pyjson.Equal(t.Get("status"), "ADDED"):
			note := ""
			if pyjson.Truthy(t.Get("replaces")) {
				note = st.T(" (for {name})", "name", pyjson.Str(t.Get("replaces")))
			}
			plain = append(plain, name+note)
			styled = append(styled, st.Role("added", name)+st.Dim(note))
		default:
			plain = append(plain, name)
			if base != nil {
				styled = append(styled, base(name))
			} else {
				styled = append(styled, name)
			}
		}
	}
	return strings.Join(plain, ", "), strings.Join(styled, ", ")
}

// Teachers returns the teachers as (plain, styled).
func Teachers(items []pyjson.Value, st Style) (string, string) { return elements(items, st, nil) }

// Rooms returns the rooms as (plain, styled), regular rooms in cyan.
func Rooms(items []pyjson.Value, st Style) (string, string) { return elements(items, st, st.Cyan) }

func labelTag(label string, st Style) string {
	switch label {
	case "cancelled":
		return st.Red(st.T(label))
	case "removed":
		return st.Dim(st.T(label))
	case "":
		return ""
	}
	return st.Role(label, st.T(label))
}

func isTinted(label string) bool {
	switch label {
	case "changed", "substitution", "extra", "no teacher", "exam":
		return true
	}
	return false
}

func pad(styled, plain string, width int) string {
	return styled + strings.Repeat(" ", max(width-pytext.Len(plain), 0))
}

// FmtMinutes is 5 -> "5 min", 65 -> "1 h 5 min", 120 -> "2 h".
func FmtMinutes(minutes int) string {
	minutes = max(minutes, 0)
	h, m := minutes/60, minutes%60
	if h == 0 {
		return pyjson.Str(int64(m)) + " min"
	}
	if m != 0 {
		return pyjson.Str(int64(h)) + " h " + pyjson.Str(int64(m)) + " min"
	}
	return pyjson.Str(int64(h)) + " h"
}

// MinutesBetween is the minutes from "HH:MM" to "HH:MM".
func MinutesBetween(from, to string) int {
	parse := func(hm string) int {
		h, m, _ := strings.Cut(hm, ":")
		hh, _ := pytext.ParseInt(h)
		mm, _ := pytext.ParseInt(m)
		return int(hh*60 + mm)
	}
	return parse(to) - parse(from)
}

// CacheAge is "cached, 14 min old" for data answered from the cache.
func CacheAge(cachedAt string, now pydate.DateTime, lang string) string {
	t, err := pydate.DateTimeFromISO(cachedAt)
	minutes := 0
	if err == nil {
		minutes = int(math.Floor(now.Sub(t) / 60))
	}
	if minutes < 1 {
		return Tr("cached, just now", lang)
	}
	return Tr("cached, {age} old", lang, "age", FmtMinutes(minutes))
}

// RelativeDay is "today", "tomorrow", "in 17 days", "yesterday", "3 days ago".
func RelativeDay(day, today pydate.Date) string {
	diff := day.Sub(today)
	switch {
	case diff == 0:
		return "today"
	case diff == 1:
		return "tomorrow"
	case diff == -1:
		return "yesterday"
	case diff > 0:
		return "in " + pyjson.Str(int64(diff)) + " days"
	}
	return pyjson.Str(int64(-diff)) + " days ago"
}
