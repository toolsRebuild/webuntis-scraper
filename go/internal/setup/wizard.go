// Package setup is setup_wizard.py and school_picker.py: `untis init`.
package setup

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/argparse"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/client"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/mobilekey"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/privacy"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// SchoolSearchURL is WebUntis's public school search.
const SchoolSearchURL = "https://mobile.webuntis.com/ms/schoolquery2"

const webuntisDomain = ".webuntis.com"

// Exit codes of `untis init`.
const (
	ExitOK      = 0
	ExitUsage   = 2
	ExitLogin   = 3
	ExitNetwork = 4
	ExitAborted = 130
)

// SetupError is a problem the user has to fix.
type SetupError struct{ Msg string }

func (e *SetupError) Error() string { return e.Msg }

// PyClass names the Python exception.
func (e *SetupError) PyClass() string { return "SetupError" }

// HTTPStatusError is httpx.HTTPStatusError from raise_for_status().
type HTTPStatusError struct{ Msg string }

func (e *HTTPStatusError) Error() string { return e.Msg }

// ParseWebUntisURL returns (server, school) of a WebUntis URL; school is
// nil when the URL doesn't contain it.
func ParseWebUntisURL(raw string) (string, pyjson.Value, error) {
	text := pytext.Strip(raw)
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	host, query, fragment := "", "", ""
	if u, err := url.Parse(text); err == nil {
		host, query, fragment = strings.ToLower(u.Hostname()), u.RawQuery, u.Fragment
		if u.RawFragment != "" {
			fragment = u.RawFragment
		}
	}
	if !strings.HasSuffix(host, webuntisDomain) || host == strings.TrimPrefix(webuntisDomain, ".") {
		return "", nil, &SetupError{fmt.Sprintf("not a WebUntis school URL: %s (expected https://<server>.webuntis.com/…)", pyjson.StrRepr(raw))}
	}
	server := strings.TrimSuffix(host, webuntisDomain)
	_, fragQuery, _ := strings.Cut(fragment, "?")
	for _, q := range []string{query, fragQuery} {
		if v := firstNonBlank(q, "school"); v != "" {
			return server, v, nil
		}
	}
	return server, nil, nil
}

// firstNonBlank is parse_qs(query).get(key)[0].strip() (blank values dropped).
func firstNonBlank(query, key string) string {
	for _, pair := range strings.Split(query, "&") {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		dk, err1 := url.QueryUnescape(k)
		dv, err2 := url.QueryUnescape(v)
		if err1 != nil || err2 != nil || dk != key || dv == "" {
			continue
		}
		return pytext.Strip(dv)
	}
	return ""
}

