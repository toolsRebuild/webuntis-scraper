// Package config is config.py: the settings from config.json and .env.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/privacy"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// Transports and view languages.
var (
	Transports    = []string{"auto", "http", "browser"}
	ViewLanguages = []string{"en", "de"}
)

// DefaultKeepJSON is how many timestamped JSON files are kept by default.
const DefaultKeepJSON = 20

// DefaultUserAgent is the browser user agent sent with every request.
const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) " +
	"Chrome/124.0.0.0 Safari/537.36"

// DefaultLocale is ScraperConfig.locale's default.
const DefaultLocale = "de-DE"

// ConfigError is raised when the configuration is missing or incomplete.
type ConfigError struct{ Msg string }

func (e *ConfigError) Error() string { return e.Msg }

// PyClass names the Python exception.
func (e *ConfigError) PyClass() string { return "ConfigError" }

// ValueError is a Python ValueError with its message.
type ValueError struct{ Msg string }

func (e *ValueError) Error() string { return e.Msg }

// PyClass names the Python exception.
func (e *ValueError) PyClass() string { return "ValueError" }

// Paths are the module-level path constants of config.py. The Go port
// behaves like an installed package: everything lives in the XDG dirs.
type Paths struct {
	XDGConfigDir, XDGDataDir string
	ConfigDir, DataDir       string
	DefaultConfigPath        string
	DefaultEnvPath           string
	SessionsDir, OutDir      string
	LogsDir, CacheDir        string
	CachePath, StateDir      string
	ChangesPath              string
}

// PyPath normalises a path like str(pathlib.Path(p)): repeated and
// trailing slashes and "." components go, ".." stays.
func PyPath(p string) string {
	if p == "" {
		return "."
	}
	abs := strings.HasPrefix(p, "/")
	var parts []string
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." {
			continue
		}
		parts = append(parts, s)
	}
	out := strings.Join(parts, "/")
	if abs {
		if strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///") {
			return "//" + out
		}
		return "/" + out
	}
	if out == "" {
		return "."
	}
	return out
}

// Join joins path elements like pathlib's "/" operator.
func Join(base string, elems ...string) string {
	out := base
	for _, e := range elems {
		if strings.HasPrefix(e, "/") {
			out = e
		} else {
			out = out + "/" + e
		}
	}
	return PyPath(out)
}

// NewPaths computes the paths from the environment (getenv) and HOME.
func NewPaths(getenv func(string) string) Paths {
	home := getenv("HOME")
	xdg := func(v, fallback string) string {
		base := getenv(v)
		if base == "" {
			base = Join(home, fallback)
		}
		return Join(base, "untis")
	}
	p := Paths{XDGConfigDir: xdg("XDG_CONFIG_HOME", ".config"),
		XDGDataDir: xdg("XDG_DATA_HOME", ".local/share")}
	p.ConfigDir, p.DataDir = p.XDGConfigDir, p.XDGDataDir
	p.DefaultConfigPath = Join(p.ConfigDir, "config.json")
	p.DefaultEnvPath = Join(p.ConfigDir, ".env")
	p.SessionsDir = Join(p.DataDir, "sessions")
	p.OutDir = Join(p.DataDir, "out")
	p.LogsDir = Join(p.DataDir, "logs")
	p.CacheDir = Join(p.DataDir, "cache")
	p.CachePath = Join(p.CacheDir, "last.json")
	p.StateDir = Join(p.DataDir, "state")
	p.ChangesPath = Join(p.StateDir, "changes.json")
	return p
}

// ScraperConfig mirrors the Python dataclass.
type ScraperConfig struct {
	Server, School    string
	BaseURL, LoginURL string
	Username          string
	Password          string
	// MobileKey is the Untis Mobile key, used instead of the password.
	MobileKey string

	DaysBack, DaysForward int
	// Set by the CLI date shortcuts; HasStart/HasEnd say whether they are set.
	StartDate, EndDate  pydate.Date
	HasStart, HasEnd    bool
	PickDay             string // "tomorrow" | "next" | ""
	CalendarDays        bool
	UntilSchoolYearEnd  bool
	FromSchoolYearStart bool
	HomeworkByDueDate   bool
	ScrapeTimetable     bool
	ScrapeExams         bool
	ScrapeHomework      bool
	ScrapeAbsences      bool
	ScrapeMessages      bool
	ScrapeHolidays      bool
	Transport           string
	transportRaw        pyjson.Value
	BrowserNoSandbox    bool
	DefaultArgs         pyjson.Value
	Language            string
	languageRaw         pyjson.Value
	Headless            bool
	SlowMoMS, TimeoutMS int
	Locale, Timezone    string
	UserAgent           string
	Viewport            pyjson.Value
	OutputDir           string
	PrettyJSON          bool
	IncludeRaw          bool
	WriteJSON           bool
	KeepJSON            *int // nil: keep all
	StorageStatePath    string
}

