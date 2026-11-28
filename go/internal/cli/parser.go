package cli

import (
	"fmt"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/argparse"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/cache"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/completion"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/dates"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/dayinfo"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/filters"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/live"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// Version is untis.__version__.
const Version = "1.1.0"

// Exit codes, so scripts and status bars can tell failures apart.
const (
	ExitError    = 1
	ExitConfig   = 2
	ExitLogin    = 3
	ExitNetwork  = 4
	ExitNoSchool = 5
	ExitNotFound = 6
	ExitChanges  = 10
	ExitAborted  = 130
)

// WindowDests pick the date window; an explicit one replaces all of them
// from default_args.
var WindowDests = []string{"today", "tomorrow", "next", "week", "next_week", "date",
	"from_", "to", "days_back", "days_forward", "start_q", "end_q", "free_q", "now"}

// NotInDefaults can't be used in default_args.
var NotInDefaults = []string{"--config", "--env", "-h", "--help", "-V", "--version", "--live",
	"--completion", "--who"}

// JSONStdoutConflicts have their own output, which "--json -" replaces.
var JSONStdoutConflicts = []string{"short", "oneline", "table", "legend", "now",
	"start_q", "end_q", "free_q", "changes", "notify"}

func typeErr(err error) error { return &argparse.ArgumentTypeError{Msg: err.Error()} }

// buildParser is _build_parser: with suppress, options that weren't given
// are left out of the namespace.
func buildParser(suppress bool, paths config.Paths, today func() pydate.Date) *argparse.Parser {
	var argDefault any
	if suppress {
		argDefault = argparse.Suppress
	}
	dflt := func(v any) any {
		if suppress {
			return argparse.NoDefault
		}
		return v
	}
	ap := argparse.New("untis",
		"Your WebUntis timetable, exams, homework, absences and messages in the terminal "+
			"(plain HTTP, Playwright as a fallback).",
		fmt.Sprintf("exit codes: %d unexpected error, %d config/setup, %d login failed, "+
			"%d network/WebUntis error, %d no school that day (--start/--end/--free), "+
			"%d unknown code (--who), %d changes found (--changes), %d aborted. "+
			"Default arguments can be set as \"default_args\" in config.json (e.g. [\"--short\"]) or in "+
			"UNTIS_DEFAULT_ARGS; explicit options win, flags can be turned off with --no-<flag>.",
			ExitError, ExitConfig, ExitLogin, ExitNetwork, ExitNoSchool, ExitNotFound, ExitChanges, ExitAborted),
		argDefault, true)
	add := func(a *argparse.Action, g *argparse.Group, m *argparse.Mutex) {
		if a.Default == nil {
			a.Default = argparse.NoDefault
		}
		ap.Add(a, g, m)
	}
	opt := func(a *argparse.Action) { add(a, nil, nil) }
	boolOpt := func(help string, flags ...string) {
		opt(&argparse.Action{Flags: flags, Kind: argparse.BooleanOptional, Default: dflt(false), Help: help})
	}

	opt(&argparse.Action{Flags: []string{"-V", "--version"}, Kind: argparse.VersionAction, Dest: "==SUPPRESS==",
		Default: argparse.Suppress, Version: "untis " + Version, Help: "show program's version number and exit"})
	opt(&argparse.Action{Flags: []string{"--completion"}, Choices: completion.Shells, Default: dflt(nil),
		Metavar: "SHELL", Help: "Print a completion script for bash, zsh or fish and exit, e.g. " +
			"untis --completion zsh > ~/.zfunc/_untis (see the README)."})
	opt(&argparse.Action{Flags: []string{"--config"}, Default: dflt(paths.DefaultConfigPath),
		Help: "Path to config.json (default: " + paths.DefaultConfigPath + ")"})
	opt(&argparse.Action{Flags: []string{"--env"}, Default: dflt(paths.DefaultEnvPath),
		Help: "Path to .env file (default: " + paths.DefaultEnvPath + ")"})
	opt(&argparse.Action{Flags: []string{"--no-headless"}, Kind: argparse.StoreTrue,
		Help: "Run browser with a visible window (useful for first login / 2FA)."})
	opt(&argparse.Action{Flags: []string{"--form-login"}, Kind: argparse.StoreTrue,
		Help: "Ignore the saved session and always log in through the form."})
	opt(&argparse.Action{Flags: []string{"--transport"}, Choices: config.Transports, Default: dflt(nil),
		Help: "How to talk to WebUntis: 'auto' (default) uses plain HTTP and only starts a browser " +
			"if that fails; 'http'; 'browser'."})
	opt(&argparse.Action{Flags: []string{"--clear-session"}, Kind: argparse.StoreTrue,
		Help: "Delete the saved storage_state and force a fresh login."})
	boolOpt("Include raw API payloads in the output JSON.", "--keep-raw")
	opt(&argparse.Action{Flags: []string{"--json"}, Optional: true, Const: true, TypeName: "_json_target_arg",
		Type: func(s string) (any, error) {
			if s != "-" {
				return nil, &argparse.ArgumentTypeError{Msg: "only '-' (stdout) is supported, not " +
					pyjson.StrRepr(s) + "; files always go to output_dir"}
			}
			return s, nil
		}, Default: dflt(nil), Metavar: "-",
		Help: "Write out/untis_<timestamp>.json and out/latest.json (the default, unless " +
			"\"write_json\": false in config.json). '--json -' prints the JSON to stdout instead of " +
			"writing files, e.g. for jq."})
	opt(&argparse.Action{Flags: []string{"--no-json"}, Dest: "json", Kind: argparse.StoreConst, Const: false,
		Help: "Don't write any JSON files."})
	opt(&argparse.Action{Flags: []string{"--keep"}, TypeName: "_keep_arg", Type: func(s string) (any, error) {
		k, err := config.ParseKeep(s)
		if err != nil {
			return nil, typeErr(err)
		}
		if k == nil {
			return "all", nil
		}
		return *k, nil
	}, Default: dflt(nil), Metavar: "N", Help: "Only keep the newest N out/untis_<timestamp>.json files; " +
		"0 writes only latest.json, 'all' never deletes (default from config: 20)."})
	nonNeg := func(s string) (any, error) {
		n, ok := pytext.ParseInt(s)
		if !ok {
			return nil, &argparse.ArgumentTypeError{Msg: "not a number: " + pyjson.StrRepr(s)}
		}
		if n < 0 {
			return nil, &argparse.ArgumentTypeError{Msg: "must be 0 or more"}
		}
		return int(n), nil
	}
	opt(&argparse.Action{Flags: []string{"--days-back"}, Type: nonNeg, TypeName: "_non_negative_int",
		Default: dflt(nil), Metavar: "N", Help: "Also show the previous N school days (default from config: 0)."})
	opt(&argparse.Action{Flags: []string{"--days-forward"}, Type: nonNeg, TypeName: "_non_negative_int",
		Default: dflt(nil), Metavar: "N", Help: "Show today plus the next N school days (default from " +
			"config: 14). Weekends and holidays don't count."})
	boolOpt("Count --days-back/--days-forward in calendar days instead of school days.", "--calendar-days")

	dates_ := ap.AddGroup("date shortcuts", "Pick the window directly (instead of --days-back/--days-forward).")
	when := ap.AddMutex()
	add(&argparse.Action{Flags: []string{"--today"}, Kind: argparse.StoreTrue, Help: "Only today."}, dates_, when)
	add(&argparse.Action{Flags: []string{"--tomorrow"}, Kind: argparse.StoreTrue,
		Help: "Tomorrow, or the next school day if tomorrow has no lessons."}, dates_, when)
	add(&argparse.Action{Flags: []string{"--next"}, Kind: argparse.StoreTrue,
		Help: "Today while school isn't over yet, otherwise the next school day."}, dates_, when)
	add(&argparse.Action{Flags: []string{"--week"}, Kind: argparse.StoreTrue, Help: "This week (Mon-Sun)."}, dates_, when)
	add(&argparse.Action{Flags: []string{"--next-week"}, Kind: argparse.StoreTrue, Help: "Next week (Mon-Sun)."}, dates_, when)
	add(&argparse.Action{Flags: []string{"--date"}, TypeName: "_date_arg", Metavar: "DATE",
		Type: func(s string) (any, error) {
			d, err := dates.ParseDate(s, today())
			if err != nil {
				return nil, typeErr(err)
			}
			return d, nil
		}, Help: "A specific day: YYYY-MM-DD, DD.MM.YYYY or DD.MM."}, dates_, when)
	daySpec := func(s string) (any, error) {
		if _, err := dates.ParseDaySpec(s, today()); err != nil {
			return nil, typeErr(err)
		}
		return s, nil
	}
	add(&argparse.Action{Flags: []string{"--from"}, Dest: "from_", Type: daySpec, TypeName: "_day_spec_arg",
		Metavar: "DAY", Help: "Start of the window: a date, today/tomorrow, or a weekday (mon..sun, mo..so; this week)."},
		dates_, nil)
	add(&argparse.Action{Flags: []string{"--to"}, Type: daySpec, TypeName: "_day_spec_arg", Metavar: "DAY",
		Help: "End of the window (same formats). A weekday that would be before --from means next week's. " +
			"Without --from: from today."}, dates_, nil)
	opt(&argparse.Action{Flags: []string{"-s", "--short"}, Kind: argparse.BooleanOptional, Default: dflt(false),
		Help: "Print a compact per-day overview (JSON is still written, unless --no-json)."})
	questions := ap.AddGroup("questions", "Answer one question about a day (DAY: today (default), "+
		"tomorrow, next, a date or a weekday) and print only that.")
	ask := ap.AddMutex()
	queryDay := func(s string) (any, error) {
		if _, _, err := dayinfo.QueryDay(s, today()); err != nil {
			return nil, typeErr(err)
		}
		return s, nil
	}
	for _, q := range [][2]string{{"--start", "When does school start"}, {"--end", "When does school end"},
		{"--free", "Free periods between lessons"}} {
		add(&argparse.Action{Flags: []string{q[0]}, Dest: q[0][2:] + "_q", Optional: true, Const: "today",
			Type: queryDay, TypeName: "_query_day_arg", Metavar: "DAY", Default: dflt(nil),
			Help: q[1] + " on DAY? Cancelled/removed lessons don't count."}, questions, ask)
	}
	opt(&argparse.Action{Flags: []string{"--format"}, Choices: []string{"text", "json", "waybar"},
		Default: dflt("text"), Help: "Answer format for --start/--end/--free and --now; 'waybar' " +
			"(only with --now) prints a Waybar custom-module JSON."})
	boolOpt("Show the current and the next lesson (the next school day's first lesson after school). "+
		"Use --max-age for status bars.", "--now")
	boolOpt("Only print what changed since the last --changes run (cancellations, substitutions, room "+
		"changes, new exams/homework); exit code 10 if anything did.", "--changes")
	boolOpt("With --changes: also send each change as a desktop notification.", "--notify")
	opt(&argparse.Action{Flags: []string{"--live"}, Optional: true, Const: live.DefaultInterval,
		TypeName: "_live_interval_arg", Type: func(s string) (any, error) {
			n, err := live.ParseInterval(s)
			if err != nil {
				return nil, typeErr(err)
			}
			return n, nil
		}, Default: dflt(nil), Metavar: "INTERVAL",
		Help: fmt.Sprintf("Keep running and redraw the output every INTERVAL (default %s, at least %ds) "+
			"until Ctrl-C. Without a view option it shows the -s overview; with --format json/waybar one "+
			"line is printed per refresh.", live.DefaultInterval, live.MinInterval)})
	boolOpt("With --now: print nothing (Waybar: empty text) when no lesson is running, so a status bar "+
		"module hides.", "--idle-empty")
	opt(&argparse.Action{Flags: []string{"-t", "--tests", "--exams"}, Dest: "tests", Kind: argparse.BooleanOptional,
		Default: dflt(false), Help: "Only show tests/exams: all upcoming ones until the end of the school " +
			"year, or those in the window given with --days-forward, --from, …."})
	opt(&argparse.Action{Flags: []string{"-H", "--homework"}, Kind: argparse.BooleanOptional, Default: dflt(false),
		Help: "Only show homework: all of this school year, or those due in the window given with " +
			"--days-forward, --from, …. Combinable with --tests."})
	opt(&argparse.Action{Flags: []string{"-A", "--absences"}, Kind: argparse.BooleanOptional, Default: dflt(false),
		Help: "Only show absences with totals (days, lessons, not excused): all of this school year, or " +
			"those in the window given with --days-back, --from, …. Combinable with --tests and --homework."})
	boolOpt("Only show the upcoming holidays with a countdown (days and school days until they start); "+
		"with --next only the next one. No extra request. Combinable with --tests, --homework and --absences.",
		"--holidays")
	subjects := func(s string) (any, error) {
		l, err := filters.ParseSubjects(s)
		if err != nil {
			return nil, typeErr(err)
		}
		return l, nil
	}
	opt(&argparse.Action{Flags: []string{"--only"}, Type: subjects, TypeName: "_subjects_arg",
		Kind: argparse.Extend, Default: dflt(nil), Metavar: "SUBJ",
		Help: "Only show these subjects (short or long name, any case, comma-separated, e.g. MATH,ENG) in " +
			"the timetable views, --tests, --homework and '--json -'."})
	opt(&argparse.Action{Flags: []string{"--except"}, Dest: "except_", Type: subjects, TypeName: "_subjects_arg",
		Kind: argparse.Extend, Default: dflt(nil), Metavar: "SUBJ", Help: "Hide these subjects (same format as --only)."})
	boolOpt("Show full subject, teacher and room names instead of the short codes (day view, --oneline, "+
		"--table, --tests, --homework).", "--long")
	opt(&argparse.Action{Flags: []string{"--who"}, Metavar: "CODE", Default: dflt(nil),
		Help: "Look up what a short code (or a name) stands for: subject, teacher, room or class, from " +
			"the cached data or the school's room/class lists."})
	boolOpt("Print one line per day instead of the day view (* changed, ~X~ cancelled/removed, ! exam).", "--oneline")
	boolOpt("Print a week grid (days as columns, periods as rows) instead of the day view.", "--table")
	opt(&argparse.Action{Flags: []string{"--color"}, Choices: []string{"auto", "always", "never"},
		Default: dflt("auto"), Help: "Colors in the day view: 'auto' (default: only on a terminal, " +
			"respects NO_COLOR), 'always' (e.g. for less -R) or 'never'."})
	opt(&argparse.Action{Flags: []string{"--lang"}, Choices: config.ViewLanguages, Default: dflt(nil),
		Help: "Language of the day view, --oneline, --table and --legend (status labels, weekday names). " +
			"Default: \"language\" in config.json, else en."})
	boolOpt("Print what the colors and markers in the day view mean.", "--legend")
	boolOpt("Never fetch: answer from the data cached by the last run.", "--offline")
	opt(&argparse.Action{Flags: []string{"--max-age"}, TypeName: "_duration_arg", Type: func(s string) (any, error) {
		n, err := cache.ParseDuration(&s)
		if err != nil {
			return nil, typeErr(err)
		}
		return n, nil
	}, Default: dflt(nil), Metavar: "DURATION", Help: "Use the cached data if it's younger than this " +
		"(e.g. 90s, 10m, 2h) and covers the request; otherwise fetch."})
	opt(&argparse.Action{Flags: []string{"-v", "--verbose"}, Kind: argparse.BooleanOptional, Default: dflt(false),
		Help: "Debug logging."})
	return ap
}

// Args is the merged namespace with the derived fields of _parse_args.
type Args struct {
	ns             *argparse.Namespace
	DefaultArgs    []string
	DefaultsSource string
	Query          *[2]string // (what, day)
	Sections       bool
	WindowGiven    bool
	Window         *[2]pydate.Date
}

// Get returns a dest's value.
func (a *Args) Get(dest string) any { return a.ns.Get(dest) }

// Str returns a string dest ("" for None).
func (a *Args) Str(dest string) string { s, _ := a.ns.Get(dest).(string); return s }

// Bool is the truthiness of a dest.
func (a *Args) Bool(dest string) bool { return truthy(a.ns.Get(dest)) }

// IsSet reports whether a dest is not None.
func (a *Args) IsSet(dest string) bool { return a.ns.Get(dest) != nil }

// Int returns an int dest (0 for None).
func (a *Args) Int(dest string) int { n, _ := a.ns.Get(dest).(int); return n }

// List returns a list dest.
func (a *Args) List(dest string) []string { l, _ := a.ns.Get(dest).([]string); return l }

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int:
		return x != 0
	case []string:
		return len(x) > 0
	case pydate.Date:
		return true
	}
	return true
}

