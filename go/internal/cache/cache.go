// Package cache is cache.py: views answered from the last fetched data
// (--offline / --max-age).
package cache

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/dates"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/exporter"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/privacy"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// Version is the version of the cache file format.
const Version = 1

// Modules are the payload sections a cache entry can answer.
var Modules = []string{"timetable", "exams", "homework", "absences", "messages", "holidays"}

// Miss means the cache can't answer the request.
type Miss struct{ Msg string }

func (e *Miss) Error() string { return e.Msg }

// PyClass names the Python exception.
func (e *Miss) PyClass() string { return "CacheMiss" }

var unitSeconds = map[string]float64{"s": 1, "m": 60, "h": 3600, "d": 86400, "": 60}

// ParseDuration parses "90s" / "10m" / "2h" / "1d" into seconds; a plain
// number means minutes. text nil is Python's None.
func ParseDuration(text *string) (int, error) {
	repr := "None"
	s := ""
	if text != nil {
		s, repr = *text, pyjson.StrRepr(*text)
	}
	bad := &config.ValueError{Msg: fmt.Sprintf("invalid duration %s (use e.g. 90s, 10m, 2h, 1d)", repr)}
	r := []rune(pytext.Strip(s))
	i := 0
	var num strings.Builder
	digits := func() bool {
		n := 0
		for i < len(r) {
			d, ok := pytext.DigitValue(r[i])
			if !ok {
				break
			}
			num.WriteByte(byte('0' + d))
			i++
			n++
		}
		return n > 0
	}
	if !digits() {
		return 0, bad
	}
	if i < len(r) && r[i] == '.' {
		num.WriteByte('.')
		i++
		if !digits() {
			return 0, bad
		}
	}
	for i < len(r) && pytext.IsSpace(r[i]) {
		i++
	}
	unit := ""
	if i < len(r) && strings.ContainsRune("smhdSMHD", r[i]) {
		unit = strings.ToLower(string(r[i]))
		i++
	}
	if i != len(r) {
		return 0, bad
	}
	f, err := strconv.ParseFloat(num.String(), 64)
	if err != nil {
		return 0, bad
	}
	return int(math.Trunc(f * unitSeconds[unit])), nil
}

// AccountKey identifies the account a cache entry belongs to.
func AccountKey(cfg *config.ScraperConfig) string {
	return cfg.Server + "/" + cfg.School + "/" + cfg.Username
}

// Save writes the payload (without raw) to the cache file.
func Save(path string, payload *pyjson.Object, cfg *config.ScraperConfig, now pydate.DateTime) error {
	entry := pyjson.Obj("version", int64(Version), "saved_at", now.ISOSeconds(), "account", AccountKey(cfg),
		"payload", exporter.StripRaw(payload))
	return privacy.WritePrivateText(path, pyjson.Dumps(entry, pyjson.Default))
}

// Load returns the cache entry, or nil if missing, unreadable or outdated.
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
	if !ok || !pyjson.Equal(o.Get("version"), int64(Version)) {
		return nil
	}
	return o
}

// AgeSeconds is how old the entry is.
func AgeSeconds(entry *pyjson.Object, now pydate.DateTime) (float64, error) {
	t, err := pydate.DateTimeFromISO(pyjson.OrStr(entry.Get("saved_at")))
	if err != nil {
		return 0, err
	}
	return now.Sub(t), nil
}

func isoOr(v pyjson.Value, today pydate.Date) (pydate.Date, error) {
	return pydate.FromISO(pyjson.OrStr(pyjson.Or(v, today.ISO())))
}

// OfflineWindow is the window a real run would use, worked out from the
// cached timetable instead of fetching (same rules as Scraper.run).
func OfflineWindow(cfg *config.ScraperConfig, payload *pyjson.Object, today pydate.Date, now pydate.DateTime) (pydate.Date, pydate.Date, string, error) {
	tt := payload.GetObj("timetable")
	w := payload.GetObj("meta").GetObj("window")
	lo, err := isoOr(w.Get("start"), today)
	if err != nil {
		return lo, lo, "", err
	}
	hi, err := isoOr(w.Get("end"), today)
	if err != nil {
		return lo, lo, "", err
	}
	if cfg.HasStart {
		end := cfg.StartDate
		if cfg.HasEnd {
			end = cfg.EndDate
		}
		return cfg.StartDate, end, "", nil
	}
	if cfg.UntilSchoolYearEnd {
		start := today
		if cfg.FromSchoolYearStart {
			start = lo
		}
		return start, pydate.MaxDate(hi, today), "", nil
	}
	if cfg.PickDay != "" {
		first := today
		if cfg.PickDay == "tomorrow" {
			first = today.AddDays(1)
		}
		var after *pydate.DateTime
		if cfg.PickDay == "next" {
			after = &now
		}
		day, ok := dates.PickSchoolDay(tt, first, after)
		if !ok {
			return day, day, "", &Miss{"no school day after " + first.Strftime("%d.%m.") + " in the cached data"}
		}
		note := ""
		if !day.Equal(first) {
			note = "next school day"
		}
		return day, day, note, nil
	}
	back, fwd := cfg.DaysBack, cfg.DaysForward
	if cfg.CalendarDays || (back == 0 && fwd == 0) {
		return today.AddDays(-back), today.AddDays(fwd), "", nil
	}
	start, end, note := dates.SchoolDayWindow(tt, today, back, fwd, lo, hi)
	if note != "" {
		return start, end, "", &Miss{"cached data has " + note}
	}
	return start, end, "", nil
}