// Defaults returns ScraperConfig() for the given paths.
func Defaults(p Paths) *ScraperConfig {
	keep := DefaultKeepJSON
	return &ScraperConfig{
		DaysForward: 14, ScrapeTimetable: true, ScrapeExams: true, ScrapeHomework: true,
		ScrapeAbsences: true, ScrapeMessages: true, Transport: "auto", Language: "en",
		Headless: true, TimeoutMS: 45000, Locale: DefaultLocale, Timezone: "Europe/Berlin",
		UserAgent: DefaultUserAgent,
		Viewport:  pyjson.Obj("width", int64(1440), "height", int64(900)),
		OutputDir: p.OutDir, PrettyJSON: true, WriteJSON: true, KeepJSON: &keep,
		StorageStatePath: Join(p.SessionsDir, "storage_state.json"),
	}
}

// Scrape reports whether module ("timetable", "exams", …) is enabled.
func (c *ScraperConfig) Scrape(module string) bool {
	switch module {
	case "timetable":
		return c.ScrapeTimetable
	case "exams":
		return c.ScrapeExams
	case "homework":
		return c.ScrapeHomework
	case "absences":
		return c.ScrapeAbsences
	case "messages":
		return c.ScrapeMessages
	case "holidays":
		return c.ScrapeHolidays
	}
	return false
}

// DerivedURLs sets base_url and login_url from server and school.
func (c *ScraperConfig) DerivedURLs() {
	if c.Server != "" && c.School != "" {
		c.BaseURL = "https://" + c.Server + ".webuntis.com"
		c.LoginURL = c.BaseURL + "/WebUntis/?school=" + c.School + "#/basic/login"
	}
}

// ResolveLanguage maps a "language"/--lang value to "en" or "de".
func ResolveLanguage(value pyjson.Value, locale string) (string, error) {
	text := pytext.Lower(pytext.Strip(pyjson.Str(pyjson.Or(value, "en"))))
	if text == "auto" {
		lang := pytext.Lower(strings.Split(strings.ReplaceAll(locale, "_", "-"), "-")[0])
		if slices.Contains(ViewLanguages, lang) {
			return lang, nil
		}
		return "en", nil
	}
	if !slices.Contains(ViewLanguages, text) {
		return "", &ValueError{fmt.Sprintf("must be one of %s or auto, not %s",
			strings.Join(ViewLanguages, ", "), pyjson.Repr(value))}
	}
	return text, nil
}

// ParseKeep parses a "keep the last N JSON files" value: a whole number
// >= 0 or "all" (nil). Errors are ValueErrors.
func ParseKeep(value pyjson.Value) (*int, error) {
	if s, ok := value.(string); ok && pytext.Lower(pytext.Strip(s)) == "all" {
		return nil, nil
	}
	var n int64
	switch x := value.(type) {
	case int64:
		n = x
	case string:
		if !pytext.IsDigit(strings.TrimLeft(pytext.Strip(x), "-")) {
			return nil, &ValueError{fmt.Sprintf("must be a number or 'all', not %s", pyjson.Repr(value))}
		}
		v, ok := pytext.ParseInt(x)
		if !ok {
			return nil, &ValueError{"invalid literal for int() with base 10: " + pyjson.Repr(x)}
		}
		n = v
	default:
		return nil, &ValueError{fmt.Sprintf("must be a number or 'all', not %s", pyjson.Repr(value))}
	}
	if n < 0 {
		return nil, &ValueError{fmt.Sprintf("must be 0 or more, not %d", n)}
	}
	k := int(n)
	return &k, nil
}

// CoerceBool is _coerce_bool.
func CoerceBool(value pyjson.Value, def bool) bool {
	switch x := value.(type) {
	case bool:
		return x
	case string:
		switch pytext.Lower(pytext.Strip(x)) {
		case "1", "true", "yes", "on":
			return true
		}
		return false
	case int64, float64:
		return pyjson.Truthy(x)
	}
	return def
}

// PyInt is int(v) for the config's int keys; ok is false on TypeError /
// ValueError.
func PyInt(v pyjson.Value) (int, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case string:
		n, ok := pytext.ParseInt(x)
		return int(n), ok
	}
	return 0, false
}

// LoadJSON is _load_json: {} when the file is missing, not an object or
// not valid JSON (the latter two are logged).
func LoadJSON(path string, log logx.Named) (*pyjson.Object, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return pyjson.NewObject(), nil
	}
	if err != nil {
		return nil, err
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		log.Errorf("Invalid JSON in %s: %s", path, err)
		return pyjson.NewObject(), nil
	}
	o, ok := v.(*pyjson.Object)
	if !ok {
		log.Warnf("Config file %s is not a JSON object, ignoring", path)
		return pyjson.NewObject(), nil
	}
	return o, nil
}