// SearchSchools asks WebUntis's public school search.
func SearchSchools(term string, rt http.RoundTripper) ([]*pyjson.Object, error) {
	body := pyjson.Obj("id", "untis-init", "method", "searchSchool",
		"params", []pyjson.Value{pyjson.Obj("search", term)}, "jsonrpc", "2.0")
	req, err := http.NewRequest("POST", SchoolSearchURL, strings.NewReader(pyjson.Dumps(body, pyjson.Compact)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", config.DefaultUserAgent)
	c := &http.Client{Transport: rt, Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		var te *client.TransportError
		if errors.As(err, &te) {
			return nil, te
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			return nil, &client.TransportError{Kind: "ConnectError", Msg: ue.Err.Error()}
		}
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &client.TransportError{Kind: "ReadError", Msg: err.Error()}
	}
	if resp.StatusCode >= 400 || (resp.StatusCode >= 100 && resp.StatusCode < 200) || (resp.StatusCode >= 300 && resp.StatusCode < 400) {
		return nil, statusError(resp)
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		return nil, &config.ValueError{Msg: err.Error()}
	}
	o := pyjson.AsObject(v)
	if e := o.Get("error"); pyjson.Truthy(e) {
		msg := e
		if eo, ok := e.(*pyjson.Object); ok {
			if m, ok := eo.Lookup("message"); ok {
				msg = m
			}
		}
		if strings.Contains(pyjson.Str(msg), "too many") {
			return nil, &SetupError{fmt.Sprintf("too many schools match %s; be more specific", pyjson.StrRepr(term))}
		}
		return nil, &SetupError{"school search failed: " + pyjson.Str(msg)}
	}
	var out []*pyjson.Object
	for _, s := range o.GetObj("result").GetList("schools") {
		out = append(out, pyjson.AsObject(s))
	}
	return out, nil
}

func statusError(resp *http.Response) error {
	code := resp.StatusCode
	kind := map[int]string{1: "Informational response", 3: "Redirect response", 4: "Client error",
		5: "Server error"}[code/100]
	if kind == "" {
		kind = "Invalid status code"
	}
	msg := fmt.Sprintf("%s '%d %s' for url '%s'", kind, code, http.StatusText(code), resp.Request.URL)
	if code/100 == 3 {
		msg += fmt.Sprintf("\nRedirect location: '%s'", resp.Header.Get("Location"))
	}
	msg += fmt.Sprintf("\nFor more information check: https://developer.mozilla.org/en-US/docs/Web/HTTP/Status/%d", code)
	return &HTTPStatusError{msg}
}

// SchoolsOnServer keeps the search results of one server.
func SchoolsOnServer(schools []*pyjson.Object, server string) []*pyjson.Object {
	host := server + webuntisDomain
	var out []*pyjson.Object
	for _, s := range schools {
		if pytext.Lower(pyjson.OrStr(s.Get("server"))) == host {
			out = append(out, s)
		}
	}
	return out
}

// DescribeSchool is "Name (address)".
func DescribeSchool(s *pyjson.Object) string {
	out := pyjson.Str(pyjson.Or(s.Get("displayName"), s.Get("loginName")))
	if where := pyjson.OrStr(s.Get("address")); where != "" {
		out += " (" + where + ")"
	}
	return out
}

// SchoolTarget is (server, school) of a search result.
func SchoolTarget(chosen *pyjson.Object) (string, pyjson.Value, error) {
	server := pytext.Lower(pyjson.OrStr(chosen.Get("server")))
	if !strings.HasSuffix(server, webuntisDomain) {
		return "", nil, &SetupError{"unexpected server in the search result: " + pyjson.Repr(chosen.Get("server"))}
	}
	return strings.TrimSuffix(server, webuntisDomain), chosen.Get("loginName"), nil
}

// UpdateConfig writes server/school/username into config.json, keeping
// all other keys.
func UpdateConfig(dir, server string, school pyjson.Value, username string) (string, error) {
	path := config.Join(dir, "config.json")
	data := pyjson.NewObject()
	if raw, err := os.ReadFile(path); err == nil {
		v, err := pyjson.Loads(raw)
		if err != nil {
			return "", &SetupError{path + " isn't valid JSON; fix or remove it first"}
		}
		if o, ok := v.(*pyjson.Object); ok {
			data = o
		}
	}
	data.Set("server", server)
	data.Set("school", school)
	data.Set("username", username)
	return path, privacy.WritePrivateText(path, pyjson.Dumps(data, pyjson.Pretty)+"\n")
}

// The secrets `untis init` can save in .env.
const (
	passwordVar  = "UNTIS_PASSWORD"
	mobileKeyVar = "UNTIS_MOBILE_KEY"
)

// UpdateEnv sets name (UNTIS_PASSWORD or UNTIS_MOBILE_KEY) in .env (mode
// 600), keeping other lines. The other one of the two is removed: only one
// is used, and with the key the password shouldn't stay on disk.
func UpdateEnv(dir, secret, name string) (string, error) {
	path := config.Join(dir, ".env")
	var lines []string
	if raw, err := os.ReadFile(path); err == nil {
		for _, l := range pytext.Splitlines(string(raw)) {
			s := pytext.Strip(l)
			if !strings.HasPrefix(s, passwordVar+"=") && !strings.HasPrefix(s, mobileKeyVar+"=") {
				lines = append(lines, l)
			}
		}
	}
	quoted := `"` + strings.ReplaceAll(strings.ReplaceAll(secret, `\`, `\\`), `"`, `\"`) + `"`
	lines = append(lines, name+"="+quoted)
	return path, privacy.WritePrivateText(path, strings.Join(lines, "\n")+"\n")
}

// VerifyLogin logs in once over plain HTTP with a throwaway session file
// and returns "<name>, <role>". With a mobileKey the password is unused.
func VerifyLogin(server string, school pyjson.Value, username, password, mobileKey string, rt http.RoundTripper, log *logx.Logger) (string, error) {
	tmp, err := os.MkdirTemp("", "untis-init-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	cfg := config.Defaults(config.NewPaths(func(string) string { return "" }))
	cfg.Server, cfg.School, cfg.Username, cfg.Password = server, pyjson.Str(school), username, password
	cfg.MobileKey = mobileKey
	cfg.Transport, cfg.StorageStatePath = "http", config.Join(tmp, "state.json")
	cfg.DerivedURLs()
	c := client.New(cfg, client.Options{HTTP: rt, Log: log, MinInterval: 300 * time.Millisecond})
	defer c.Close()
	if err := c.Login(false); err != nil {
		return "", err
	}
	role := strings.ToLower(c.ResourceType())
	if role == "" {
		role = "user"
	}
	return c.UserDisplay() + ", " + role, nil
}

// Parser is `untis init`'s argument parser.
func Parser(xdgConfigDir string) *argparse.Parser {
	p := argparse.New("untis init", "Set up ~/.config/untis/config.json and .env from any WebUntis URL "+
		"of your school. The login is tested before anything is saved.", "", nil, true)
	add := func(a *argparse.Action) { p.Add(a, nil, nil) }
	add(&argparse.Action{Flags: []string{"--url"}, Default: argparse.NoDefault,
		Help: "Any WebUntis page of your school (non-interactive)."})
	add(&argparse.Action{Flags: []string{"--search"}, Metavar: "NAME", Default: argparse.NoDefault,
		Help: "Find the school by name instead of a URL."})
	add(&argparse.Action{Flags: []string{"--username"}, Default: argparse.NoDefault,
		Help: "Your WebUntis username (non-interactive). The password is then read from stdin."})
	add(&argparse.Action{Flags: []string{"--mobile-key"}, Kind: argparse.StoreTrue, Default: argparse.NoDefault,
		Help: "Log in with the Untis Mobile key instead of the password: the key or untis:// link " +
			"of the QR code in your WebUntis profile (Data access)."})
	add(&argparse.Action{Flags: []string{"--dir"}, Default: xdgConfigDir, TypeName: "Path",
		Type: func(s string) (any, error) { return config.PyPath(s), nil },
		Help: "Where to write config.json and .env (default: " + xdgConfigDir + ")."})
	add(&argparse.Action{Flags: []string{"--force"}, Kind: argparse.StoreTrue, Default: argparse.NoDefault,
		Help: "Overwrite server/school/username of an existing config without asking."})
	add(&argparse.Action{Flags: []string{"--no-verify"}, Kind: argparse.StoreTrue, Default: argparse.NoDefault,
		Help: "Save without testing the login (e.g. for 2FA/SSO accounts)."})
	add(&argparse.Action{Flags: []string{"--list"}, Kind: argparse.StoreTrue, Default: argparse.NoDefault,
		Help: "With --search: print the matching schools as JSON and exit, without changing " +
			"anything (for scripts and GUIs)."})
	return p
}

// IO is everything `untis init` reads and writes (injectable for tests).
type IO struct {
	// Ask prints a prompt and reads a line (input()); io.EOF at the end.
	Ask func(prompt string) (string, error)
	// AskSecret reads the password or key without echo (getpass).
	AskSecret func(prompt string) (string, error)
	// ReadStdinLine reads the password from a non-terminal stdin.
	ReadStdinLine func() string
	StdinIsTTY    bool
	Out           func(line string)
	Stdout        io.Writer
	Stderr        io.Writer
	Search        SearchFunc
	Verify        func(server string, school pyjson.Value, username, password, mobileKey string) (string, error)
	// Pick is the live school search; nil when not on a terminal.
	Pick         func(search SearchFunc, query string) (string, pyjson.Value, error)
	XDGConfigDir string
}

func strArg(ns *argparse.Namespace, dest string) string { s, _ := ns.Get(dest).(string); return s }

// Run is the `untis init` command; it returns the exit code.
func Run(argv []string, x IO) int {
	p := Parser(x.XDGConfigDir)
	ns, err := p.Parse(argv)
	if err != nil {
		var exit *argparse.Exit
		if errors.As(err, &exit) {
			fmt.Fprint(x.Stdout, exit.Stdout)
			return 0
		}
		fmt.Fprint(x.Stderr, p.UsageError(err.Error()))
		return 2
	}
	urlArg, search, username := strArg(ns, "url"), strArg(ns, "search"), strArg(ns, "username")
	dir := strArg(ns, "dir")
	force, noVerify := ns.Get("force") == true, ns.Get("no_verify") == true
	useKey := ns.Get("mobile_key") == true
	interactive := (urlArg == "" && search == "") || username == ""
	var code int
	if ns.Get("list") == true {
		code, err = list(x, search)
	} else {
		code, err = run(x, urlArg, search, username, dir, force, noVerify, useKey, interactive)
	}
	if err == nil {
		return code
	}
	var se *SetupError
	var le *client.LoginError
	var we *client.WebUntisError
	var te *client.TransportError
	var he *HTTPStatusError
	switch {
	case errors.As(err, &se):
		x.Out("untis init: " + se.Msg)
		return ExitUsage
	case errors.As(err, &le):
		hint := " (for 2FA/SSO accounts add --no-verify)"
		if useKey {
			hint = ""
		}
		x.Out("untis init: login failed: " + strings.TrimRight(le.Msg, ".") + ". Nothing was saved" + hint + ".")
		return ExitLogin
	case errors.As(err, &we), errors.As(err, &te), errors.As(err, &he):
		x.Out("untis init: couldn't reach WebUntis: " + err.Error() + ". Nothing was saved.")
		return ExitNetwork
	case errors.Is(err, ErrCancelled), errors.Is(err, io.EOF):
		x.Out("\nAborted, nothing was saved.")
		return ExitAborted
	}
	x.Out("untis init: " + err.Error())
	return 1
}

func run(x IO, urlArg, search, username, dir string, force, noVerify, useKey, interactive bool) (int, error) {
	kind := ""
	var value pyjson.Value
	if x.Pick != nil && urlArg == "" && !(search != "" && username != "") {
		if search == "" {
			x.Out("Type the name or town of your school (or paste a WebUntis URL):")
		}
		var err error
		if kind, value, err = x.Pick(x.Search, search); err != nil {
			return 0, err
		}
	}
	var server string
	var school pyjson.Value
	var err error
	switch {
	case kind == "school":
		server, school, err = SchoolTarget(pyjson.AsObject(value))
	case search != "" && kind == "":
		server, school, err = pickFromSearch(search, x, interactive && username == "")
	default:
		u := urlArg
		if kind == "url" {
			u = pyjson.AsString(value)
		} else if u == "" {
			if u, err = x.Ask("Paste any WebUntis URL of your school: "); err != nil {
				return 0, err
			}
		}
		if server, school, err = ParseWebUntisURL(u); err == nil && school == nil {
			var found []*pyjson.Object
			if found, err = x.Search(server); err == nil {
				matches := SchoolsOnServer(found, server)
				if len(matches) != 1 {
					err = &SetupError{fmt.Sprintf("couldn't tell which school on %s%s you mean (%d found); "+
						"paste the login page URL (with ?school=) or use --search NAME", server, webuntisDomain, len(matches))}
				} else {
					school = matches[0].Get("loginName")
				}
			}
		}
	}
	if err != nil {
		return 0, err
	}
	x.Out("→ server: " + server + "   school: " + pyjson.Str(school))
	configPath := config.Join(dir, "config.json")
	if _, statErr := os.Stat(configPath); statErr == nil && !force {
		if !interactive {
			return 0, &SetupError{configPath + " already exists; use --force to update it"}
		}
		ans, err := x.Ask(configPath + " exists. Update server/school/username? [y/N] ")
		if err != nil {
			return 0, err
		}
		switch pytext.Lower(pytext.Strip(ans)) {
		case "y", "yes", "j", "ja":
		default:
			x.Out("Nothing changed.")
			return ExitOK, nil
		}
	}
	user, prompt, envVar := username, "Password: ", passwordVar
	askUser := func() error {
		if user != "" {
			return nil
		}
		a, err := x.Ask("Username: ")
		user = pytext.Strip(a)
		return err
	}
	if useKey { // the link may contain the username, so ask for that later
		prompt, envVar = "Untis Mobile key or untis:// link (stays hidden, then Enter): ", mobileKeyVar
	} else if err := askUser(); err != nil {
		return 0, err
	}
	var secret string
	if username != "" && !x.StdinIsTTY {
		secret = strings.TrimRight(x.ReadStdinLine(), "\n")
	} else if secret, err = x.AskSecret(prompt); err != nil {
		return 0, err
	}
	password, key := secret, ""
	if useKey {
		var keyUser string
		if secret, keyUser, err = mobilekey.Parse(secret); err != nil {
			return 0, &SetupError{err.Error()}
		}
		x.Out(fmt.Sprintf("✓ key read (%d characters)", len([]rune(secret))))
		password, key = "", secret
		if user == "" {
			user = keyUser
		}
		if err := askUser(); err != nil {
			return 0, err
		}
	}
	if user == "" || secret == "" {
		what := "password"
		if useKey {
			what = "Untis Mobile key"
		}
		return 0, &SetupError{"username and " + what + " are required"}
	}
	if !noVerify {
		x.Out("Testing login…")
		who, err := x.Verify(server, school, user, password, key)
		if err != nil {
			return 0, err
		}
		x.Out("✓ logged in (" + who + ")")
	}
	if err := privacy.EnsurePrivateDir(dir); err != nil {
		return 0, err
	}
	if _, err := UpdateConfig(dir, server, school, user); err != nil {
		return 0, err
	}
	if _, err := UpdateEnv(dir, secret, envVar); err != nil {
		return 0, err
	}
	x.Out("Saved to " + dir + "/ (config.json, .env with mode 600). Try: untis -s --today")
	return ExitOK, nil
}

// list is `untis init --search NAME --list`.
func list(x IO, search string) (int, error) {
	if search == "" {
		return 0, &SetupError{"--list needs --search NAME"}
	}
	schools, err := x.Search(search)
	if err != nil {
		return 0, err
	}
	found := []pyjson.Value{}
	for _, s := range schools {
		if e := SchoolEntry(s); e != nil {
			found = append(found, e)
		}
	}
	x.Out(pyjson.Dumps(found, pyjson.Pretty))
	return ExitOK, nil
}

// SchoolEntry is a search result as `untis init --list` prints it, nil if
// unusable. "url" is the login page, ready for `untis init --url`.
func SchoolEntry(s *pyjson.Object) *pyjson.Object {
	server, school, err := SchoolTarget(s)
	if err != nil || !pyjson.Truthy(school) {
		return nil
	}
	name := s.Get("displayName")
	if !pyjson.Truthy(name) {
		name = school
	}
	address := s.Get("address")
	if !pyjson.Truthy(address) {
		address = ""
	}
	return pyjson.Obj("name", name, "address", address, "server", server, "school", school,
		"url", "https://"+server+webuntisDomain+"/WebUntis/?school="+QuoteAll(pyjson.Str(school)))
}

// QuoteAll is urllib.parse.quote(s, safe=""): every byte of the UTF-8
// encoding except letters, digits and "_.-~" is percent-encoded.
func QuoteAll(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9',
			c == '_', c == '.', c == '-', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

func pickFromSearch(term string, x IO, interactive bool) (string, pyjson.Value, error) {
	schools, err := x.Search(term)
	if err != nil {
		return "", nil, err
	}
	if len(schools) == 0 {
		return "", nil, &SetupError{"no school found for " + pyjson.StrRepr(term)}
	}
	chosen := schools[0]
	if len(schools) > 1 {
		if !interactive {
			var names []string
			for _, s := range schools[:min(5, len(schools))] {
				names = append(names, DescribeSchool(s))
			}
			return "", nil, &SetupError{fmt.Sprintf("%d schools match %s (%s…); be more specific",
				len(schools), pyjson.StrRepr(term), strings.Join(names, "; "))}
		}
		for i, s := range schools[:min(20, len(schools))] {
			x.Out(fmt.Sprintf("  %2d. %s", i+1, DescribeSchool(s)))
		}
		ans, err := x.Ask("Which one? [number] ")
		if err != nil {
			return "", nil, err
		}
		choice := pytext.Strip(ans)
		n, ok := pytext.ParseInt(choice)
		if !pytext.IsDigit(choice) || !ok || n < 1 || int(n) > min(len(schools), 20) {
			return "", nil, &SetupError{"no school selected"}
		}
		chosen = schools[n-1]
	}
	return SchoolTarget(chosen)
}
