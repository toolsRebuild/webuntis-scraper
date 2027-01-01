// Package untis is the untis command line tool as a Go library.
//
// Programs that want WebUntis data without shipping (and finding) a
// separate untis binary import this package: it runs the very same code
// as the untis command, in-process, with the same options, output, exit
// codes and files (config, credentials, session and cache in the usual
// places). Two ways to use it:
//
//   - [Run] takes untis arguments and returns what the command would have
//     printed, for anything the command line can do.
//   - [Fetch], [Who], [SearchSchools] and [Login] cover the common tasks
//     with typed results and a classified [*Error].
//
// The package is safe for concurrent use; runs are serialised.
package untis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/cli"
)

// Version of the untis code in this package.
const Version = cli.Version

// Exit codes of the untis command.
const (
	ExitOK       = 0
	ExitError    = cli.ExitError
	ExitConfig   = cli.ExitConfig // also: usage errors, untis init problems
	ExitLogin    = cli.ExitLogin
	ExitNetwork  = cli.ExitNetwork
	ExitNoSchool = cli.ExitNoSchool
	ExitNotFound = cli.ExitNotFound
	ExitAborted  = cli.ExitAborted
)

// Result is what one run printed and its exit code.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// Runner runs untis with its environment. The zero value uses the
// process environment, the real clock and net/http's default transport.
type Runner struct {
	// HTTP carries every request to WebUntis (nil: http.DefaultTransport).
	HTTP http.RoundTripper
	// Getenv looks up environment variables (nil: os.LookupEnv). They
	// decide where config, credentials and cache live (HOME, XDG_*,
	// UNTIS_*), as for the command.
	Getenv func(string) (string, bool)
	// Now is the wall clock (nil: time.Now).
	Now func() time.Time
}

// Default is the Runner of the package-level functions.
var Default = &Runner{}

// The command keeps a little package state (the help formatter's width),
// so runs do not overlap.
var mu sync.Mutex

// Run runs untis with args (without the program name), e.g.
// []string{"--json", "-", "--today"} or []string{"init", "--search", "x", "--list"},
// with stdin as standard input. It returns what the command printed and
// its exit code; err is only set when ctx ended the run (network requests
// are cancelled with it).
func Run(ctx context.Context, args []string, stdin []byte) (Result, error) {
	return Default.Run(ctx, args, stdin)
}

// Run is the package-level [Run] with r's environment.
func (r *Runner) Run(ctx context.Context, args []string, stdin []byte) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	var stdout, stderr bytes.Buffer
	getenv, now, rt := r.Getenv, r.Now, r.HTTP
	if getenv == nil {
		getenv = os.LookupEnv
	}
	if now == nil {
		now = time.Now
	}
	if rt == nil {
		rt = http.DefaultTransport
	}
	env := cli.Env{
		Args:        append([]string(nil), args...),
		Stdin:       bytes.NewReader(stdin),
		Stdout:      &stdout,
		Stderr:      &stderr,
		Getenv:      getenv,
		Now:         now,
		HTTP:        ctxTransport{ctx: ctx, next: rt},
		MinInterval: 300 * time.Millisecond,
		LookPath:    func(string) (string, error) { return "", errors.New("not available in the library") },
		Sleep:       func(time.Duration) bool { return false },
		AskSecret:   func(string) (string, error) { return "", errors.New("no terminal: pass the password on stdin") },
	}
	mu.Lock()
	code := cli.Main(env)
	mu.Unlock()
	res := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), ExitCode: code}
	return res, ctx.Err()
}

// ctxTransport ties every request to the run's context, so cancelling it
// stops the run's network traffic.
type ctxTransport struct {
	ctx  context.Context
	next http.RoundTripper
}

func (t ctxTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancel(req.Context())
	// Not cancelled when RoundTrip returns: the body is read afterwards.
	context.AfterFunc(t.ctx, cancel)
	return t.next.RoundTrip(req.WithContext(ctx))
}

// --- typed API ----------------------------------------------------------------

// Kind classifies an [*Error].
type Kind string

const (
	KindConfig      Kind = "config"      // missing or broken config, bad option
	KindLogin       Kind = "login"       // WebUntis rejected the login
	KindUnreachable Kind = "unreachable" // network or WebUntis error
	KindNoSchool    Kind = "no-school"   // no lessons that day
	KindNotFound    Kind = "not-found"   // --who without a match
	KindBadRequest  Kind = "bad-request" // init: bad URL, ambiguous school, missing input
	KindCancelled   Kind = "cancelled"   // the context ended the run
	KindInternal    Kind = "internal"    // anything else
)

