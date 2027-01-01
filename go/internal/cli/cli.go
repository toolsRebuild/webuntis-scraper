// Package cli is main.py: the untis command line.
package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/absences"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/argparse"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/cache"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/changes"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/client"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/completion"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/dates"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/dayinfo"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/exporter"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/filters"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/holidays"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/live"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/names"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/now"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/scraper"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/setup"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/summary"
)

// Env is everything the CLI takes from the process (injectable for tests).
type Env struct {
	Args        []string // without the program name
	Stdin       io.Reader
	StdinIsTTY  bool
	Stdout      io.Writer
	StdoutIsTTY bool
	Stderr      io.Writer
	// Getenv looks up an environment variable.
	Getenv func(string) (string, bool)
	// Now is the local wall clock (date.today() / datetime.now()).
	Now func() time.Time
	// HTTP is the round tripper for every request (nil: net/http's default).
	HTTP http.RoundTripper
	// MinInterval between WebUntis requests.
	MinInterval time.Duration
	// LookPath finds programs (notify-send).
	LookPath func(string) (string, error)
	// TerminalColumns returns the terminal width, or 0 if unknown.
	TerminalColumns func() int
	// Sleep waits between --live refreshes; it returns false when interrupted.
	Sleep func(time.Duration) bool
	// Pick runs the live school search of `untis init` (nil: not available).
	Pick func(search setup.SearchFunc, query string) (string, pyjson.Value, error)
	// AskSecret reads a password without echo.
	AskSecret func(prompt string) (string, error)
}

type runner struct {
	env   Env
	paths config.Paths
	log   *logx.Logger
	out   io.Writer // stdout (a buffer during --live refreshes)
	stdin *lineReader
}

func (r *runner) now() pydate.DateTime { return pydate.FromTime(r.env.Now()) }

func (r *runner) readFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (r *runner) println(s string) { fmt.Fprintln(r.out, s) }

func (r *runner) eprintln(s string) { fmt.Fprintln(r.env.Stderr, s) }

// columns is shutil.get_terminal_size(fallback).columns.
func (r *runner) columns(fallback int) int {
	if v, ok := r.env.Getenv("COLUMNS"); ok {
		var n int
		if _, err := fmt.Sscan(v, &n); err == nil && n > 0 {
			return n
		}
	}
	if r.env.TerminalColumns != nil {
		if n := r.env.TerminalColumns(); n > 0 {
			return n
		}
	}
	return fallback
}

// useColor is summary.use_color(): stdout is a terminal and NO_COLOR unset.
func (r *runner) useColor() bool {
	_, noColor := r.env.Getenv("NO_COLOR")
	return r.env.StdoutIsTTY && !noColor
}

func (r *runner) color(mode string) bool {
	if c := summary.ResolveColor(mode); c != nil {
		return *c
	}
	return r.useColor()
}

// Main runs the CLI and returns the exit code.
func Main(env Env) int {
	getenv := func(k string) string { v, _ := env.Getenv(k); return v }
	r := &runner{env: env, paths: config.NewPaths(getenv), log: &logx.Logger{}, out: env.Stdout,
		stdin: &lineReader{r: env.Stdin}}
	r.log.SetFallback(env.Stderr)
	argparse.Width = func() int { return r.columns(80) }
	if len(env.Args) > 0 && env.Args[0] == "init" {
		return r.runInit(env.Args[1:])
	}
	args, err := r.parseArgs(env.Args)
	if err != nil {
		return r.reportParseError(err)
	}
	if args.IsSet("completion") {
		s, err := completion.Script(args.Str("completion"), buildParser(false, r.paths, func() pydate.Date { return r.now().Date() }),
			setup.Parser(r.paths.XDGConfigDir))
		if err != nil {
			r.eprintln(err.Error())
			return ExitError
		}
		fmt.Fprint(r.out, s)
		return 0
	}
	if args.Bool("legend") && args.layout() == "" {
		r.println(summary.RenderLegend(r.color(args.Str("color")), r.legendLanguage(args)))
		return 0
	}
	quiet := args.layout() != "" || args.Query != nil || args.Sections || args.Bool("now") ||
		args.IsSet("who") || args.Bool("changes") || args.IsSet("live") || args.Get("json") == "-"
	level := logx.Info
	if args.Bool("verbose") {
		level = logx.Debug
	} else if quiet {
		level = logx.Warning
	}
	r.log.Setup(level, env.Stderr, env.Now)
	log := r.log.Named("untis.main")
	if len(args.DefaultArgs) > 0 {
		log.Debugf("default_args from %s: %s", args.DefaultsSource, strings.Join(args.DefaultArgs, " "))
	}
	if args.IsSet("live") {
		return r.liveLoop(args)
	}
	code, err := r.asyncMain(args)
	if err != nil {
		code, msg := r.describeError(err, args)
		r.eprintln("untis: " + msg)
		return code
	}
	return code
}