// layout is _layout: "oneline", "table", "days" (-s) or "".
func (a *Args) layout() string {
	switch {
	case a.Bool("oneline"):
		return "oneline"
	case a.Bool("table"):
		return "table"
	case a.Bool("short"):
		return "days"
	}
	return ""
}

// usageError is ap.error(message).
type usageError struct{ text string }

func (e *usageError) Error() string { return e.text }

// exitError ends the program with a code after printing out (help, version).
type exitError struct {
	code   int
	stdout string
}

func (e *exitError) Error() string { return "exit" }

// crashError is an exception Python doesn't catch (a traceback, exit 1).
type crashError struct{ class, msg string }

func (e *crashError) Error() string { return e.class + ": " + e.msg }

func (r *runner) parseArgs(argv []string) (*Args, error) {
	today := func() pydate.Date { return r.now().Date() }
	ap := buildParser(false, r.paths, today)
	fail := func(msg string) error { return &usageError{ap.UsageError(msg)} }
	defaultArgs, source, err := r.loadDefaultArgs(argv)
	if err != nil {
		return nil, err
	}
	if defaultArgs == nil && source == "" {
		source = "default_args"
	}
	for _, arg := range defaultArgs {
		head, _, _ := strings.Cut(arg, "=")
		for _, n := range NotInDefaults {
			if head == n {
				return nil, fail("default_args (" + source + "): " + arg + " can't be used there")
			}
		}
	}
	merged, err := buildParser(false, r.paths, today).Parse(defaultArgs)
	if err != nil {
		if ex, ok := err.(*argparse.Exit); ok {
			return nil, &exitError{0, ex.Stdout}
		}
		return nil, fail("default_args (" + source + "): " + err.Error())
	}
	sp := buildParser(true, r.paths, today)
	explicit, err := sp.Parse(argv)
	if err != nil {
		if ex, ok := err.(*argparse.Exit); ok {
			return nil, &exitError{0, ex.Stdout}
		}
		return nil, &usageError{sp.UsageError(err.Error())}
	}
	plain := func() *argparse.Namespace { ns, _ := buildParser(false, r.paths, today).Parse(nil); return ns }
	hasAny := func(dests []string) bool {
		for _, d := range dests {
			if explicit.Has(d) {
				return true
			}
		}
		return false
	}
	if hasAny(WindowDests) {
		p := plain()
		for _, d := range WindowDests {
			merged.Set(d, p.Get(d))
		}
	}
	for _, k := range explicit.Keys() {
		merged.Set(k, explicit.Get(k))
	}
	if merged.Get("json") == "-" {
		given := false
		for _, d := range JSONStdoutConflicts {
			if v := explicit.Get(d); explicit.Has(d) && v != nil && v != false {
				given = true
			}
		}
		if given || explicit.Has("live") {
			return nil, fail("--json - can't be combined with -s, --oneline, --table, --legend, " +
				"--start/--end/--free, --now, --changes or --live")
		}
		p := plain()
		for _, d := range JSONStdoutConflicts {
			merged.Set(d, p.Get(d))
		}
	}
	a := &Args{ns: merged, DefaultArgs: defaultArgs, DefaultsSource: source}
	shortcut := a.Bool("today") || a.Bool("tomorrow") || a.Bool("next") || a.Bool("week") ||
		a.Bool("next_week") || a.Bool("date")
	fromTo := a.IsSet("from_") || a.IsSet("to")
	days := a.IsSet("days_back") || a.IsSet("days_forward")
	if (shortcut || fromTo) && days {
		return nil, fail("date shortcuts can't be combined with --days-back/--days-forward")
	}
	if fromTo && shortcut {
		return nil, fail("--from/--to can't be combined with other date shortcuts")
	}
	if a.Bool("oneline") && a.Bool("table") {
		return nil, fail("--oneline and --table can't be combined")
	}
	for _, what := range []string{"start", "end", "free"} {
		if v := a.Get(what + "_q"); v != nil {
			a.Query = &[2]string{what, v.(string)}
			break
		}
	}
	if a.Query != nil && (shortcut || fromTo || days) {
		return nil, fail("--start/--end/--free can't be combined with other date options")
	}
	a.Sections = a.Bool("tests") || a.Bool("homework") || a.Bool("absences") || a.Bool("holidays")
	if a.Sections && (a.Query != nil || a.Bool("oneline") || a.Bool("table")) {
		return nil, fail("--tests/--homework/--absences/--holidays can't be combined with " +
			"--start/--end/--free, --oneline or --table")
	}
	a.WindowGiven = shortcut || fromTo || days
	if a.Bool("now") && (a.WindowGiven || a.Query != nil || a.Sections || a.Bool("oneline") || a.Bool("table")) {
		return nil, fail("--now can't be combined with date options, questions, --tests, " +
			"--homework, --absences, --holidays, --oneline or --table")
	}
	if a.Str("format") == "waybar" && !a.Bool("now") {
		return nil, fail("--format waybar only works with --now")
	}
	if a.Bool("changes") && (a.Query != nil || a.Bool("now") || a.Sections || a.Bool("oneline") || a.Bool("table")) {
		return nil, fail("--changes can't be combined with questions, --now, --tests, " +
			"--homework, --absences, --holidays, --oneline or --table")
	}
	if a.IsSet("who") && (a.layout() != "" || a.Query != nil || a.Bool("now") || a.Bool("changes") ||
		a.Sections || a.Get("json") == "-" || a.IsSet("live") || a.Bool("legend")) {
		return nil, fail("--who can't be combined with views, questions, --now, --changes, " +
			"--live, --legend or '--json -'")
	}
	if a.Bool("long") && (a.Query != nil || a.Bool("now") || a.Bool("changes")) {
		return nil, fail("--long can't be combined with --start/--end/--free, --now or --changes")
	}
	if (a.Bool("only") || a.Bool("except_")) && (a.Query != nil || a.Bool("now") || a.Bool("changes")) {
		return nil, fail("--only/--except can't be combined with --start/--end/--free, --now or --changes")
	}
	if a.Bool("notify") && !a.Bool("changes") {
		return nil, fail("--notify only works with --changes")
	}
	if a.IsSet("live") && a.Bool("changes") {
		return nil, fail("--live can't be combined with --changes (use the systemd timer instead)")
	}
	if a.IsSet("live") && !(a.layout() != "" || a.Query != nil || a.Bool("now") || a.Sections) {
		merged.Set("short", true)
	}
	if fromTo {
		var from, to *string
		if a.IsSet("from_") {
			s := a.Str("from_")
			from = &s
		}
		if a.IsSet("to") {
			s := a.Str("to")
			to = &s
		}
		s, e, err := dates.ResolveFromTo(from, to, today())
		if err != nil {
			return nil, fail(err.Error())
		}
		a.Window = &[2]pydate.Date{s, e}
	}
	return a, nil
}

