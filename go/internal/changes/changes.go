// Package changes is changes.py: what changed since the last --changes
// run, and desktop notifications.
package changes

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/privacy"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/summary"
)

// SnapshotVersion is the version of the snapshot file format.
const SnapshotVersion = 1

var plain = summary.NewStyle(false, "en")

func subjectOrTitle(r *summary.Row) string {
	if r.Subject != "" {
		return r.Subject
	}
	return r.Title
}

// Snapshot is the comparable state of a payload.
func Snapshot(payload *pyjson.Object, account string, now pydate.DateTime) *pyjson.Object {
	lessons := pyjson.NewObject()
	for _, d := range summary.DaysRows(payload.GetObj("timetable")) {
		day := pyjson.Str(d.Date)
		for _, r := range d.Rows {
			status := summary.Label(r)
			if status == "" {
				status = "regular"
			}
			t, _ := summary.Teachers(r.Teachers, plain)
			rm, _ := summary.Rooms(r.Rooms, plain)
			lessons.Set(day+"|"+r.Start+"|"+r.End+"|"+subjectOrTitle(r),
				pyjson.Obj("status", status, "teachers", t, "rooms", rm))
		}
	}
	exams := pyjson.NewObject()
	for _, ev := range payload.GetObj("exams").GetList("exams") {
		e := pyjson.AsObject(ev)
		subj := summary.Shorts(e.GetList("subjects"))
		name := pyjson.OrStr(e.Get("name"))
		exams.Set(pyjson.Str(e.Get("date"))+"|"+subj+"|"+name, pyjson.Obj("date", e.Get("date"),
			"subject", subj, "name", name, "start", pyjson.OrStr(e.Get("start_time"))))
	}
	homework := pyjson.NewObject()
	for _, hv := range payload.GetObj("homework").GetList("items") {
		h := pyjson.AsObject(hv)
		subj := summary.Shorts(h.GetList("subjects"))
		sum := sha1.Sum([]byte(pyjson.OrStr(h.Get("text"))))
		digest := hex.EncodeToString(sum[:])[:10]
		homework.Set(pyjson.Str(h.Get("due_date"))+"|"+subj+"|"+digest, pyjson.Obj("due", h.Get("due_date"),
			"subject", subj, "text", pytext.JoinWords(pyjson.OrStr(h.Get("text")))))
	}
	w := payload.GetObj("meta").GetObj("window")
	return pyjson.Obj("version", int64(SnapshotVersion), "saved_at", now.ISOSeconds(), "account", account,
		"window", pyjson.Obj("start", w.Get("start"), "end", w.Get("end")),
		"lessons", lessons, "exams", exams, "homework", homework)
}

// Load reads a snapshot (nil if missing, unreadable or another version).
func Load(path string) *pyjson.Object {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		return nil
	}
	o, ok := v.(*pyjson.Object)
	if !ok || !pyjson.Equal(o.Get("version"), int64(SnapshotVersion)) {
		return nil
	}
	return o
}

// Save writes a snapshot (mode 600).
func Save(path string, snap *pyjson.Object) error {
	return privacy.WritePrivateText(path, pyjson.Dumps(snap, pyjson.Default))
}

// Change is one detected change.
type Change struct{ Date, Time, Subject, Text string }

// Value is the change as a dict.
func (c Change) Value() *pyjson.Object {
	return pyjson.Obj("date", c.Date, "time", c.Time, "subject", c.Subject, "text", c.Text)
}

func keysOf(o *pyjson.Object) []string { return o.Keys() }

