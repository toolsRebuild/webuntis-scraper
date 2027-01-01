// Package client is http_transport.py and untis_client.py: the plain
// HTTP transport (cookies shared with Playwright's storage_state file)
// and the WebUntis client on top of it.
package client

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/config"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/logx"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/mobilekey"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/privacy"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pytext"
)

// LoginPath is the WebUntis login form endpoint.
const LoginPath = "/WebUntis/j_spring_security_check"

// KeyLoginPath is the endpoint the Untis Mobile app logs in to.
const KeyLoginPath = "/WebUntis/jsonrpc_intern.do"

// TransportError is an httpx.TransportError: the request didn't get an
// answer. Kind is the httpx class name (ConnectError, ReadTimeout, …).
type TransportError struct{ Kind, Msg string }

func (e *TransportError) Error() string { return e.Msg }

// PyClass names the Python exception.
func (e *TransportError) PyClass() string { return e.Kind }

func transportError(err error) error {
	var te *TransportError
	if errors.As(err, &te) {
		return te
	}
	var ue *url.Error
	msg := err.Error()
	if errors.As(err, &ue) {
		msg = ue.Err.Error()
	}
	kind := "ConnectError"
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		kind = "ReadTimeout"
	}
	return &TransportError{Kind: kind, Msg: msg}
}

// Response is what both transports return: {status, ok, data, raw}.
type Response struct {
	Status int
	OK     bool
	Data   pyjson.Value
	Raw    string
}

// Cookie is a cookie of the jar (http.cookiejar.Cookie fields we keep).
type Cookie struct {
	Name, Value  string
	Domain, Path string
	Expires      *float64
	HTTPOnly     bool
	Secure       bool
}

// Jar keeps cookies like httpx's cookie jar (one per domain, path, name).
type Jar struct{ cookies []*Cookie }

func (j *Jar) set(c *Cookie) {
	for i, x := range j.cookies {
		if x.Domain == c.Domain && x.Path == c.Path && x.Name == c.Name {
			j.cookies[i] = c
			return
		}
	}
	j.cookies = append(j.cookies, c)
}

// Clear removes all cookies.
func (j *Jar) Clear() { j.cookies = nil }

// Get returns the value of the first cookie called name.
func (j *Jar) Get(name string) (string, bool) {
	for _, c := range j.Sorted() {
		if c.Name == name {
			return c.Value, true
		}
	}
	return "", false
}