var envAliases = map[string]string{"UNTIS_SERVER": "server", "UNTIS_SCHOOL": "school",
	"UNTIS_USERNAME": "username", "UNTIS_PASSWORD": "password",
	"UNTIS_MOBILE_KEY": "mobile_key"}

var boolFields = []string{"headless", "pretty_json", "include_raw", "scrape_timetable",
	"scrape_exams", "scrape_homework", "scrape_absences", "scrape_messages",
	"scrape_holidays", "calendar_days", "browser_no_sandbox", "write_json"}

func (c *ScraperConfig) boolField(name string) *bool {
	switch name {
	case "headless":
		return &c.Headless
	case "pretty_json":
		return &c.PrettyJSON
	case "include_raw":
		return &c.IncludeRaw
	case "scrape_timetable":
		return &c.ScrapeTimetable
	case "scrape_exams":
		return &c.ScrapeExams
	case "scrape_homework":
		return &c.ScrapeHomework
	case "scrape_absences":
		return &c.ScrapeAbsences
	case "scrape_messages":
		return &c.ScrapeMessages
	case "scrape_holidays":
		return &c.ScrapeHolidays
	case "calendar_days":
		return &c.CalendarDays
	case "browser_no_sandbox":
		return &c.BrowserNoSandbox
	case "write_json":
		return &c.WriteJSON
	case "until_school_year_end":
		return &c.UntilSchoolYearEnd
	case "from_school_year_start":
		return &c.FromSchoolYearStart
	case "homework_by_due_date":
		return &c.HomeworkByDueDate
	}
	return nil
}

func (c *ScraperConfig) intField(name string) *int {
	switch name {
	case "days_back":
		return &c.DaysBack
	case "days_forward":
		return &c.DaysForward
	case "slow_mo_ms":
		return &c.SlowMoMS
	case "timeout_ms":
		return &c.TimeoutMS
	}
	return nil
}

func (c *ScraperConfig) strField(name string) *string {
	switch name {
	case "server":
		return &c.Server
	case "school":
		return &c.School
	case "base_url":
		return &c.BaseURL
	case "login_url":
		return &c.LoginURL
	case "username":
		return &c.Username
	case "password":
		return &c.Password
	case "mobile_key":
		return &c.MobileKey
	case "transport":
		return &c.Transport
	case "language":
		return &c.Language
	case "locale":
		return &c.Locale
	case "timezone":
		return &c.Timezone
	case "user_agent":
		return &c.UserAgent
	case "output_dir":
		return &c.OutputDir
	case "storage_state_path":
		return &c.StorageStatePath
	case "pick_day":
		return &c.PickDay
	}
	return nil
}

// Set assigns one config key from config.json or .env as load_config does.
func (c *ScraperConfig) set(key string, v pyjson.Value, log logx.Named) error {
	name := key
	if alias, ok := envAliases[key]; ok {
		name = alias
	}
	if slices.Contains(boolFields, name) {
		p := c.boolField(name)
		*p = CoerceBool(v, *p)
		return nil
	}
	if p := c.intField(name); p != nil {
		n, ok := PyInt(v)
		if !ok {
			log.Warnf("Config key %s=%s is not an int, ignoring", key, pyjson.Repr(v))
			return nil
		}
		*p = n
		return nil
	}
	switch name {
	case "keep_json":
		k, err := ParseKeep(v)
		if err != nil {
			return &ConfigError{"keep_json " + err.Error()}
		}
		c.KeepJSON = k
		return nil
	case "default_args":
		c.DefaultArgs = v
		return nil
	case "viewport":
		c.Viewport = v
		return nil
	case "until_school_year_end", "from_school_year_start", "homework_by_due_date":
		*c.boolField(name) = pyjson.Truthy(v)
		return nil
	case "transport":
		c.transportRaw = v
	case "language":
		c.languageRaw = v
	}
	if p := c.strField(name); p != nil {
		if s, ok := v.(string); ok {
			*p = s
		} else {
			*p = pyjson.Str(v)
		}
		return nil
	}
	log.Debugf("Unknown config key: %s", key)
	return nil
}

// Env is what load_config needs from the process.
type Env struct {
	Paths   Paths
	Environ func(string) (string, bool)
	Log     *logx.Logger
}