func (r *runner) reportParseError(err error) int {
	var ue *usageError
	var ee *exitError
	var ce *crashError
	switch {
	case errors.As(err, &ue):
		fmt.Fprint(r.env.Stderr, ue.text)
		return 2
	case errors.As(err, &ee):
		fmt.Fprint(r.out, ee.stdout)
		return ee.code
	case errors.As(err, &ce):
		r.eprintln("Traceback (most recent call last):")
		r.eprintln(ce.Error())
		return 1
	}
	r.eprintln(err.Error())
	return 1
}

func (r *runner) legendLanguage(args *Args) string {
	if l := args.Str("lang"); l != "" {
		return l
	}
	data, err := config.LoadJSON(args.Str("config"), r.log.Named("untis.config"))
	if err != nil {
		return "en"
	}
	locale := pyjson.OrStr(data.Get("locale"))
	if locale == "" {
		locale = config.DefaultLocale
	}
	lang, err := config.ResolveLanguage(data.Get("language"), locale)
	if err != nil {
		return "en"
	}
	return lang
}

func (r *runner) loadConfig(args *Args) (*config.ScraperConfig, error) {
	return config.Load(args.Str("config"), args.Str("env"), config.Env{Paths: r.paths, Environ: r.env.Getenv, Log: r.log})
}

