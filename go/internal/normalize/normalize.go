// Package normalize is normalize.py: raw WebUntis JSON responses turned
// into clean, flat structures (insertion order matters: it is the order
// of the JSON output).
package normalize

import (
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

type obj = *pyjson.Object
type val = pyjson.Value

// UntisDate is _untis_date: 20260602 -> "2026-06-02", ISO strings pass
// through; None/""/0 give nil.
func UntisDate(v val) val {
	if v == nil || v == "" || (pyjson.IsNumber(v) && pyjson.ToFloat(v) == 0) {
		return nil
	}
	s := pyjson.Str(v)
	if pytext.Len(s) == 8 && pytext.IsDigit(s) {
		r := []rune(s)
		return string(r[:4]) + "-" + string(r[4:6]) + "-" + string(r[6:])
	}
	return s
}

// UntisTime is _untis_time: 750 / "0750" -> "07:50", "HH:MM" passes
// through; None/"" give nil.
func UntisTime(v val) val {
	if v == nil || v == "" {
		return nil
	}
	s := pyjson.Str(v)
	if pytext.IsDigit(s) && pytext.Len(s) <= 4 {
		s = strings.Repeat("0", 4-pytext.Len(s)) + s
		r := []rune(s)
		return string(r[:2]) + ":" + string(r[2:])
	}
	return s
}

// EpochMS is _epoch_ms: milliseconds since the epoch as a local
// "YYYY-MM-DDTHH:MM:SS", nil unless a positive number.
func EpochMS(v val) val {
	if !pyjson.IsNumber(v) || pyjson.ToFloat(v) <= 0 {
		return nil
	}
	return pydate.FromTimestamp(pyjson.ToFloat(v) / 1000).ISOSeconds()
}

func rpcElements(items val) []val {
	out := []val{}
	for _, x := range pyjson.AsList(items) {
		o := pyjson.AsObject(x)
		out = append(out, pyjson.Obj("short", o.Get("name"),
			"long", pyjson.Or(o.Get("longname"), o.Get("displayname"))))
	}
	return out
}

// names is _names: ["M", "E"] -> [{"short": "M", "long": None}, ...];
// a string is iterated character by character like in Python.
func names(items val) []val {
	var list []val
	switch x := items.(type) {
	case []val:
		list = x
	case string:
		for _, r := range x {
			list = append(list, string(r))
		}
	}
	out := []val{}
	for _, x := range list {
		if pyjson.Truthy(x) {
			out = append(out, pyjson.Obj("short", x, "long", nil))
		}
	}
	return out
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// TimetableLesson flattens a JSON-RPC getTimetable element.
func TimetableLesson(l obj) obj {
	activity := pyjson.OrStr(pyjson.Or(l.Get("actType"), pyjson.Or(l.Get("activityType"), "")))
	code := pyjson.Or(l.Get("code"), "")
	return pyjson.Obj(
		"id", l.Get("id"),
		"date", UntisDate(l.Get("date")),
		"start_time", UntisTime(l.Get("startTime")),
		"end_time", UntisTime(l.Get("endTime")),
		"type", activity,
		"code", code,
		"is_exam", containsAny(activity, "Klausur", "Prüfung", "Exam") || pyjson.Equal(l.Get("lstype"), "ex"),
		"is_substitution", pyjson.Equal(code, "irregular") || containsAny(activity, "Vertretung", "Substitution"),
		"is_cancelled", pyjson.Equal(code, "cancelled") || containsAny(activity, "Entfall", "Cancel"),
		"subjects", rpcElements(l.Get("su")),
		"teachers", rpcElements(l.Get("te")),
		"classes", rpcElements(l.Get("kl")),
		"rooms", rpcElements(l.Get("ro")),
		"info", pyjson.Or(l.Get("info"), ""),
		"text", pyjson.Or(l.Get("lstext"), pyjson.Or(l.Get("lsw"), "")),
		"substitution_text", pyjson.Or(l.Get("substText"), ""),
		"raw", l,
	)
}

// Exam flattens an entry of /WebUntis/api/exams.
func Exam(e obj) obj {
	var subjects, teachers, classes, rooms []val
	if s, ok := e.Get("subject").(string); ok {
		subjects = names([]val{s})
	} else {
		subjects = rpcElements(e.Get("su"))
	}
	pick := func(key, rpcKey string) []val {
		if e.Has(key) {
			return names(e.Get(key))
		}
		return rpcElements(e.Get(rpcKey))
	}
	teachers = pick("teachers", "te")
	classes = pick("studentClass", "kl")
	rooms = pick("rooms", "ro")
	return pyjson.Obj(
		"id", e.Get("id"),
		"date", UntisDate(pyjson.Or(e.Get("examDate"), e.Get("date"))),
		"start_time", UntisTime(e.Get("startTime")),
		"end_time", UntisTime(e.Get("endTime")),
		"name", e.Get("name"),
		"type", e.Get("examType"),
		"text", pyjson.Or(e.Get("text"), ""),
		"grade", pyjson.Or(e.Get("grade"), ""),
		"subjects", subjects,
		"teachers", teachers,
		"classes", classes,
		"rooms", rooms,
		"raw", e,
	)
}

// Homework flattens a homework item (already joined with lesson/teacher).
func Homework(hw obj) obj {
	lesson := hw.GetObj("lesson")
	teacher := hw.GetObj("teacher")
	return pyjson.Obj(
		"id", hw.Get("id"),
		"date", UntisDate(hw.Get("date")),
		"due_date", UntisDate(hw.Get("dueDate")),
		"text", pytext.Strip(pyjson.OrStr(hw.Get("text"))),
		"remark", pytext.Strip(pyjson.OrStr(hw.Get("remark"))),
		"completed", pyjson.Truthy(hw.Get("completed")),
		"lesson_type", lesson.Get("lessonType"),
		"subjects", names([]val{lesson.Get("subject")}),
		"teachers", names([]val{teacher.Get("name")}),
		"attachments", pyjson.Or(hw.Get("attachments"), []val{}),
		"raw", hw,
	)
}

// Absence flattens an entry of /WebUntis/api/classreg/absences/students.
func Absence(a obj) obj {
	excuse := a.GetObj("excuse")
	status := pyjson.Or(a.Get("excuseStatus"), excuse.Get("excuseStatus"))
	if !pyjson.Truthy(status) {
		status = nil
	}
	return pyjson.Obj(
		"id", a.Get("id"),
		"start_date", UntisDate(a.Get("startDate")),
		"end_date", UntisDate(a.Get("endDate")),
		"start_time", UntisTime(a.Get("startTime")),
		"end_time", UntisTime(a.Get("endTime")),
		"reason", pyjson.Or(a.Get("reason"), ""),
		"text", pyjson.Or(a.Get("text"), ""),
		"is_excused", pyjson.Truthy(a.Get("isExcused")),
		"excuse_status", status,
		"excuse_text", pyjson.Or(excuse.Get("text"), ""),
		"created_by", a.Get("createdUser"),
		"created_at", EpochMS(a.Get("createDate")),
		"raw", a,
	)
}

// Message flattens an entry of REST v1 /messages -> incomingMessages.
func Message(m obj) obj {
	sender := pyjson.Or(m.Get("sender"), pyjson.NewObject())
	if s, ok := sender.(*pyjson.Object); ok {
		sender = pyjson.Or(s.Get("displayName"), s.Get("name"))
	}
	read, ok := m.Lookup("isMessageRead")
	if !ok {
		read = m.Get("read")
	}
	return pyjson.Obj(
		"id", m.Get("id"),
		"subject", m.Get("subject"),
		"preview", pyjson.Or(m.Get("contentPreview"), m.Get("preview")),
		"from", sender,
		"date", pyjson.Or(m.Get("sentDateTime"), m.Get("date")),
		"read", pyjson.Truthy(read),
		"has_attachments", pyjson.Truthy(m.Get("hasAttachments")),
		"raw", m,
	)
}

var gridTypeKeys = map[string]string{"SUBJECT": "subjects", "TEACHER": "teachers",
	"CLASS": "classes", "ROOM": "rooms"}
var gridKeyOrder = []string{"subjects", "teachers", "classes", "rooms"}

// TimetableGrid converts REST v1 timetable/entries into a per-day
// structure. ownClasses (short names of the user's classes, hasOwn
// false for None) tells "your class was removed" apart from "another
// class was removed".
func TimetableGrid(grid obj, ownClasses []string, hasOwn bool) obj {
	days := []val{}
	for _, dv := range grid.GetList("days") {
		day := pyjson.AsObject(dv)
		entries := []val{}
		for _, ev := range day.GetList("gridEntries") {
			e := pyjson.AsObject(ev)
			duration := e.GetObj("duration")
			status := e.Get("status")
			el := collectElements(e)
			out := pyjson.Obj(
				"start", pyjson.Or(duration.Get("start"), ""),
				"end", pyjson.Or(duration.Get("end"), ""),
				"status", status,
				"is_cancelled", pyjson.Equal(status, "CANCEL") || pyjson.Equal(status, "CANCELLED"),
				"is_exam", pyjson.Equal(status, "EXAM") || pyjson.Equal(e.Get("type"), "EXAM"),
				"is_substitution", pyjson.Equal(status, "SUBSTITUTION") || pyjson.Equal(status, "CHANGED"),
				"type", pyjson.Or(e.Get("type"), ""),
				"lesson_text", pyjson.Or(e.Get("lessonText"), ""),
				"substitution_text", pyjson.Or(e.Get("substitutionText"), ""),
				"info", pyjson.Or(e.Get("lessonInfo"), ""),
				"notes", pyjson.Or(e.Get("notesAll"), ""),
				"is_event", pyjson.Equal(e.Get("type"), "EVENT"),
				"is_removed", ownClassRemoved(el["classes"], ownClasses, hasOwn),
				"no_teacher", noTeacherLeft(el["teachers"]),
			)
			for _, k := range gridKeyOrder {
				out.Set(k, el[k])
			}
			out.Set("raw", e)
			entries = append(entries, out)
		}
		days = append(days, pyjson.Obj("date", day.Get("date"), "status", day.Get("status"),
			"entries", entries))
	}
	return pyjson.Obj("days", days, "raw", grid)
}

func ownClassRemoved(classes []val, own []string, hasOwn bool) bool {
	var removed []val
	for _, c := range classes {
		o := pyjson.AsObject(c)
		if pyjson.Equal(o.Get("status"), "REMOVED") {
			removed = append(removed, o.Get("short"))
		}
	}
	if len(removed) == 0 {
		return false
	}
	if hasOwn && len(own) > 0 {
		for _, r := range removed {
			if s, ok := r.(string); ok && slices.Contains(own, s) {
				return true
			}
		}
		return false
	}
	for _, c := range classes {
		if !pyjson.Equal(pyjson.AsObject(c).Get("status"), "REMOVED") {
			return false
		}
	}
	return true
}

func noTeacherLeft(teachers []val) bool {
	if len(teachers) == 0 {
		return false
	}
	for _, t := range teachers {
		if !pyjson.Equal(pyjson.AsObject(t).Get("status"), "REMOVED") {
			return false
		}
	}
	return true
}

func collectElements(e obj) map[string][]val {
	out := map[string][]val{}
	for _, k := range gridKeyOrder {
		out[k] = []val{}
	}
	for i := 1; ; i++ {
		key := "position" + pyjson.Str(int64(i))
		if !e.Has(key) {
			break
		}
		for _, itv := range e.GetList(key) {
			it := pyjson.AsObject(itv)
			removed := pyjson.AsObject(it.Get("removed"))
			if !pyjson.Truthy(removed) {
				removed = pyjson.NewObject()
			}
			cur := removed
			if c := pyjson.AsObject(it.Get("current")); pyjson.Truthy(c) {
				cur = c
			}
			k, ok := gridTypeKeys[pyjson.OrStr(cur.Get("type"))]
			if !ok {
				continue
			}
			item := pyjson.Obj("short", cur.Get("shortName"),
				"long", pyjson.Or(cur.Get("longName"), cur.Get("displayName")))
			if st := cur.Get("status"); pyjson.Truthy(st) && !pyjson.Equal(st, "REGULAR") {
				item.Set("status", st)
			}
			if pyjson.Truthy(removed) && cur != removed {
				item.Set("replaces", removed.Get("shortName"))
				if pyjson.Truthy(removed.Get("longName")) {
					item.Set("replaces_long", removed.Get("longName"))
				}
			}
			out[k] = append(out[k], item)
		}
	}
	return out
}