func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, k := range b {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func minus(a, b []string) []string {
	var out []string
	for _, k := range a {
		if !slices.Contains(b, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func or9(v pyjson.Value) string { return pyjson.OrStr(pyjson.Or(v, "9")) }

// Diff returns the changes from old to new, sorted by date. Only days in
// both windows are compared.
func Diff(old, new *pyjson.Object) []Change {
	ow, nw := old.GetObj("window"), new.GetObj("window")
	lo := max(pyjson.OrStr(ow.Get("start")), pyjson.OrStr(nw.Get("start")))
	hi := min(or9(ow.Get("end")), or9(nw.Get("end")))
	inside := func(day string) bool { return lo <= day && day <= hi }
	var out []Change
	ol, nl := old.GetObj("lessons"), new.GetObj("lessons")
	for _, key := range union(keysOf(ol), keysOf(nl)) {
		parts := strings.SplitN(key, "|", 4)
		for len(parts) < 4 {
			parts = append(parts, "")
		}
		if !inside(parts[0]) {
			continue
		}
		add := func(text string) { out = append(out, Change{parts[0], parts[1], parts[3], text}) }
		a, b := ol.GetObj(key), nl.GetObj(key)
		switch {
		case !ol.Has(key):
			text := "new lesson"
			if s := pyjson.Str(b.Get("status")); s != "regular" {
				text += " (" + s + ")"
			}
			add(text)
		case !nl.Has(key):
			add("no longer in the timetable")
		default:
			var p []string
			if !pyjson.Equal(a.Get("status"), b.Get("status")) {
				if pyjson.Equal(b.Get("status"), "regular") {
					p = append(p, "back to normal")
				} else {
					p = append(p, pyjson.Str(b.Get("status")))
				}
			}
			dash := func(v pyjson.Value) string { return pyjson.OrStr(pyjson.Or(v, "-")) }
			if !pyjson.Equal(a.Get("teachers"), b.Get("teachers")) {
				p = append(p, "teacher "+dash(a.Get("teachers"))+" → "+dash(b.Get("teachers")))
			}
			if !pyjson.Equal(a.Get("rooms"), b.Get("rooms")) {
				p = append(p, "room "+dash(a.Get("rooms"))+" → "+dash(b.Get("rooms")))
			}
			if len(p) > 0 {
				add(strings.Join(p, ", "))
			}
		}
	}
	oe, ne := old.GetObj("exams"), new.GetObj("exams")
	examChange := func(src *pyjson.Object, keys []string, prefix string) {
		for _, key := range keys {
			e := src.GetObj(key)
			date := pyjson.OrStr(e.Get("date"))
			if inside(date) {
				out = append(out, Change{date, pyjson.OrStr(e.Get("start")), pyjson.OrStr(e.Get("subject")),
					strings.TrimRight(prefix+pyjson.OrStr(e.Get("name")), ": ")})
			}
		}
	}
	examChange(ne, minus(keysOf(ne), keysOf(oe)), "new exam: ")
	examChange(oe, minus(keysOf(oe), keysOf(ne)), "exam removed: ")
	oh, nh := old.GetObj("homework"), new.GetObj("homework")
	for _, key := range minus(keysOf(nh), keysOf(oh)) {
		h := nh.GetObj(key)
		out = append(out, Change{pyjson.OrStr(h.Get("due")), "", pyjson.OrStr(h.Get("subject")),
			"new homework: " + pytext.Head(pyjson.OrStr(h.Get("text")), 60)})
	}
	slices.SortStableFunc(out, func(a, b Change) int {
		if c := strings.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		if c := strings.Compare(a.Time, b.Time); c != 0 {
			return c
		}
		return strings.Compare(a.Subject, b.Subject)
	})
	return out
}

// FormatChange is one line: "Tue 06.10. 08:45  ENG     back to normal".
func FormatChange(c Change) string {
	when := "?"
	if c.Date != "" {
		when = summary.FmtDay(c.Date, "en")
	}
	if c.Time != "" {
		when += " " + c.Time
	}
	return pytext.Ljust(when, 16) + "  " + pytext.Ljust(c.Subject, 6) + "  " + c.Text
}

// Notify sends one desktop notification per change (notify-send on
// Linux, osascript on macOS) and returns how many were sent. lookPath
// finds a program (exec.LookPath with the process PATH).
func Notify(changes []Change, title string, lookPath func(string) (string, error), log logx.Named) int {
	var cmd func(body string) []string
	if _, err := lookPath("osascript"); runtime.GOOS == "darwin" && err == nil {
		q := func(s string) string { return pyjson.Dumps(s, pyjson.DumpOptions{Indent: -1, EnsureASCII: true}) }
		cmd = func(body string) []string {
			return []string{"osascript", "-e", "display notification " + q(body) + " with title " + q(title)}
		}
	} else if _, err := lookPath("notify-send"); err == nil {
		cmd = func(body string) []string { return []string{"notify-send", "--app-name=untis", title, body} }
	} else {
		log.Warnf("No notify-send/osascript found; can't show desktop notifications")
		return 0
	}
	sent := 0
	for _, c := range changes {
		argv := cmd(FormatChange(c))
		path, err := lookPath(argv[0])
		if err != nil {
			log.Warnf("Notification failed: %s", err)
			continue
		}
		p := exec.Command(path, argv[1:]...)
		if err := p.Start(); err != nil {
			log.Warnf("Notification failed: %s", err)
			continue
		}
		done := make(chan error, 1)
		go func() { done <- p.Wait() }()
		select {
		case <-done:
			sent++
		case <-time.After(10 * time.Second):
			_ = p.Process.Kill()
			<-done
			log.Warnf("Notification failed: timed out")
		}
	}
	return sent
}