func (r *runner) asyncMain(args *Args) (int, error) {
	cfg, err := r.loadConfig(args)
	if err != nil {
		return 0, err
	}
	if args.Bool("no_headless") {
		cfg.Headless = false
	}
	if args.Bool("keep_raw") {
		cfg.IncludeRaw = true
	}
	if t := args.Str("transport"); t != "" {
		cfg.Transport = t
	}
	if args.IsSet("days_back") {
		cfg.DaysBack = args.Int("days_back")
	}
	if args.IsSet("days_forward") {
		cfg.DaysForward = args.Int("days_forward")
	}
	if args.Bool("calendar_days") {
		cfg.CalendarDays = true
	}
	switch k := args.Get("keep").(type) {
	case string:
		cfg.KeepJSON = nil
	case int:
		cfg.KeepJSON = &k
	}
	nowT := r.now()
	today := nowT.Date()
	applyDateShortcuts(cfg, args, today)
	switch {
	case args.IsSet("who"):
		return r.answerWho(cfg, args)
	case args.Query != nil:
		return r.answerQuestion(cfg, args, today, nowT)
	case args.Bool("now"):
		return r.answerNow(cfg, args, today, nowT)
	case args.Bool("changes"):
		return r.answerChanges(cfg, args, today, nowT)
	}
	if args.Sections {
		onlySections(cfg, args)
	}
	payload, fetched, err := r.getPayload(cfg, args, today, nowT)
	if err != nil {
		return 0, err
	}
	if args.Get("json") == "-" {
		payload = filters.FilterPayload(payload, args.List("only"), args.List("except_"))
		r.println(exporter.DumpJSON(payload, cfg.PrettyJSON, cfg.IncludeRaw))
		return 0, nil
	}
	write := cfg.WriteJSON
	if j, ok := args.Get("json").(bool); ok {
		write = j
	}
	if fetched && write {
		keep := cfg.KeepJSON
		if args.IsSet("live") {
			zero := 0
			keep = &zero
		}
		if _, err := exporter.Export(payload, cfg.OutputDir, cfg.PrettyJSON, cfg.IncludeRaw, keep, r.now(),
			r.log.Named("untis.exporter")); err != nil {
			return 0, err
		}
	}
	payload = filters.FilterPayload(payload, args.List("only"), args.List("except_"))
	if args.Bool("long") {
		payload = names.UseLongNames(payload)
	}
	color := r.color(args.Str("color"))
	layout := args.layout()
	lang := args.Str("lang")
	if lang == "" {
		lang = cfg.Language
	}
	width := r.columns(100)
	switch {
	case args.Sections:
		var parts []string
		if args.Bool("tests") {
			upcoming := (args.Bool("homework") || args.Bool("absences")) && !args.WindowGiven
			parts = append(parts, summary.RenderTests(payload, color, today, nowT, upcoming))
		}
		if args.Bool("homework") {
			parts = append(parts, summary.RenderHomework(payload, color, today, nowT, width))
		}
		if args.Bool("absences") {
			parts = append(parts, absences.Render(payload, color, today, nowT, width))
		}
		if args.Bool("holidays") {
			parts = append(parts, holidays.Render(payload, color, today, &nowT, args.Bool("next")))
		}
		r.println(strings.Join(parts, "\n\n"))
	case layout != "":
		r.println(summary.RenderSummary(payload, color, r.now(), layout, width, lang))
	}
	if args.Bool("legend") {
		prefix := ""
		if layout != "" {
			prefix = "\n"
		}
		r.println(prefix + summary.RenderLegend(color, lang))
	}
	return 0, nil
}

func applyDateShortcuts(cfg *config.ScraperConfig, args *Args, today pydate.Date) {
	set := func(s, e pydate.Date) {
		cfg.StartDate, cfg.EndDate, cfg.HasStart, cfg.HasEnd = s, e, true, true
	}
	switch {
	case args.Window != nil:
		set(args.Window[0], args.Window[1])
	case args.Bool("today"):
		set(today, today)
	case args.Bool("date"):
		d := args.Get("date").(pydate.Date)
		set(d, d)
	case args.Bool("week") || args.Bool("next_week"):
		offset := 0
		if args.Bool("next_week") {
			offset = 1
		}
		set(dates.WeekRange(today, offset))
	case args.Bool("tomorrow"):
		cfg.PickDay = "tomorrow"
	case args.Bool("next"):
		cfg.PickDay = "next"
	}
}

func onlySections(cfg *config.ScraperConfig, args *Args) {
	cfg.ScrapeTimetable, cfg.ScrapeMessages = false, false
	cfg.ScrapeExams = args.Bool("tests")
	cfg.ScrapeHomework = args.Bool("homework")
	cfg.ScrapeAbsences = args.Bool("absences")
	cfg.ScrapeHolidays = args.Bool("holidays")
	if args.Bool("holidays") && !(args.Bool("tests") || args.Bool("homework") || args.Bool("absences")) {
		cfg.PickDay = ""
	}
	cfg.HomeworkByDueDate = args.Bool("homework")
	if !args.WindowGiven {
		cfg.UntilSchoolYearEnd = true
		cfg.FromSchoolYearStart = args.Bool("homework") || args.Bool("absences")
	}
}

func (r *runner) newClient(cfg *config.ScraperConfig) *client.Client {
	return client.New(cfg, client.Options{HTTP: r.env.HTTP, Now: r.env.Now, MinInterval: r.env.MinInterval, Log: r.log})
}

