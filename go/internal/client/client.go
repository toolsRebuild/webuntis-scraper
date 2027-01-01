package client

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pydate"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// API paths.
const (
	JSONRPCPath = "/WebUntis/jsonrpc.do"
	APIBase     = "/WebUntis/api"
	RESTBase    = "/WebUntis/api/rest/view/v1"
	TokenPath   = "/WebUntis/api/token/new"
)

// WebUntisError is raised when WebUntis returns an error or auth fails.
type WebUntisError struct{ Msg string }

func (e *WebUntisError) Error() string { return e.Msg }

// PyClass names the Python exception.
func (e *WebUntisError) PyClass() string { return "WebUntisError" }

// LoginError is raised when no logged-in session could be established
// (a WebUntisError in Python).
type LoginError struct{ Msg string }

func (e *LoginError) Error() string { return e.Msg }

// PyClass names the Python exception.
func (e *LoginError) PyClass() string { return "LoginError" }

// BrowserUnavailableError is returned where the Python version would
// start Chromium through Playwright. The Go port has no browser
// transport, so it behaves like the Python version on a machine without
// Playwright's Chromium (see PORTING.md). Reason says why a browser was
// needed (for -v logs).
type BrowserUnavailableError struct{ Reason string }

func (e *BrowserUnavailableError) Error() string {
	return "Executable doesn't exist (no browser transport in the Go version; " + e.Reason + ")"
}

type authError struct {
	msg         string
	interactive bool
}

// AuthErrors maps JSON-RPC error codes to messages.
var AuthErrors = map[int64]authError{
	-1: {"Invalid username or password", false}, -2: {"Account is locked / too many attempts", false},
	-3: {"Login not yet started or already ended", false}, -4: {"Invalid school", false},
	-5: {"Invalid client", false}, -6: {"Wrong user agent", false},
	-7: {"OTP required (2FA) — complete login in the browser", true},
	-8: {"Captcha required — complete login in the browser", true},
	-9: {"No OTP secret set on account", false}, -10: {"School not active / not allowed", false},
	-50: {"Server temporarily unavailable", true}, -100: {"Network error", true},
	-200: {"Session expired", true}, -1010: {"Login not possible (maintenance)", true},
	-8504: {"Bad credentials", false}, -8509: {"No permission for this method", false},
	-32601: {"Method not found", false},
}

// ToUntisDate is int(d.strftime("%Y%m%d")).
func ToUntisDate(d pydate.Date) int64 {
	return int64(d.Year()*10000 + d.Month()*100 + d.Day())
}

// Week is one (start, end) of Weeks.
type Week struct{ Start, End pydate.Date }

// Weeks splits start..end into Monday..Sunday chunks (clamped).
func Weeks(start, end pydate.Date) []Week {
	if end.Before(start) {
		start, end = end, start
	}
	var out []Week
	for cur := start; !cur.After(end); {
		monday := cur.AddDays(-cur.Weekday())
		sunday := monday.AddDays(6)
		out = append(out, Week{pydate.MaxDate(monday, start), pydate.MinDate(sunday, end)})
		cur = monday.AddDays(7)
	}
	return out
}

func isB64(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
}