// Error is a failed run: its kind, the command's own message and the exit code.
type Error struct {
	Kind     Kind
	Msg      string
	ExitCode int
}

func (e *Error) Error() string { return e.Msg }

// KindOf returns the kind of err, KindInternal for other errors.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return KindCancelled
	}
	return KindInternal
}

// Options are the command line options every call shares.
type Options struct {
	// ConfigPath and EnvPath are --config and --env; empty uses the defaults.
	ConfigPath string
	EnvPath    string
	// Transport is --transport: "auto", "http" or "browser" (the browser
	// transport is not part of the Go version and fails with KindConfig).
	Transport string
	// MaxAge answers from the cache if it is younger, e.g. "5m" (--max-age).
	MaxAge string
	// Offline answers only from the cache (--offline).
	Offline bool
	// Extra arguments, appended as given.
	Extra []string
}

func (o Options) common() []string {
	var args []string
	if o.ConfigPath != "" {
		args = append(args, "--config", o.ConfigPath)
	}
	if o.EnvPath != "" {
		args = append(args, "--env", o.EnvPath)
	}
	if o.Transport != "" {
		args = append(args, "--transport", o.Transport)
	}
	return args
}

// FetchArgs are the arguments [Fetch] passes: --json - --from … --to …
func (o Options) FetchArgs(from, to time.Time) []string {
	args := append(o.common(), "--json", "-", "--from", from.Format("2006-01-02"), "--to", to.Format("2006-01-02"))
	if o.Offline {
		args = append(args, "--offline")
	} else if o.MaxAge != "" {
		args = append(args, "--max-age", o.MaxAge)
	}
	return append(args, o.Extra...)
}

// Fetch returns the JSON payload of `untis --json -` for the days from..to
// (inclusive): meta, timetable, exams, homework, absences, messages.
func Fetch(ctx context.Context, o Options, from, to time.Time) (json.RawMessage, error) {
	return Default.Fetch(ctx, o, from, to)
}

// Fetch is the package-level [Fetch] with r's environment.
func (r *Runner) Fetch(ctx context.Context, o Options, from, to time.Time) (json.RawMessage, error) {
	res, err := r.call(ctx, o.FetchArgs(from, to), nil, false)
	if err != nil {
		return nil, err
	}
	if !json.Valid(res.Stdout) {
		return nil, &Error{Kind: KindInternal, Msg: "untis --json printed no valid JSON"}
	}
	return bytes.TrimSpace(res.Stdout), nil
}

// Lookup is one line of `untis --who CODE`.
type Lookup struct {
	Code string `json:"code"`
	Kind string `json:"kind"` // subject, teacher, room or class
	Name string `json:"name"`
}

var whoLine = regexp.MustCompile(`^(\S+)\s{2,}(subject|teacher|room|class)\s{2,}(.*)$`)

// Who explains a short code (subject, teacher, room or class) like
// `untis --who CODE`; no match is a KindNotFound error.
func Who(ctx context.Context, o Options, code string) ([]Lookup, error) {
	return Default.Who(ctx, o, code)
}

// Who is the package-level [Who] with r's environment.
func (r *Runner) Who(ctx context.Context, o Options, code string) ([]Lookup, error) {
	args := append(o.common(), "--who", code)
	if o.Offline {
		args = append(args, "--offline")
	}
	res, err := r.call(ctx, args, nil, false)
	if err != nil {
		return nil, err
	}
	out := []Lookup{}
	for _, l := range strings.Split(string(res.Stdout), "\n") {
		if m := whoLine.FindStringSubmatch(strings.TrimRight(l, "\r")); m != nil {
			out = append(out, Lookup{Code: m[1], Kind: m[2], Name: strings.TrimSpace(m[3])})
		}
	}
	return out, nil
}

// School is one result of [SearchSchools] (`untis init --search NAME --list`).
type School struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Server  string `json:"server"`
	School  string `json:"school"`
	// URL is the school's login page, for [Account].URL.
	URL string `json:"url"`
}

// SearchSchools asks WebUntis's public school search (no login needed).
// Too many matches is a KindBadRequest error.
func SearchSchools(ctx context.Context, query string) ([]School, error) {
	return Default.SearchSchools(ctx, query)
}