// browserSession is BrowserSession.__aenter__: fresh deletes the saved session.
func (r *runner) browserSession(cfg *config.ScraperConfig, fresh bool) error {
	if !fresh {
		return nil
	}
	if _, err := os.Stat(cfg.StorageStatePath); err == nil {
		if err := os.Remove(cfg.StorageStatePath); err != nil {
			return err
		}
		r.log.Named("untis.browser").Infof("Cleared saved session %s", cfg.StorageStatePath)
	}
	return nil
}

func (r *runner) fetch(cfg *config.ScraperConfig, args *Args) (*pyjson.Object, error) {
	if err := r.browserSession(cfg, args.Bool("clear_session")); err != nil {
		return nil, err
	}
	c := r.newClient(cfg)
	defer c.Close()
	if err := c.Login(args.Bool("form_login")); err != nil {
		return nil, err
	}
	n := r.now()
	return scraper.New(cfg, c, r.log).Run(n.Date(), n), nil
}

func (r *runner) getPayload(cfg *config.ScraperConfig, args *Args, today pydate.Date, nowT pydate.DateTime) (*pyjson.Object, bool, error) {
	if args.Bool("offline") || args.IsSet("max_age") {
		p, err := r.fromCache(cfg, args, today, nowT)
		if err != nil {
			return nil, false, err
		}
		if p != nil {
			return p, false, nil
		}
	}
	p, err := r.fetch(cfg, args)
	if err != nil {
		return nil, false, err
	}
	if err := cache.Save(r.paths.CachePath, p, cfg, r.now()); err != nil {
		return nil, false, err
	}
	return p, true, nil
}

func (r *runner) fromCache(cfg *config.ScraperConfig, args *Args, today pydate.Date, nowT pydate.DateTime) (*pyjson.Object, error) {
	entry := cache.Load(r.paths.CachePath)
	var p *pyjson.Object
	var err error
	if entry == nil {
		err = &cache.Miss{Msg: "no cached data yet; run untis once without --offline"}
	} else {
		maxAge := -1
		if !args.Bool("offline") {
			maxAge = args.Int("max_age")
		}
		p, err = cache.FromCache(cfg, entry, today, nowT, maxAge)
	}
	var miss *cache.Miss
	if errors.As(err, &miss) {
		if args.Bool("offline") {
			return nil, err
		}
		r.log.Named("untis.main").Infof("Not using the cache: %s", err)
		return nil, nil
	}
	return p, err
}

func (r *runner) answerWho(cfg *config.ScraperConfig, args *Args) (int, error) {
	known := names.NewNames()
	if entry := cache.Load(r.paths.CachePath); entry != nil && pyjson.Equal(entry.Get("account"), cache.AccountKey(cfg)) {
		p := entry.GetObj("payload")
		if p == nil {
			p = pyjson.NewObject()
		}
		known = names.CollectNames(p)
	}
	who := args.Str("who")
	matches := names.Lookup(known, who)
	if len(matches) == 0 && !args.Bool("offline") {
		found, err := r.fetchNames(cfg, args)
		if err != nil {
			return 0, err
		}
		known.Update(found)
		matches = names.Lookup(known, who)
	}
	if len(matches) == 0 {
		where := "the timetable or the room/class lists"
		if args.Bool("offline") {
			where = "the cached data"
		}
		r.eprintln("untis: no subject, teacher, room or class " + pyjson.StrRepr(who) + " in " + where)
		return ExitNotFound, nil
	}
	r.println(names.FormatWho(matches))
	return 0, nil
}