// Sorted returns the cookies in CookieJar iteration order (domain, path, name).
func (j *Jar) Sorted() []*Cookie {
	out := slices.Clone(j.cookies)
	slices.SortFunc(out, func(a, b *Cookie) int {
		if c := strings.Compare(a.Domain, b.Domain); c != 0 {
			return c
		}
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

func pathMatch(reqPath, cookiePath string) bool {
	if reqPath == cookiePath {
		return true
	}
	return strings.HasPrefix(reqPath, cookiePath) &&
		(strings.HasSuffix(cookiePath, "/") || strings.HasPrefix(reqPath[len(cookiePath):], "/"))
}

func domainMatch(host, domain string) bool {
	if strings.HasPrefix(domain, ".") {
		return host == domain[1:] || strings.HasSuffix(host, domain)
	}
	return host == domain
}

func (j *Jar) header(u *url.URL, now time.Time) string {
	var match []*Cookie
	for _, c := range j.Sorted() {
		if c.Expires != nil && *c.Expires < float64(now.Unix()) {
			continue
		}
		if c.Secure && u.Scheme != "https" {
			continue
		}
		path := u.Path
		if path == "" {
			path = "/"
		}
		if domainMatch(strings.ToLower(u.Hostname()), strings.ToLower(c.Domain)) && pathMatch(path, c.Path) {
			match = append(match, c)
		}
	}
	slices.SortStableFunc(match, func(a, b *Cookie) int { return len(b.Path) - len(a.Path) })
	var parts []string
	for _, c := range match {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func defaultPath(p string) string {
	if !strings.HasPrefix(p, "/") {
		return "/"
	}
	i := strings.LastIndex(p, "/")
	if i == 0 {
		return "/"
	}
	return p[:i]
}

func (j *Jar) extract(u *url.URL, resp *http.Response, now time.Time) {
	for _, line := range resp.Header.Values("Set-Cookie") {
		parts := strings.Split(line, ";")
		name, value, ok := strings.Cut(strings.TrimSpace(parts[0]), "=")
		if !ok || name == "" {
			continue
		}
		c := &Cookie{Name: name, Value: value, Domain: strings.ToLower(u.Hostname()), Path: defaultPath(u.Path)}
		expired := false
		for _, attr := range parts[1:] {
			k, v, _ := strings.Cut(strings.TrimSpace(attr), "=")
			switch strings.ToLower(k) {
			case "path":
				if strings.HasPrefix(v, "/") {
					c.Path = v
				}
			case "domain":
				if v != "" {
					d := strings.ToLower(v)
					if !strings.HasPrefix(d, ".") {
						d = "." + d
					}
					c.Domain = d
				}
			case "secure":
				c.Secure = true
			case "httponly":
				c.HTTPOnly = true
			case "max-age":
				var n int64
				if _, err := fmt.Sscan(v, &n); err == nil {
					e := float64(now.Unix() + n)
					c.Expires = &e
					expired = n <= 0
				}
			case "expires":
				if c.Expires == nil {
					if t, err := http.ParseTime(v); err == nil {
						e := float64(t.Unix())
						c.Expires = &e
						expired = t.Before(now)
					}
				}
			}
		}
		if expired {
			j.cookies = slices.DeleteFunc(j.cookies, func(x *Cookie) bool {
				return x.Domain == c.Domain && x.Path == c.Path && x.Name == c.Name
			})
			continue
		}
		j.set(c)
	}
}

// HTTPTransport is HttpTransport: an HTTP client that doesn't follow
// redirects and keeps its cookies in the storage_state file.
type HTTPTransport struct {
	cfg    *config.ScraperConfig
	client *http.Client
	Jar    Jar
	log    logx.Named
	now    func() time.Time
}

// NewHTTPTransport creates the transport; rt is the http.RoundTripper
// (nil: the default one), now the wall clock for cookie expiry.
func NewHTTPTransport(cfg *config.ScraperConfig, loadSaved bool, rt http.RoundTripper, now func() time.Time, log logx.Named) *HTTPTransport {
	if now == nil {
		now = time.Now
	}
	t := &HTTPTransport{cfg: cfg, log: log, now: now, client: &http.Client{
		Transport:     rt,
		Timeout:       time.Duration(cfg.TimeoutMS) * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	if loadSaved {
		t.loadCookies()
	}
	return t
}

func (t *HTTPTransport) do(method, rawURL string, query [][2]string, body io.Reader, headers map[string]string) (*http.Response, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, "", &TransportError{Kind: "UnsupportedProtocol", Msg: err.Error()}
	}
	if len(query) > 0 {
		var q []string
		for _, kv := range query {
			q = append(q, url.QueryEscape(kv[0])+"="+url.QueryEscape(kv[1]))
		}
		u.RawQuery = strings.Join(q, "&")
	}
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return nil, "", &TransportError{Kind: "UnsupportedProtocol", Msg: err.Error()}
	}
	locale := t.cfg.Locale
	req.Header.Set("User-Agent", t.cfg.UserAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", locale+","+strings.Split(locale, "-")[0]+";q=0.9")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if c := t.Jar.header(u, t.now()); c != "" {
		req.Header.Set("Cookie", c)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, "", transportError(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", transportError(err)
	}
	t.Jar.extract(u, resp, t.now())
	return resp, string(data), nil
}

func responseDict(resp *http.Response, raw string) Response {
	var data pyjson.Value
	if raw != "" {
		if v, err := pyjson.Loads([]byte(raw)); err == nil {
			data = v
		}
	}
	return Response{Status: resp.StatusCode, OK: resp.StatusCode >= 200 && resp.StatusCode < 300, Data: data, Raw: raw}
}

// Get sends a GET with query parameters (in order) and an optional bearer token.
func (t *HTTPTransport) Get(rawURL string, params [][2]string, token string) (Response, error) {
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	resp, raw, err := t.do("GET", rawURL, params, nil, h)
	if err != nil {
		return Response{}, err
	}
	return responseDict(resp, raw), nil
}

// PostJSON sends a JSON POST.
func (t *HTTPTransport) PostJSON(rawURL string, body pyjson.Value) (Response, error) {
	resp, raw, err := t.do("POST", rawURL, nil, strings.NewReader(pyjson.Dumps(body, pyjson.Compact)),
		map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return Response{}, err
	}
	return responseDict(resp, raw), nil
}

// FormLogin posts the login form like the web UI and returns
// ("ok"|"rejected"|"unexpected", detail).
func (t *HTTPTransport) FormLogin(username, password string) (string, string, error) {
	base := t.cfg.BaseURL
	t.Jar.Clear()
	if _, _, err := t.do("GET", base+"/WebUntis/", [][2]string{{"school", t.cfg.School}}, nil, nil); err != nil {
		return "", "", err
	}
	body := "school=" + url.QueryEscape(t.cfg.School) + "&j_username=" + url.QueryEscape(username) +
		"&j_password=" + url.QueryEscape(password) + "&token="
	resp, raw, err := t.do("POST", base+LoginPath, nil, strings.NewReader(body), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"Origin":       base, "Referer": base + "/WebUntis/?school=" + t.cfg.School})
	if err != nil {
		return "", "", err
	}
	location := ""
	if l := resp.Header.Get("Location"); l != "" {
		if u, err := url.Parse(l); err == nil {
			location = u.Path
		}
	}
	redirect := resp.Header.Get("Location") != "" && slices.Contains([]int{301, 302, 303, 307, 308}, resp.StatusCode)
	if redirect && location == "/WebUntis/index.do" {
		return "ok", location, nil
	}
	if redirect && strings.TrimRight(location, "/") == "/WebUntis" {
		return "rejected", location, nil
	}
	detail := location
	if detail == "" {
		detail = pytext.Head(raw, 120)
	}
	return "unexpected", fmt.Sprintf("HTTP %d %s", resp.StatusCode, pyjson.StrRepr(detail)), nil
}

// KeyLogin logs in with a one-time code from the Untis Mobile key, like
// the app does; the session cookie works for the web API as well. It
// returns the same outcomes as FormLogin.
func (t *HTTPTransport) KeyLogin(username, key string) (string, string, error) {
	now := t.now()
	code, err := mobilekey.OneTimeCode(key, now)
	if err != nil {
		return "", "", err
	}
	base := t.cfg.BaseURL
	t.Jar.Clear()
	if _, _, err := t.do("GET", base+"/WebUntis/", [][2]string{{"school", t.cfg.School}}, nil, nil); err != nil {
		return "", "", err
	}
	body := pyjson.Obj("id", "untis", "jsonrpc", "2.0", "method", "getUserData2017", "params",
		[]pyjson.Value{pyjson.Obj("auth", pyjson.Obj("clientTime", now.UnixMilli(), "user", username, "otp", code))})
	resp, raw, err := t.do("POST", base+KeyLoginPath,
		[][2]string{{"m", "getUserData2017"}, {"school", t.cfg.School}, {"v", "i2.2"}},
		strings.NewReader(pyjson.Dumps(body, pyjson.Compact)), map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return "", "", err
	}
	r := responseDict(resp, raw)
	data, isObject := r.Data.(*pyjson.Object)
	if isObject && pyjson.Truthy(data.Get("error")) {
		e := pyjson.AsObject(data.Get("error"))
		return "rejected", fmt.Sprintf("%s (%s)", pyjson.Str(pyjson.Or(e.Get("message"), "unknown error")),
			pyjson.Str(e.Get("code"))), nil
	}
	if isObject && r.OK && data.Has("result") {
		return "ok", "the key was accepted, but there is no web session", nil
	}
	return "unexpected", fmt.Sprintf("HTTP %d", r.Status), nil
}

func (t *HTTPTransport) loadCookies() {
	path := t.cfg.StorageStatePath
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		t.log.Debugf("Ignoring unreadable session file %s: %s", path, err)
		return
	}
	now := float64(t.now().UnixNano()) / 1e9
	for _, cv := range pyjson.AsObject(v).GetList("cookies") {
		c := pyjson.AsObject(cv)
		exp, has := c.Lookup("expires")
		if !has {
			exp = int64(-1)
		}
		if exp != nil && !pyjson.Equal(exp, int64(-1)) && pyjson.ToFloat(exp) < now {
			continue
		}
		domain := ""
		if d, ok := c.Lookup("domain"); ok {
			domain = pyjson.Str(d)
		}
		path := "/"
		if p, ok := c.Lookup("path"); ok {
			path = pyjson.Str(p)
		}
		// httpx's Cookies.set() marks every cookie HttpOnly (rest={"HttpOnly": None}).
		t.Jar.set(&Cookie{Name: pyjson.Str(c.Get("name")), Value: pyjson.Str(c.Get("value")),
			Domain: domain, Path: path, HTTPOnly: true})
	}
}

// SaveCookies writes the cookies in Playwright's storage_state format.
func (t *HTTPTransport) SaveCookies() error {
	path := t.cfg.StorageStatePath
	var origins pyjson.Value = []pyjson.Value{}
	if data, err := os.ReadFile(path); err == nil {
		if v, err := pyjson.Loads(data); err == nil {
			if o := pyjson.AsObject(v); o != nil && pyjson.Truthy(o.Get("origins")) {
				origins = o.Get("origins")
			}
		}
	}
	cookies := []pyjson.Value{}
	for _, c := range t.Jar.Sorted() {
		var exp pyjson.Value = int64(-1)
		if c.Expires != nil && *c.Expires != 0 {
			exp = *c.Expires
		}
		cookies = append(cookies, pyjson.Obj("name", c.Name, "value", c.Value, "domain", c.Domain,
			"path", c.Path, "expires", exp, "httpOnly", c.HTTPOnly, "secure", c.Secure, "sameSite", "Lax"))
	}
	if err := privacy.WritePrivateText(path, pyjson.Dumps(pyjson.Obj("cookies", cookies, "origins", origins), pyjson.Default)); err != nil {
		return err
	}
	t.log.Debugf("Saved %d cookies to %s", len(cookies), path)
	return nil
}