func in(v pyjson.Value, start, end pydate.Date) bool {
	if !pyjson.Truthy(v) {
		return false
	}
	d := pytext.Head(pyjson.Str(v), 10)
	return start.ISO() <= d && d <= end.ISO()
}

func filter(items []pyjson.Value, keep func(*pyjson.Object) bool) []pyjson.Value {
	out := []pyjson.Value{}
	for _, x := range items {
		if keep(pyjson.AsObject(x)) {
			out = append(out, x)
		}
	}
	return out
}

// SlicePayload returns the cached payload restricted to start..end,
// marked as cached.
func SlicePayload(payload *pyjson.Object, start, end pydate.Date, note, savedAt string, byDueDate bool) *pyjson.Object {
	out := pyjson.DeepCopy(payload).(*pyjson.Object)
	meta := out.GetObj("meta")
	if !out.Has("meta") {
		meta = pyjson.NewObject()
		out.Set("meta", meta)
	}
	w := pyjson.Obj("start", start.ISO(), "end", end.ISO())
	if note != "" {
		w.Set("note", note)
	}
	meta.Set("window", w)
	meta.Set("cached_at", savedAt)
	if tt := out.GetObj("timetable"); out.Has("timetable") && !tt.Has("error") {
		out.Set("timetable", dates.TrimTimetable(tt, start, end))
	}
	if ex := out.GetObj("exams"); ex.Has("exams") {
		ex.Set("exams", filter(ex.GetList("exams"), func(e *pyjson.Object) bool { return in(e.Get("date"), start, end) }))
	}
	if hw := out.GetObj("homework"); hw.Has("items") {
		hw.Set("items", filter(hw.GetList("items"), func(h *pyjson.Object) bool {
			return in(dates.HomeworkDate(h, byDueDate), start, end)
		}))
	}
	if ab := out.GetObj("absences"); ab.Has("items") {
		ab.Set("items", filter(ab.GetList("items"), func(a *pyjson.Object) bool { return in(a.Get("start_date"), start, end) }))
	}
	return out
}

// FromCache answers a request from the cache entry, or returns a *Miss
// with the reason. maxAge < 0 means no age limit.
func FromCache(cfg *config.ScraperConfig, entry *pyjson.Object, today pydate.Date, now pydate.DateTime, maxAge int) (*pyjson.Object, error) {
	if !pyjson.Equal(entry.Get("account"), AccountKey(cfg)) {
		return nil, &Miss{"cached data belongs to another account/school"}
	}
	if maxAge >= 0 {
		age, err := AgeSeconds(entry, now)
		if err != nil {
			return nil, err
		}
		if age > float64(maxAge) {
			return nil, &Miss{fmt.Sprintf("cached data is %d min old (max %d min)", int(math.Floor(age/60)), maxAge/60)}
		}
	}
	payload := entry.GetObj("payload")
	if payload == nil {
		payload = pyjson.NewObject()
	}
	var missing []string
	for _, m := range Modules {
		if cfg.Scrape(m) && (!payload.Has(m) || payload.GetObj(m).Has("error")) {
			missing = append(missing, m)
		}
	}
	if len(missing) > 0 {
		return nil, &Miss{"no cached " + strings.Join(missing, ", ")}
	}
	start, end, note, err := OfflineWindow(cfg, payload, today, now)
	if err != nil {
		return nil, err
	}
	w := payload.GetObj("meta").GetObj("window")
	ws, we := "9", ""
	if v, ok := w.Lookup("start"); ok {
		ws = pyjson.Str(v)
	}
	if v, ok := w.Lookup("end"); ok {
		we = pyjson.Str(v)
	}
	if !(ws <= start.ISO() && end.ISO() <= we) {
		return nil, &Miss{fmt.Sprintf("cached data covers %s..%s, not %s..%s",
			pyjson.Str(w.Get("start")), pyjson.Str(w.Get("end")), start.ISO(), end.ISO())}
	}
	return SlicePayload(payload, start, end, note, pyjson.OrStr(entry.Get("saved_at")), cfg.HomeworkByDueDate), nil
}