func (r *runner) fetchNames(cfg *config.ScraperConfig, args *Args) (*names.Names, error) {
	found := names.NewNames()
	if err := r.browserSession(cfg, args.Bool("clear_session")); err != nil {
		return nil, err
	}
	c := r.newClient(cfg)
	defer c.Close()
	if err := c.Login(args.Bool("form_login")); err != nil {
		return nil, err
	}
	for _, kind := range []string{"ROOM", "CLASS", "SUBJECT", "TEACHER"} {
		resp, err := c.Filter(kind)
		if err != nil {
			var we *client.WebUntisError
			if errors.As(err, &we) {
				r.log.Named("untis.main").Debugf("--who: no %s list: %s", kind, err)
				continue
			}
			return nil, err
		}
		found.Update(names.FromFilter(resp))
	}
	n := r.now()
	s, e := dates.WeekRange(n.Date(), 0)
	cfg.StartDate, cfg.EndDate, cfg.HasStart, cfg.HasEnd = s, e, true, true
	cfg.ScrapeExams, cfg.ScrapeHomework, cfg.ScrapeAbsences = false, false, false
	cfg.ScrapeMessages, cfg.ScrapeHolidays = false, false
	payload := scraper.New(cfg, c, r.log).Run(n.Date(), n)
	collected := names.CollectNames(payload)
	for _, k := range collected.Keys() {
		long, _ := collected.Lookup(k)
		if _, known := found.Lookup(k); long != "" || !known {
			found.Set(k, long)
		}
	}
	return found, nil
}

func timetableError(payload *pyjson.Object) error {
	if tt := payload.GetObj("timetable"); tt.Has("error") {
		return &client.WebUntisError{Msg: "timetable: " + pyjson.Str(tt.Get("error"))}
	}
	return nil
}

func disableModules(cfg *config.ScraperConfig) {
	cfg.ScrapeExams, cfg.ScrapeHomework, cfg.ScrapeAbsences, cfg.ScrapeMessages = false, false, false, false
	cfg.ScrapeHolidays = false
}

func (r *runner) answerQuestion(cfg *config.ScraperConfig, args *Args, today pydate.Date, nowT pydate.DateTime) (int, error) {
	what, spec := args.Query[0], args.Query[1]
	day, isNext, err := dayinfo.QueryDay(spec, today)
	if err != nil {
		return 0, err
	}
	cfg.HasStart, cfg.HasEnd, cfg.PickDay = false, false, ""
	if isNext {
		cfg.PickDay = "next"
	} else {
		cfg.StartDate, cfg.EndDate, cfg.HasStart, cfg.HasEnd = day, day, true, true
	}
	disableModules(cfg)
	payload, _, err := r.getPayload(cfg, args, today, nowT)
	if err != nil {
		return 0, err
	}
	if err := timetableError(payload); err != nil {
		return 0, err
	}
	w := payload.GetObj("meta").GetObj("window")
	target, err := pydate.FromISO(pyjson.OrStr(pyjson.Or(w.Get("start"), today.ISO())))
	if err != nil {
		return 0, &config.ValueError{Msg: err.Error()}
	}
	info := dayinfo.DayInfo(payload.GetObj("timetable"), target)
	if args.Str("format") == "json" {
		out := info
		if out == nil {
			out = pyjson.Obj("date", target.ISO(), "start", nil, "end", nil, "first", nil, "free", []pyjson.Value{})
		}
		r.println(pyjson.Dumps(out, pyjson.Default))
	} else if answer := dayinfo.FormatAnswer(info, what); answer != "" {
		r.println(answer)
	}
	if info == nil {
		return ExitNoSchool, nil
	}
	return 0, nil
}

func (r *runner) answerNow(cfg *config.ScraperConfig, args *Args, today pydate.Date, nowT pydate.DateTime) (int, error) {
	cfg.HasStart, cfg.HasEnd = false, false
	cfg.PickDay = "next"
	disableModules(cfg)
	payload, _, err := r.getPayload(cfg, args, today, nowT)
	if err != nil {
		return 0, err
	}
	if err := timetableError(payload); err != nil {
		return 0, err
	}
	format := args.Str("format")
	out, data := now.Answer(payload, format, today, nowT, args.Bool("idle_empty"))
	if format == "waybar" {
		r.println(out)
		return 0, nil
	}
	if !now.HasAnything(data) {
		if format == "json" {
			r.println(out)
		} else {
			r.println("-")
		}
		return ExitNoSchool, nil
	}
	if out != "" {
		r.println(out)
	}
	return 0, nil
}