// SearchSchools is the package-level [SearchSchools] with r's environment.
func (r *Runner) SearchSchools(ctx context.Context, query string) ([]School, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, &Error{Kind: KindBadRequest, Msg: "type the name or town of your school", ExitCode: ExitConfig}
	}
	res, err := r.call(ctx, []string{"init", "--search", query, "--list"}, nil, true)
	if err != nil {
		return nil, err
	}
	schools := []School{}
	if err := json.Unmarshal(res.Stdout, &schools); err != nil {
		return nil, &Error{Kind: KindInternal, Msg: "unexpected output of untis init --list: " + err.Error()}
	}
	return schools, nil
}

// Account is what [Login] sets up.
type Account struct {
	// URL is any WebUntis page of the school, e.g. School.URL.
	URL      string
	Username string
	Password string
	// MobileKey is the Untis Mobile key (or the QR code's untis:// link);
	// if set, it is used and saved instead of the password.
	MobileKey string
	// Dir is where config.json and .env go; empty uses the default
	// (~/.config/untis).
	Dir string
}

// Login is `untis init --url URL --username NAME --force`: it tests the
// login (nothing is saved when WebUntis rejects it), then writes
// config.json and .env (mode 600). It returns "Name, role" of the account.
func Login(ctx context.Context, a Account) (string, error) {
	return Default.Login(ctx, a)
}

// Login is the package-level [Login] with r's environment.
func (r *Runner) Login(ctx context.Context, a Account) (string, error) {
	a.URL, a.Username = strings.TrimSpace(a.URL), strings.TrimSpace(a.Username)
	secret, what := a.Password, "password"
	if a.MobileKey != "" {
		secret, what = a.MobileKey, "mobile key"
	}
	switch {
	case a.URL == "":
		return "", &Error{Kind: KindBadRequest, Msg: "choose your school first", ExitCode: ExitConfig}
	case a.Username == "" || secret == "":
		return "", &Error{Kind: KindBadRequest, Msg: "username and " + what + " are required", ExitCode: ExitConfig}
	case strings.ContainsAny(secret, "\r\n"):
		return "", &Error{Kind: KindBadRequest, Msg: "the " + what + " must not contain line breaks", ExitCode: ExitConfig}
	}
	args := []string{"init", "--url", a.URL, "--username", a.Username, "--force"}
	if a.MobileKey != "" {
		args = append(args, "--mobile-key")
	}
	if a.Dir != "" {
		args = append(args, "--dir", a.Dir)
	}
	res, err := r.call(ctx, args, []byte(secret+"\n"), true)
	if err != nil {
		return "", err
	}
	for _, l := range strings.Split(string(res.Stdout), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "✓ logged in ("); ok {
			return strings.TrimSuffix(rest, ")"), nil
		}
	}
	return "", nil
}

// call runs args and turns a failed run into an *Error.
func (r *Runner) call(ctx context.Context, args []string, stdin []byte, init bool) (Result, error) {
	res, err := r.Run(ctx, args, stdin)
	if err != nil {
		return res, &Error{Kind: KindCancelled, Msg: "untis did not finish: " + err.Error(), ExitCode: res.ExitCode}
	}
	if res.ExitCode == ExitOK {
		return res, nil
	}
	return res, ErrorOf(res, init)
}

// ErrorOf classifies a failed run of the command (or of `untis init` when
// init is set) by its exit code and takes the command's last message.
func ErrorOf(res Result, init bool) *Error {
	// untis init prints its problems on stdout, everything else on stderr.
	msg := ""
	if init {
		msg = lastLine(res.Stdout)
	}
	if msg == "" {
		msg = lastLine(res.Stderr)
	}
	for _, p := range []string{"untis init: ", "untis: ", "error: "} {
		msg = strings.TrimPrefix(msg, p)
	}
	kind := KindInternal
	switch res.ExitCode {
	case ExitConfig:
		kind = KindConfig
		if init {
			kind = KindBadRequest
		}
	case ExitLogin:
		kind = KindLogin
	case ExitNetwork:
		kind = KindUnreachable
	case ExitNoSchool:
		kind = KindNoSchool
	case ExitNotFound:
		kind = KindNotFound
	case ExitAborted:
		kind = KindCancelled
	}
	if msg == "" {
		msg = "untis failed with exit code " + strconv.Itoa(res.ExitCode)
	}
	return &Error{Kind: kind, Msg: msg, ExitCode: res.ExitCode}
}

// lastLine is the last non-empty line that is not a log line.
func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l != "" && !logLine.MatchString(l) {
			return l
		}
	}
	return ""
}

var logLine = regexp.MustCompile(`^\d\d:\d\d:\d\d \[[A-Z]+ *\] [\w.]+: `)