// Load is load_config(config_path, env_path): config.json, then .env
// (which wins), validated; the data dirs are made private.
func Load(configPath, envPath string, env Env) (*ScraperConfig, error) {
	log := env.Log.Named("untis.config")
	cfg := Defaults(env.Paths)
	jsonData, err := LoadJSON(configPath, log)
	if err != nil {
		return nil, err
	}
	merged := jsonData.Copy()
	if data, err := os.ReadFile(envPath); err == nil {
		vals := DotenvValues(string(data), env.Environ, func(line int) {
			env.Log.Named("dotenv.main").Warnf(
				"python-dotenv could not parse statement starting at line %d", line)
		})
		merged.Update(vals)
	} else if !errors.Is(err, os.ErrNotExist) {
		if fi, serr := os.Stat(envPath); serr == nil && !fi.IsDir() {
			return nil, err
		}
	}
	for _, k := range merged.Keys() {
		v := merged.Get(k)
		if v == nil || v == "" {
			continue
		}
		if err := cfg.set(k, v, log); err != nil {
			return nil, err
		}
	}
	cfg.DerivedURLs()
	if cfg.DaysBack < 0 {
		return nil, &ConfigError{fmt.Sprintf("days_back must be 0 or more, not %d", cfg.DaysBack)}
	}
	if cfg.DaysForward < 0 {
		return nil, &ConfigError{fmt.Sprintf("days_forward must be 0 or more, not %d", cfg.DaysForward)}
	}
	langValue := pyjson.Value(cfg.Language)
	if cfg.languageRaw != nil {
		langValue = cfg.languageRaw
	}
	lang, err := ResolveLanguage(langValue, cfg.Locale)
	if err != nil {
		return nil, &ConfigError{"language " + err.Error()}
	}
	cfg.Language = lang
	if !slices.Contains(Transports, cfg.Transport) || (cfg.transportRaw != nil && !isStr(cfg.transportRaw)) {
		raw := pyjson.Value(cfg.Transport)
		if cfg.transportRaw != nil {
			raw = cfg.transportRaw
		}
		return nil, &ConfigError{fmt.Sprintf("transport must be one of %s, not %s",
			strings.Join(Transports, ", "), pyjson.Repr(raw))}
	}
	if !filepath.IsAbs(cfg.OutputDir) {
		cfg.OutputDir = Join(env.Paths.DataDir, cfg.OutputDir)
	}
	if cfg.Server == "" || cfg.School == "" {
		return nil, &ConfigError{fmt.Sprintf("server and school must be set in %s or %s "+
			"(see config.example.json)", configPath, envPath)}
	}
	if cfg.Username != "" && cfg.Password == "" && cfg.MobileKey == "" {
		log.Warnf("Username is set (%s) but password is empty — check UNTIS_PASSWORD in .env",
			pyjson.StrRepr(cfg.Username))
	} else if cfg.Username == "" && cfg.MobileKey != "" {
		log.Warnf("Mobile key is set but username is empty")
	} else if cfg.Username == "" && cfg.Password != "" {
		log.Warnf("Password is set but username is empty")
	}
	if err := secureDataDirs(cfg, envPath, env.Paths, log); err != nil {
		return nil, err
	}
	login := "<MISSING>"
	if cfg.MobileKey != "" {
		login = "mobile key"
	} else if cfg.Password != "" {
		login = "password"
	}
	user := cfg.Username
	if user == "" {
		user = "<empty>"
	}
	log.Infof("Config loaded: server=%s school=%s user=%s login=%s days_back=%d days_forward=%d",
		cfg.Server, cfg.School, user, login, cfg.DaysBack, cfg.DaysForward)
	return cfg, nil
}

func isStr(v pyjson.Value) bool { _, ok := v.(string); return ok }

func secureDataDirs(cfg *ScraperConfig, envPath string, p Paths, log logx.Named) error {
	for _, d := range []string{p.SessionsDir, p.LogsDir, p.CacheDir, p.StateDir} {
		if err := privacy.EnsurePrivateDir(d); err != nil {
			return err
		}
		if _, err := privacy.TightenDir(d); err != nil {
			return err
		}
	}
	out := cfg.OutputDir
	if sameFile(out, p.OutDir) {
		if err := privacy.EnsurePrivateDir(out); err != nil {
			return err
		}
		if _, err := privacy.TightenDir(out); err != nil {
			return err
		}
	} else if err := os.MkdirAll(out, 0o777); err != nil {
		return err
	}
	if err := privacy.MakePrivate(cfg.StorageStatePath); err != nil {
		return err
	}
	if privacy.IsReadableByOthers(envPath) {
		log.Warnf("%s is readable by other users; run: chmod 600 %s", envPath, envPath)
	}
	return nil
}

// sameFile compares Path(a).resolve() == Path(b).resolve().
func sameFile(a, b string) bool {
	ra, err1 := filepath.Abs(a)
	rb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	if x, err := filepath.EvalSymlinks(ra); err == nil {
		ra = x
	}
	if x, err := filepath.EvalSymlinks(rb); err == nil {
		rb = x
	}
	return ra == rb
}