func (r *runner) answerChanges(cfg *config.ScraperConfig, args *Args, today pydate.Date, nowT pydate.DateTime) (int, error) {
	cfg.ScrapeAbsences, cfg.ScrapeMessages, cfg.ScrapeHolidays = false, false, false
	payload, _, err := r.getPayload(cfg, args, today, nowT)
	if err != nil {
		return 0, err
	}
	if err := timetableError(payload); err != nil {
		return 0, err
	}
	snap := changes.Snapshot(payload, cache.AccountKey(cfg), r.now())
	old := changes.Load(r.paths.ChangesPath)
	if err := changes.Save(r.paths.ChangesPath, snap); err != nil {
		return 0, err
	}
	if old == nil || !pyjson.Equal(old.Get("account"), snap.Get("account")) {
		r.println("No earlier snapshot yet; saved the current state for the next --changes run.")
		return 0, nil
	}
	found := changes.Diff(old, snap)
	if len(found) == 0 {
		saved := strings.Replace(pyjson.OrStr(old.Get("saved_at")), "T", " ", -1)
		r.println("No changes since " + headRunes(saved, 16) + ".")
		return 0, nil
	}
	for _, c := range found {
		r.println(changes.FormatChange(c))
	}
	if args.Bool("notify") {
		lookPath := r.env.LookPath
		if lookPath == nil {
			lookPath = func(string) (string, error) { return "", errors.New("not found") }
		}
		changes.Notify(found, "untis", lookPath, r.log.Named("untis.changes"))
	}
	return ExitChanges, nil
}

func headRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// liveFatal ends --live instead of looping.
func liveFatal(code int) bool { return code == ExitConfig || code == ExitLogin }

func (r *runner) liveLoop(args *Args) int {
	machine := args.Str("format") == "json" || args.Str("format") == "waybar"
	clear := !machine && r.env.StdoutIsTTY
	_, noColor := r.env.Getenv("NO_COLOR")
	args.ns.Set("color", live.ColorMode(args.Str("color"), r.env.StdoutIsTTY, noColor))
	interval := args.Int("live")
	body := ""
	var updated *pydate.DateTime
	for {
		var buf bytes.Buffer
		r.out = &buf
		_, err := r.asyncMain(args)
		r.out = r.env.Stdout
		errMsg := ""
		if err != nil {
			var code int
			code, errMsg = r.describeError(err, args)
			if liveFatal(code) {
				r.eprintln("untis: " + errMsg)
				return code
			}
		} else {
			body = buf.String()
			t := r.now()
			updated = &t
		}
		args.ns.Set("clear_session", false)
		args.ns.Set("form_login", false)
		if machine {
			if errMsg != "" {
				r.eprintln("untis: " + errMsg)
			} else if strings.HasSuffix(body, "\n") {
				fmt.Fprint(r.env.Stdout, body)
			} else {
				fmt.Fprint(r.env.Stdout, body+"\n")
			}
		} else {
			var e *string
			if errMsg != "" {
				e = &errMsg
			}
			fmt.Fprint(r.env.Stdout, live.Frame(body, live.Footer(updated, interval, r.now(), e), clear))
		}
		if r.env.Sleep == nil || !r.env.Sleep(time.Duration(interval)*time.Second) {
			return 0
		}
	}
}