// DecodeJWTClaims returns the (unverified) claims of a JWT, or nil.
func DecodeJWTClaims(token string) *pyjson.Object {
	parts := strings.Split(pytext.Strip(token), ".")
	if len(parts) != 3 {
		return nil
	}
	var b strings.Builder
	for _, r := range parts[1] {
		if r == '=' {
			break
		}
		if isB64(r) {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s)%4 == 1 {
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		return nil
	}
	return pyjson.AsObject(v)
}

// TimeGrid returns the school's periods from /app/data as [{"start", "end"}].
func TimeGrid(app *pyjson.Object) []pyjson.Value {
	units := slices.Clone(app.GetObj("currentSchoolYear").GetObj("timeGrid").GetList("units"))
	key := func(v pyjson.Value) float64 {
		return pyjson.ToFloat(pyjson.Or(pyjson.AsObject(v).Get("startTime"), int64(0)))
	}
	slices.SortStableFunc(units, func(a, b pyjson.Value) int {
		ka, kb := key(a), key(b)
		switch {
		case ka < kb:
			return -1
		case ka > kb:
			return 1
		}
		return 0
	})
	out := []pyjson.Value{}
	f := func(v pyjson.Value) string {
		n := int64(pyjson.ToFloat(v))
		return fmt.Sprintf("%02d:%02d", n/100, n%100)
	}
	for _, uv := range units {
		u := pyjson.AsObject(uv)
		if u.Get("startTime") != nil && u.Get("endTime") != nil {
			out = append(out, pyjson.Obj("start", f(u.Get("startTime")), "end", f(u.Get("endTime"))))
		}
	}
	return out
}

// WithReasons fills an absence's empty reason from absenceReasons.
func WithReasons(absences, reasons []pyjson.Value) []pyjson.Value {
	type named struct {
		id   pyjson.Value
		name pyjson.Value
	}
	var names []named
	for _, r := range reasons {
		o, ok := r.(*pyjson.Object)
		if !ok {
			continue
		}
		n := pyjson.Or(o.Get("name"), o.Get("longName"))
		replaced := false
		for i := range names {
			if pyjson.Equal(names[i].id, o.Get("id")) {
				names[i].name, replaced = n, true
			}
		}
		if !replaced {
			names = append(names, named{o.Get("id"), n})
		}
	}
	lookup := func(id pyjson.Value) pyjson.Value {
		for _, n := range names {
			if pyjson.Equal(n.id, id) {
				return n.name
			}
		}
		return nil
	}
	out := []pyjson.Value{}
	for _, av := range absences {
		ab := pyjson.AsObject(av)
		if ab != nil && !pyjson.Truthy(ab.Get("reason")) && pyjson.Truthy(lookup(ab.Get("reasonId"))) {
			c := ab.Copy()
			c.Set("reason", lookup(ab.Get("reasonId")))
			av = c
		}
		out = append(out, av)
	}
	return out
}

// SchoolYearBound is the first ("start") or last ("end") day of the
// current school year, if present.
func SchoolYearBound(app *pyjson.Object, which string) (pydate.Date, bool) {
	v := app.GetObj("currentSchoolYear").GetObj("dateRange").Get(which)
	if !pyjson.Truthy(v) {
		return pydate.Date{}, false
	}
	d, err := pydate.FromISO(pyjson.Str(v))
	if err != nil {
		return pydate.Date{}, false
	}
	return d, true
}

// Options configure a Client.
type Options struct {
	// HTTP is the http.RoundTripper (nil: the default transport).
	HTTP http.RoundTripper
	// Now is the wall clock (cookie expiry).
	Now func() time.Time
	// MinInterval between requests (the server throttles per session).
	MinInterval time.Duration
	Log         *logx.Logger
}

// Client is WebUntisClient over the HTTP transport.
type Client struct {
	cfg           *config.ScraperConfig
	opt           Options
	http          *HTTPTransport
	personID      *int64
	personType    int
	resourceType  string
	userDisplay   string
	token         string
	TimeGrid      []pyjson.Value
	SchoolYearEnd pydate.Date
	HasYearEnd    bool
	YearStart     pydate.Date
	HasYearStart  bool
	Holidays      []pyjson.Value
	loggedIn      bool
	rpcID         int
	lastRequest   time.Time
	log           logx.Named
}

// New creates a client.
func New(cfg *config.ScraperConfig, opt Options) *Client {
	if opt.Log == nil {
		opt.Log = &logx.Logger{}
	}
	return &Client{cfg: cfg, opt: opt, Holidays: []pyjson.Value{}, TimeGrid: []pyjson.Value{},
		log: opt.Log.Named("untis.untis_client")}
}

func (c *Client) transportMode() string {
	if !c.cfg.Headless {
		return "browser"
	}
	return c.cfg.Transport
}

// Login establishes a session (reusing the saved one unless force).
func (c *Client) Login(force bool) error {
	if c.loggedIn && !force {
		return nil
	}
	mode := c.transportMode()
	if c.cfg.MobileKey != "" {
		// The browser login form needs the password, so there's no fallback.
		if mode == "browser" {
			return &LoginError{"the Untis Mobile key doesn't work with the browser; " +
				"use --transport http (without --no-headless)"}
		}
		mode = "http"
	}
	if mode != "browser" {
		err := c.loginHTTP(force)
		if err == nil {
			return nil
		}
		c.closeHTTP(false)
		switch e := err.(type) {
		case *LoginError, *TransportError:
			return err
		case *WebUntisError:
			if mode == "http" {
				return &LoginError{"HTTP login failed: " + e.Msg}
			}
			c.log.Infof("HTTP login not possible (%s); falling back to the browser", e.Msg)
			return &BrowserUnavailableError{"the HTTP login got an unexpected answer (" + e.Msg + ")"}
		}
		return err
	}
	if !c.cfg.Headless {
		return &BrowserUnavailableError{"--no-headless needs it"}
	}
	return &BrowserUnavailableError{"use --transport http"}
}

func (c *Client) loginHTTP(force bool) error {
	c.http = NewHTTPTransport(c.cfg, !force, c.opt.HTTP, c.opt.Now, c.opt.Log.Named("untis.http_transport"))
	if !force {
		ok, err := c.probeSession()
		if err != nil {
			return err
		}
		if ok {
			c.log.Infof("Reusing existing session (HTTP)")
			c.loggedIn = true
			return nil
		}
	}
	var outcome, detail string
	var err error
	if c.cfg.MobileKey != "" {
		outcome, detail, err = c.http.KeyLogin(c.cfg.Username, c.cfg.MobileKey)
		var invalid *config.ValueError
		if errors.As(err, &invalid) {
			return &LoginError{"UNTIS_MOBILE_KEY is " + invalid.Msg}
		}
		if outcome == "rejected" {
			return &LoginError{"WebUntis rejected the Untis Mobile key: " + detail + ". Check the username, " +
				"this computer's clock, and whether the key was reset in your profile"}
		}
	} else {
		outcome, detail, err = c.http.FormLogin(c.cfg.Username, c.cfg.Password)
	}
	if err != nil {
		return err
	}
	if outcome == "rejected" {
		return &LoginError{"WebUntis rejected the username or password. If your account " +
			"uses 2FA or SSO, try --transport browser --no-headless"}
	}
	ok := false
	if outcome == "ok" {
		if ok, err = c.probeSession(); err != nil {
			return err
		}
	}
	if !ok {
		return &WebUntisError{"unexpected login response (" + detail + ")"}
	}
	c.log.Infof("Login successful via HTTP")
	c.loggedIn = true
	return nil
}

func (c *Client) probeSession() (bool, error) {
	if err := c.refreshToken(); err != nil {
		if _, ok := err.(*WebUntisError); ok {
			c.log.Debugf("Session probe failed: %s", err)
			return false, nil
		}
		return false, err
	}
	claims := DecodeJWTClaims(c.token)
	if claims == nil {
		claims = pyjson.NewObject()
	}
	roles := strings.ToUpper(pyjson.OrStr(claims.Get("roles")))
	personID := claims.Get("person_id")
	app, err := c.restGet("/app/data", nil)
	if err != nil {
		if _, ok := err.(*WebUntisError); !ok {
			return false, err
		}
		c.log.Debugf("REST /app/data failed: %s", err)
		app = pyjson.NewObject()
	}
	appObj := pyjson.AsObject(app)
	if appObj == nil {
		appObj = pyjson.NewObject()
	}
	user := appObj.GetObj("user")
	person := user.GetObj("person")
	students := user.GetList("students")
	kind := "STUDENT"
	switch {
	case strings.Contains(roles, "STUDENT"):
	case strings.Contains(roles, "TEACHER"):
		kind = "TEACHER"
	case len(students) > 0:
		first := pyjson.AsObject(students[0])
		personID = first.Get("id")
		person = first
	}
	personID = pyjson.Or(personID, person.Get("id"))
	if !pyjson.Truthy(personID) {
		c.log.Debugf("Session probe: token has no person id (claims=%v)", claims.Keys())
		return false, nil
	}
	var pid int64
	switch x := personID.(type) {
	case int64:
		pid = x
	case float64:
		pid = int64(x)
	case string:
		n, ok := pytext.ParseInt(x)
		if !ok {
			return false, fmt.Errorf("invalid literal for int() with base 10: %s", pyjson.StrRepr(x))
		}
		pid = n
	case bool:
		pid = 1
	}
	c.personID = &pid
	if kind == "TEACHER" {
		c.personType, c.resourceType = 2, "TEACHER"
	} else {
		c.personType, c.resourceType = 5, "STUDENT"
	}
	c.userDisplay = pyjson.OrStr(pyjson.Or(person.Get("displayName"), claims.Get("username")))
	c.TimeGrid = TimeGrid(appObj)
	c.YearStart, c.HasYearStart = SchoolYearBound(appObj, "start")
	c.SchoolYearEnd, c.HasYearEnd = SchoolYearBound(appObj, "end")
	c.Holidays = slices.Clone(appObj.GetList("holidays"))
	if c.Holidays == nil {
		c.Holidays = []pyjson.Value{}
	}
	c.log.Debugf("Session belongs to %s (person_id=%d, type=%s)", c.userDisplay, pid, kind)
	return true, nil
}

func (c *Client) refreshToken() error {
	c.throttle()
	r, err := c.http.Get(c.cfg.BaseURL+TokenPath, nil, "")
	if err != nil {
		return err
	}
	token := pytext.Strip(r.Raw)
	if !r.OK || DecodeJWTClaims(token) == nil {
		c.token = ""
		return &WebUntisError{fmt.Sprintf("No bearer token (HTTP %d); not logged in", r.Status)}
	}
	c.token = token
	return nil
}

func (c *Client) throttle() {
	if c.opt.MinInterval <= 0 {
		return
	}
	if elapsed := time.Since(c.lastRequest); elapsed < c.opt.MinInterval {
		time.Sleep(c.opt.MinInterval - elapsed)
	}
	c.lastRequest = time.Now()
}

func (c *Client) nextID() string {
	c.rpcID++
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("scraper-%d-%s", c.rpcID, hex.EncodeToString(b))
}

func (c *Client) rpc(method string, params *pyjson.Object) (pyjson.Value, error) {
	c.throttle()
	u := c.cfg.BaseURL + JSONRPCPath + "?school=" + c.cfg.School
	body := pyjson.Obj("id", c.nextID(), "method", method, "params", params, "jsonrpc", "2.0")
	r, err := c.http.PostJSON(u, body)
	if err != nil {
		return nil, err
	}
	if r.Status == 403 {
		msg := pyjson.OrStr(pyjson.AsObject(r.Data).Get("errorMessage"))
		if msg == "" {
			msg = pytext.Head(r.Raw, 200)
		}
		return nil, &WebUntisError{fmt.Sprintf("WAF/IDS blocked %s (HTTP 403): %s", method, msg)}
	}
	if !r.OK {
		return nil, &WebUntisError{fmt.Sprintf("HTTP %d from JSON-RPC %s: %s", r.Status, method, pytext.Head(r.Raw, 200))}
	}
	data := pyjson.AsObject(r.Data)
	if e, ok := data.Lookup("error"); ok && pyjson.Truthy(e) {
		if eo, ok := e.(*pyjson.Object); ok {
			code := eo.Get("code")
			msg := "RPC error"
			if m, ok := eo.Lookup("message"); ok {
				msg = pyjson.Str(m)
			}
			if ci, ok := code.(int64); ok {
				if ae, ok := AuthErrors[ci]; ok {
					msg = ae.msg
				}
			}
			return nil, &WebUntisError{fmt.Sprintf("%s failed: %s (code=%s)", method, msg, pyjson.Str(code))}
		}
		return nil, &WebUntisError{fmt.Sprintf("%s error: %s", method, pyjson.Str(e))}
	}
	return pyjson.Or(data.Get("result"), pyjson.NewObject()), nil
}

func (c *Client) get(rawURL string, params [][2]string, bearer bool) (pyjson.Value, error) {
	var r Response
	for attempt := 0; attempt < 2; attempt++ {
		c.throttle()
		token := ""
		if bearer {
			token = c.token
		}
		var err error
		if r, err = c.http.Get(rawURL, params, token); err != nil {
			return nil, err
		}
		if bearer && r.Status == 401 && attempt == 0 {
			if err := c.refreshToken(); err != nil {
				return nil, err
			}
			continue
		}
		break
	}
	if !r.OK {
		return nil, &WebUntisError{fmt.Sprintf("HTTP %d from %s: %s", r.Status, rawURL, pytext.Head(r.Raw, 200))}
	}
	return pyjson.Or(r.Data, pyjson.NewObject()), nil
}

func (c *Client) restGet(path string, params [][2]string) (pyjson.Value, error) {
	if c.token == "" {
		if err := c.refreshToken(); err != nil {
			return nil, err
		}
	}
	return c.get(c.cfg.BaseURL+RESTBase+path, params, true)
}

func (c *Client) apiGet(path string, params [][2]string) (pyjson.Value, error) {
	return c.get(c.cfg.BaseURL+APIBase+path, params, false)
}

func (c *Client) requirePerson() (int64, int, error) {
	if c.personID == nil {
		return 0, 0, &WebUntisError{"No person id/type known; did login succeed?"}
	}
	return *c.personID, c.personType, nil
}

func i64(n int64) string { return fmt.Sprint(n) }

// TimetableGrid is the REST v1 timetable merged across weeks: {"days": [...]}.
func (c *Client) TimetableGrid(start, end pydate.Date) (*pyjson.Object, error) {
	pid, _, err := c.requirePerson()
	if err != nil {
		return nil, err
	}
	days := []pyjson.Value{}
	rt := c.resourceType
	if rt == "" {
		rt = "STUDENT"
	}
	for _, w := range Weeks(start, end) {
		res, err := c.restGet("/timetable/entries", [][2]string{
			{"start", w.Start.ISO()}, {"end", w.End.ISO()}, {"format", "1"}, {"resourceType", rt},
			{"resources", i64(pid)}, {"periodTypes", ""}, {"timetableType", "MY_TIMETABLE"},
			{"layout", "START_TIME"}})
		if err != nil {
			return nil, err
		}
		days = append(days, pyjson.AsObject(res).GetList("days")...)
	}
	return pyjson.Obj("days", days), nil
}

// OwnClasses returns the short names of the user's classes (students only).
func (c *Client) OwnClasses() ([]string, error) {
	if c.resourceType != "STUDENT" {
		return nil, nil
	}
	pid, _, err := c.requirePerson()
	if err != nil {
		return nil, err
	}
	res, err := c.restGet("/timetable/filter", [][2]string{{"resourceType", "STUDENT"}, {"timetableType", "MY_TIMETABLE"}})
	if err != nil {
		return nil, err
	}
	var own []string
	for _, sv := range pyjson.AsObject(res).GetList("students") {
		s := pyjson.AsObject(sv)
		if !pyjson.Equal(s.GetObj("student").Get("id"), pid) {
			continue
		}
		for _, ev := range s.GetList("classes") {
			name := pyjson.AsObject(ev).GetObj("class").Get("shortName")
			if n, ok := name.(string); ok && n != "" && !slices.Contains(own, n) {
				own = append(own, n)
			}
		}
	}
	return own, nil
}

// Filter returns the /timetable/filter lists for a resource type.
func (c *Client) Filter(resourceType string) (*pyjson.Object, error) {
	res, err := c.restGet("/timetable/filter", [][2]string{{"resourceType", resourceType}, {"timetableType", "STANDARD"}})
	if err != nil {
		return nil, err
	}
	return pyjson.AsObject(res), nil
}

// Timetable is the JSON-RPC getTimetable fallback, sorted by date and time.
func (c *Client) Timetable(start, end pydate.Date) ([]pyjson.Value, error) {
	pid, ptype, err := c.requirePerson()
	if err != nil {
		return nil, err
	}
	fields := []pyjson.Value{"id", "name", "longname"}
	var all []pyjson.Value
	for _, w := range Weeks(start, end) {
		res, err := c.rpc("getTimetable", pyjson.Obj("options", pyjson.Obj(
			"element", pyjson.Obj("id", pid, "type", int64(ptype)),
			"startDate", ToUntisDate(w.Start), "endDate", ToUntisDate(w.End),
			"showInfo", true, "showSubstText", true, "showLsText", true,
			"klasseFields", fields, "roomFields", fields, "subjectFields", fields, "teacherFields", fields)))
		if err != nil {
			return nil, err
		}
		all = append(all, pyjson.AsList(res)...)
	}
	key := func(v pyjson.Value, k string) float64 {
		return pyjson.ToFloat(pyjson.Or(pyjson.AsObject(v).Get(k), int64(0)))
	}
	slices.SortStableFunc(all, func(a, b pyjson.Value) int {
		for _, k := range []string{"date", "startTime"} {
			if x, y := key(a, k), key(b, k); x != y {
				if x < y {
					return -1
				}
				return 1
			}
		}
		return 0
	})
	return all, nil
}

// Exams returns the raw exams of the window.
func (c *Client) Exams(start, end pydate.Date) ([]pyjson.Value, error) {
	pid, _, err := c.requirePerson()
	if err != nil {
		return nil, err
	}
	res, err := c.apiGet("/exams", [][2]string{{"startDate", i64(ToUntisDate(start))},
		{"endDate", i64(ToUntisDate(end))}, {"studentId", i64(pid)}, {"klasseId", "-1"}, {"withGrades", "true"}})
	if err != nil {
		return nil, err
	}
	return pyjson.AsObject(res).GetObj("data").GetList("exams"), nil
}

// Homework returns the homework items joined with their lesson and teacher.
func (c *Client) Homework(start, end pydate.Date) ([]pyjson.Value, error) {
	res, err := c.apiGet("/homeworks/lessons", [][2]string{{"startDate", i64(ToUntisDate(start))},
		{"endDate", i64(ToUntisDate(end))}})
	if err != nil {
		return nil, err
	}
	data := pyjson.AsObject(res).GetObj("data")
	type pair struct{ id, v pyjson.Value }
	index := func(items []pyjson.Value) []pair {
		var out []pair
		for _, x := range items {
			id := pyjson.AsObject(x).Get("id")
			for i := range out {
				if pyjson.Equal(out[i].id, id) {
					out = slices.Delete(out, i, i+1)
					break
				}
			}
			out = append(out, pair{id, x})
		}
		return out
	}
	find := func(ps []pair, id pyjson.Value) pyjson.Value {
		for _, p := range ps {
			if pyjson.Equal(p.id, id) {
				return p.v
			}
		}
		return nil
	}
	lessons, teachers := index(data.GetList("lessons")), index(data.GetList("teachers"))
	var byHW []pair
	for _, rv := range data.GetList("records") {
		r := pyjson.AsObject(rv)
		hid := r.Get("homeworkId")
		t := find(teachers, r.Get("teacherId"))
		replaced := false
		for i := range byHW {
			if pyjson.Equal(byHW[i].id, hid) {
				byHW[i].v, replaced = t, true
			}
		}
		if !replaced {
			byHW = append(byHW, pair{hid, t})
		}
	}
	out := []pyjson.Value{}
	for _, hv := range data.GetList("homeworks") {
		hw := pyjson.AsObject(hv).Copy()
		hw.Set("lesson", find(lessons, hw.Get("lessonId")))
		hw.Set("teacher", find(byHW, hw.Get("id")))
		out = append(out, hw)
	}
	return out, nil
}

// Absences returns the raw absences with reasons filled in.
func (c *Client) Absences(start, end pydate.Date) ([]pyjson.Value, error) {
	pid, _, err := c.requirePerson()
	if err != nil {
		return nil, err
	}
	res, err := c.apiGet("/classreg/absences/students", [][2]string{{"startDate", i64(ToUntisDate(start))},
		{"endDate", i64(ToUntisDate(end))}, {"studentId", i64(pid)}, {"excuseStatusId", "-1"}})
	if err != nil {
		return nil, err
	}
	data := pyjson.AsObject(res).GetObj("data")
	return WithReasons(data.GetList("absences"), data.GetList("absenceReasons")), nil
}

// Messages returns the incoming messages.
func (c *Client) Messages() ([]pyjson.Value, error) {
	res, err := c.restGet("/messages", nil)
	if err != nil {
		return nil, err
	}
	return slices.Clone(pyjson.AsObject(res).GetList("incomingMessages")), nil
}

func (c *Client) closeHTTP(save bool) {
	if c.http == nil {
		return
	}
	if save {
		if err := c.http.SaveCookies(); err != nil {
			c.log.Warnf("Could not save the session: %s", err)
		}
	}
	c.http = nil
}

// Close saves the session (if logged in) and drops the transport.
func (c *Client) Close() {
	c.closeHTTP(c.loggedIn)
	c.loggedIn = false
}

// UserDisplay is the user's display name (or the username).
func (c *Client) UserDisplay() string {
	if c.userDisplay != "" {
		return c.userDisplay
	}
	return c.cfg.Username
}

// ResourceType is "STUDENT", "TEACHER" or "" before login.
func (c *Client) ResourceType() string { return c.resourceType }