// loadDefaultArgs is _load_default_args: UNTIS_DEFAULT_ARGS wins over
// "default_args" in the config file (--config is honoured).
func (r *runner) loadDefaultArgs(argv []string) ([]string, string, error) {
	if env, ok := r.env.Getenv("UNTIS_DEFAULT_ARGS"); ok {
		l, err := pytext.ShlexSplit(env)
		if err != nil {
			return nil, "", &crashError{"ValueError", err.Error()}
		}
		return l, "UNTIS_DEFAULT_ARGS", nil
	}
	pre := argparse.New("untis", "", "", nil, false)
	pre.Add(&argparse.Action{Flags: []string{"--config"}, Default: r.paths.DefaultConfigPath}, nil, nil)
	ns, _, err := pre.ParseKnown(argv)
	if err != nil {
		return nil, "", &usageError{pre.UsageError(err.Error())}
	}
	path := config.PyPath(ns.Get("config").(string))
	data, err := r.readFile(path)
	if err != nil {
		return []string{}, path, nil
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		return []string{}, path, nil
	}
	o, _ := v.(*pyjson.Object)
	raw := o.Get("default_args")
	if raw == nil {
		return []string{}, path, nil
	}
	if s, ok := raw.(string); ok {
		l, err := pytext.ShlexSplit(s)
		if err != nil {
			return nil, "", &crashError{"ValueError", err.Error()}
		}
		return l, path, nil
	}
	if l, ok := raw.([]pyjson.Value); ok {
		out := []string{}
		for _, x := range l {
			s, ok := x.(string)
			if !ok {
				out = nil
				break
			}
			out = append(out, s)
		}
		if out != nil {
			return out, path, nil
		}
	}
	ap := buildParser(false, r.paths, func() pydate.Date { return r.now().Date() })
	return nil, "", &usageError{ap.UsageError("\"default_args\" in " + path + " must be a list of strings or a string")}
}