// describeError maps an error to (exit code, one-line message).
func (r *runner) describeError(err error, args *Args) (int, string) {
	firstLine := strings.SplitN(strings.TrimSpace(err.Error()), "\n", 2)[0]
	var miss *cache.Miss
	var ce *config.ConfigError
	var le *client.LoginError
	var we *client.WebUntisError
	var te *client.TransportError
	var be *client.BrowserUnavailableError
	switch {
	case errors.As(err, &miss):
		return ExitNetwork, "offline: " + miss.Msg
	case errors.As(err, &ce):
		return ExitConfig, "config error: " + ce.Msg
	case errors.As(err, &le):
		return ExitLogin, "login failed: " + le.Msg + " (username: " + args.Str("config") + ", password: " + args.Str("env") + ")"
	case errors.As(err, &we):
		return ExitNetwork, "WebUntis error: " + we.Msg
	case errors.As(err, &te):
		return ExitNetwork, "could not reach WebUntis: " + te.Kind + ": " + firstLine
	case errors.As(err, &be):
		// Python: Playwright's "Executable doesn't exist" error.
		return ExitConfig, "Chromium is not installed for Playwright; run: .venv/bin/playwright install chromium"
	}
	class, msg := pyException(err)
	first := strings.SplitN(strings.TrimSpace(msg), "\n", 2)[0]
	return ExitError, "unexpected error: " + class + ": " + first + " (run with -v for the full traceback)"
}

// pyException names an unexpected error the way Python would.
func pyException(err error) (string, string) {
	var pe interface{ PyClass() string }
	if errors.As(err, &pe) {
		return pe.PyClass(), err.Error()
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		var errno syscall.Errno
		class := "OSError"
		switch {
		case errors.Is(err, fs.ErrNotExist):
			class = "FileNotFoundError"
		case errors.Is(err, fs.ErrPermission):
			class = "PermissionError"
		case errors.Is(err, syscall.EISDIR):
			class = "IsADirectoryError"
		case errors.Is(err, syscall.ENOTDIR):
			class = "NotADirectoryError"
		}
		if errors.As(err, &errno) {
			text := errno.Error()
			if text != "" {
				text = strings.ToUpper(text[:1]) + text[1:]
			}
			return class, fmt.Sprintf("[Errno %d] %s: '%s'", int(errno), text, pathErr.Path)
		}
		return class, err.Error()
	}
	return "Exception", err.Error()
}

// lineReader reads stdin line by line for input().
type lineReader struct {
	r   io.Reader
	buf []byte
	eof bool
}

// readLine returns the next line with its "\n" ("" at EOF).
func (l *lineReader) readLine() string {
	for {
		if i := bytes.IndexByte(l.buf, '\n'); i >= 0 {
			line := string(l.buf[:i+1])
			l.buf = l.buf[i+1:]
			return line
		}
		if l.eof || l.r == nil {
			line := string(l.buf)
			l.buf = nil
			return line
		}
		chunk := make([]byte, 4096)
		n, err := l.r.Read(chunk)
		l.buf = append(l.buf, chunk[:n]...)
		if err != nil {
			l.eof = true
		}
	}
}

func (r *runner) runInit(argv []string) int {
	ask := func(prompt string) (string, error) {
		fmt.Fprint(r.out, prompt)
		line := r.stdin.readLine()
		if line == "" {
			return "", io.EOF
		}
		return strings.TrimSuffix(line, "\n"), nil
	}
	askSecret := r.env.AskSecret
	if askSecret == nil {
		askSecret = ask
	}
	pick := r.env.Pick
	if !r.env.StdinIsTTY || !r.env.StdoutIsTTY {
		pick = nil
	}
	return setup.Run(argv, setup.IO{
		Ask:           ask,
		AskSecret:     askSecret,
		ReadStdinLine: r.stdin.readLine,
		StdinIsTTY:    r.env.StdinIsTTY,
		Out:           r.println,
		Stdout:        r.out,
		Stderr:        r.env.Stderr,
		Search:        func(term string) ([]*pyjson.Object, error) { return setup.SearchSchools(term, r.env.HTTP) },
		Verify: func(server string, school pyjson.Value, username, password, mobileKey string) (string, error) {
			return setup.VerifyLogin(server, school, username, password, mobileKey, r.env.HTTP, r.log)
		},
		Pick:         pick,
		XDGConfigDir: r.paths.XDGConfigDir,
	})
}
