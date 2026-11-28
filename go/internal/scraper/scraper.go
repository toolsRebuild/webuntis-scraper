// Package scraper is scraper.py: it coordinates the client and the
// normalizers into one structured payload.
package scraper

import (
	"slices"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/client"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/dates"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/holidays"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/normalize"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

// Tuning constants (see scraper.py).
const (
	FallbackYearDays     = 365
	HomeworkLookbackDays = 120
	PickSearchDays       = 21
	ExtendDays           = 14
	MaxExtensions        = 4
)

// Scraper builds the payload.
type Scraper struct {
	cfg        *config.ScraperConfig
	client     *client.Client
	timetable  *pyjson.Object
	ownClasses []string
	ownKnown   bool
	log        logx.Named
}

// New creates a scraper.
func New(cfg *config.ScraperConfig, c *client.Client, log *logx.Logger) *Scraper {
	return &Scraper{cfg: cfg, client: c, log: log.Named("untis.scraper")}
}

// Run fetches every enabled module for the window.
func (s *Scraper) Run(today pydate.Date, now pydate.DateTime) *pyjson.Object {
	start, end := s.window(today)
	note := ""
	if s.cfg.PickDay != "" {
		start, note = s.pickDay(today, now)
		end = start
	} else if s.countsSchoolDays() {
		start, end, note = s.schoolDayWindow(today)
	}
	s.log.Infof("Scraping window: %s .. %s %s", start.ISO(), end.ISO(), note)
	w := pyjson.Obj("start", start.ISO(), "end", end.ISO())
	if note != "" {
		w.Set("note", note)
	}
	user := s.client.UserDisplay()
	if user == "" {
		user = s.cfg.Username
	}
	result := pyjson.Obj("meta", pyjson.Obj("school", s.cfg.School, "server", s.cfg.Server, "user", user,
		"generated_at", today.ISO(), "window", w))
	type task struct {
		name string
		run  func() (*pyjson.Object, error)
	}
	var tasks []task
	if s.cfg.ScrapeTimetable {
		tasks = append(tasks, task{"timetable", func() (*pyjson.Object, error) { return s.scrapeTimetable(start, end) }})
	}
	if s.cfg.ScrapeExams {
		tasks = append(tasks, task{"exams", func() (*pyjson.Object, error) { return s.scrapeExams(start, end) }})
	}
	if s.cfg.ScrapeHomework {
		tasks = append(tasks, task{"homework", func() (*pyjson.Object, error) { return s.scrapeHomework(start, end) }})
	}
	if s.cfg.ScrapeAbsences {
		tasks = append(tasks, task{"absences", func() (*pyjson.Object, error) { return s.scrapeAbsences(start, end) }})
	}
	if s.cfg.ScrapeMessages {
		tasks = append(tasks, task{"messages", s.scrapeMessages})
	}
	if s.cfg.ScrapeHolidays {
		tasks = append(tasks, task{"holidays", s.scrapeHolidays})
	}
	for _, t := range tasks {
		v, err := t.run()
		if err != nil {
			s.log.Errorf("✗ %-10s : %s", t.name, err)
			result.Set(t.name, pyjson.Obj("error", err.Error()))
			continue
		}
		result.Set(t.name, v)
		s.log.Infof("✓ %-10s : %d entries", t.name, count(v))
	}
	return result
}

func (s *Scraper) window(today pydate.Date) (pydate.Date, pydate.Date) {
	if s.cfg.HasStart {
		if s.cfg.HasEnd {
			return s.cfg.StartDate, s.cfg.EndDate
		}
		return s.cfg.StartDate, s.cfg.StartDate
	}
	start := today
	if s.cfg.FromSchoolYearStart {
		if s.client.HasYearStart && !s.client.YearStart.After(today) {
			start = s.client.YearStart
		} else {
			start = today.AddDays(-FallbackYearDays)
		}
	}
	if s.cfg.UntilSchoolYearEnd {
		end := s.client.SchoolYearEnd
		if !s.client.HasYearEnd || end.Before(today) {
			end = today.AddDays(FallbackYearDays)
		}
		return start, end
	}
	return today.AddDays(-s.cfg.DaysBack), today.AddDays(s.cfg.DaysForward)
}

func (s *Scraper) countsSchoolDays() bool {
	return !s.cfg.HasStart && !s.cfg.CalendarDays && !s.cfg.UntilSchoolYearEnd &&
		!s.cfg.FromSchoolYearStart && (s.cfg.DaysBack > 0 || s.cfg.DaysForward > 0)
}

func (s *Scraper) schoolDayWindow(today pydate.Date) (pydate.Date, pydate.Date, string) {
	back, fwd := s.cfg.DaysBack, s.cfg.DaysForward
	lo := today.AddDays(-dates.SchoolDaySpan(back))
	hi := today.AddDays(dates.SchoolDaySpan(fwd))
	tt, err := s.fetchTimetable(lo, hi)
	for i := 0; err == nil && i < MaxExtensions; i++ {
		after, before := 0, 0
		for _, d := range dates.SchoolDays(tt) {
			if d.After(today) {
				after++
			}
			if d.Before(today) {
				before++
			}
		}
		moreFwd, moreBack := after < fwd, before < back
		if !moreFwd && !moreBack {
			break
		}
		if moreFwd {
			newHi := hi.AddDays(ExtendDays)
			var more *pyjson.Object
			if more, err = s.fetchTimetable(hi.AddDays(1), newHi); err != nil {
				break
			}
			tt, hi = dates.MergeTimetables(tt, more), newHi
		}
		if moreBack {
			newLo := lo.AddDays(-ExtendDays)
			var more *pyjson.Object
			if more, err = s.fetchTimetable(newLo, lo.AddDays(-1)); err != nil {
				break
			}
			tt, lo = dates.MergeTimetables(more, tt), newLo
		}
	}
	if err != nil {
		s.log.Warnf("Could not count school days, using calendar days: %s", err)
		s.timetable = nil
		return today.AddDays(-back), today.AddDays(fwd), ""
	}
	start, end, note := dates.SchoolDayWindow(tt, today, back, fwd, lo, hi)
	s.timetable = dates.TrimTimetable(tt, start, end)
	return start, end, note
}

func (s *Scraper) pickDay(today pydate.Date, now pydate.DateTime) (pydate.Date, string) {
	first := today
	if s.cfg.PickDay == "tomorrow" {
		first = today.AddDays(1)
	}
	var after *pydate.DateTime
	if s.cfg.PickDay == "next" {
		after = &now
	}
	tt, err := s.scrapeTimetable(first, first.AddDays(PickSearchDays))
	if err != nil {
		s.log.Warnf("Could not look ahead for the next school day: %s", err)
		s.timetable = nil
		return first, ""
	}
	day, ok := dates.PickSchoolDay(tt, first, after)
	if !ok {
		s.timetable = nil
		return first, "no lessons in the next 21 days"
	}
	s.timetable = dates.TrimTimetable(tt, day, day)
	if !day.Equal(first) {
		return day, "next school day"
	}
	return day, ""
}

func (s *Scraper) scrapeTimetable(start, end pydate.Date) (*pyjson.Object, error) {
	if s.timetable == nil {
		tt, err := s.fetchTimetable(start, end)
		if err != nil {
			return nil, err
		}
		s.timetable = tt
	}
	return s.timetable, nil
}

func (s *Scraper) fetchTimetable(start, end pydate.Date) (*pyjson.Object, error) {
	grid, err := s.client.TimetableGrid(start, end)
	if err == nil && len(grid.GetList("days")) > 0 {
		own := s.getOwnClasses()
		sorted := slices.Clone(own)
		slices.Sort(sorted)
		tt := pyjson.Obj("source", "rest_v1", "start", start.ISO(), "end", end.ISO(),
			"own_classes", strs(sorted), "time_grid", nonNil(s.client.TimeGrid))
		tt.Update(normalize.TimetableGrid(grid, own, true))
		return tt, nil
	}
	if err != nil {
		s.log.Warnf("REST v1 timetable failed, falling back to JSON-RPC: %s", err)
	}
	raw, err := s.client.Timetable(start, end)
	if err != nil {
		return nil, err
	}
	lessons := []pyjson.Value{}
	for _, x := range raw {
		lessons = append(lessons, normalize.TimetableLesson(pyjson.AsObject(x)))
	}
	return pyjson.Obj("source", "jsonrpc", "start", start.ISO(), "end", end.ISO(), "lessons", lessons), nil
}

func strs(s []string) []pyjson.Value {
	out := []pyjson.Value{}
	for _, x := range s {
		out = append(out, x)
	}
	return out
}

func nonNil(l []pyjson.Value) []pyjson.Value {
	if l == nil {
		return []pyjson.Value{}
	}
	return l
}

func (s *Scraper) getOwnClasses() []string {
	if !s.ownKnown {
		own, err := s.client.OwnClasses()
		if err != nil {
			s.log.Warnf("Could not determine own class: %s", err)
			own = nil
		}
		s.ownClasses, s.ownKnown = own, true
	}
	return s.ownClasses
}

func (s *Scraper) scrapeExams(start, end pydate.Date) (*pyjson.Object, error) {
	raw, err := s.client.Exams(start, end)
	if err == nil {
		exams := []pyjson.Value{}
		for _, x := range raw {
			exams = append(exams, normalize.Exam(pyjson.AsObject(x)))
		}
		return pyjson.Obj("source", "api", "start", start.ISO(), "end", end.ISO(), "exams", exams), nil
	}
	s.log.Warnf("Exam endpoint failed (%s), deriving exams from timetable", err)
	tt, err := s.scrapeTimetable(start, end)
	if err != nil {
		return nil, err
	}
	entries := slices.Clone(tt.GetList("lessons"))
	for _, d := range tt.GetList("days") {
		entries = append(entries, pyjson.AsObject(d).GetList("entries")...)
	}
	exams := []pyjson.Value{}
	for _, e := range entries {
		if pyjson.Truthy(pyjson.AsObject(e).Get("is_exam")) {
			exams = append(exams, e)
		}
	}
	return pyjson.Obj("source", "timetable_fallback", "start", start.ISO(), "end", end.ISO(),
		"exams", exams, "note", "Derived from the timetable; exam endpoint not available."), nil
}

func (s *Scraper) scrapeHomework(start, end pydate.Date) (*pyjson.Object, error) {
	fetchStart := start
	if s.cfg.HomeworkByDueDate {
		ys := start.AddDays(-HomeworkLookbackDays)
		if s.client.HasYearStart {
			ys = s.client.YearStart
		}
		fetchStart = pydate.MinDate(start, ys)
	}
	raw, err := s.client.Homework(fetchStart, end)
	if err != nil {
		return nil, err
	}
	items := []pyjson.Value{}
	lo, hi := start.ISO(), end.ISO()
	for _, x := range raw {
		h := normalize.Homework(pyjson.AsObject(x))
		if s.cfg.HomeworkByDueDate {
			d := dates.HomeworkDate(h, true)
			if !(lo <= d && d <= hi) {
				continue
			}
		}
		items = append(items, h)
	}
	return pyjson.Obj("source", "api", "start", lo, "end", hi, "items", items), nil
}

func (s *Scraper) scrapeAbsences(start, end pydate.Date) (*pyjson.Object, error) {
	raw, err := s.client.Absences(start, end)
	if err != nil {
		return nil, err
	}
	items := []pyjson.Value{}
	for _, x := range raw {
		items = append(items, normalize.Absence(pyjson.AsObject(x)))
	}
	return pyjson.Obj("source", "api", "start", start.ISO(), "end", end.ISO(), "items", items,
		"time_grid", nonNil(s.client.TimeGrid)), nil
}

func (s *Scraper) scrapeMessages() (*pyjson.Object, error) {
	raw, err := s.client.Messages()
	if err != nil {
		return nil, err
	}
	items := []pyjson.Value{}
	for _, x := range raw {
		items = append(items, normalize.Message(pyjson.AsObject(x)))
	}
	return pyjson.Obj("source", "rest_v1", "items", items), nil
}

func (s *Scraper) scrapeHolidays() (*pyjson.Object, error) {
	var since *pydate.Date
	if s.client.HasYearStart {
		since = &s.client.YearStart
	}
	items := []pyjson.Value{}
	for _, h := range holidays.NormalizeHolidays(s.client.Holidays, since) {
		items = append(items, h)
	}
	return pyjson.Obj("source", "rest_v1", "items", items), nil
}

func count(v *pyjson.Object) int {
	for _, k := range []string{"items", "lessons", "exams"} {
		if l, ok := v.Get(k).([]pyjson.Value); ok {
			return len(l)
		}
	}
	if days, ok := v.Get("days").([]pyjson.Value); ok {
		n := 0
		for _, d := range days {
			n += len(pyjson.AsObject(d).GetList("entries"))
		}
		return n
	}
	return 0
}
