// Package fakeuntis is the Go twin of tools/golden/fake.py: a stateless
// fake WebUntis driven by a scenario file of testdata/fake, served as an
// http.RoundTripper. See fake.py for the rules.
package fakeuntis

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/toolsRebuild/webuntis-scraper/go/internal/client"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/mobilekey"
	"github.com/toolsRebuild/webuntis-scraper/go/internal/pyjson"
)

const (
	htmlCookie = "JSESSIONID=anon; Path=/WebUntis; HttpOnly"
	authCookie = "JSESSIONID=auth-1; Path=/WebUntis; HttpOnly"
	jwtHeader  = "eyJhbGciOiJSUzI1NiJ9"
)

// Load reads a scenario and resolves "extends" (routes merged, a null
// route removes one; other keys replace the base ones).
func Load(dir, name string) (*pyjson.Object, error) {
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return nil, err
	}
	v, err := pyjson.Loads(data)
	if err != nil {
		return nil, err
	}
	s := pyjson.AsObject(v)
	base := s.GetStr("extends")
	if base == "" {
		return s, nil
	}
	out, err := Load(dir, base)
	if err != nil {
		return nil, err
	}
	out = pyjson.DeepCopy(out).(*pyjson.Object)
	for _, k := range s.Keys() {
		switch k {
		case "extends":
		case "routes":
			routes := out.GetObj("routes")
			over := s.GetObj("routes")
			for _, rk := range over.Keys() {
				if over.Get(rk) == nil {
					routes.Delete(rk)
				} else {
					routes.Set(rk, over.Get(rk))
				}
			}
		default:
			out.Set(k, s.Get(k))
		}
	}
	return out, nil
}

// JWT builds the fake token for claims.
func JWT(claims pyjson.Value) string {
	body := base64.URLEncoding.EncodeToString([]byte(pyjson.Dumps(claims, pyjson.Compact)))
	return jwtHeader + "." + strings.TrimRight(body, "=") + ".sig"
}

// Fake is the RoundTripper.
type Fake struct{ S *pyjson.Object }

func respond(req *http.Request, status int, body string, headers map[string]string) *http.Response {
	h := http.Header{}
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: h,
		Body: io.NopCloser(strings.NewReader(body)), Request: req, ProtoMajor: 1, ProtoMinor: 1}
}

func jsonResp(req *http.Request, status int, v pyjson.Value) *http.Response {
	return respond(req, status, pyjson.Dumps(v, pyjson.Compact), map[string]string{"Content-Type": "application/json"})
}

func cookies(header string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(header, ";") {
		if k, v, ok := strings.Cut(strings.TrimSpace(part), "="); ok {
			out[k] = v
		}
	}
	return out
}

func parseQS(s string) (map[string]string, []string) {
	out := map[string]string{}
	var keys []string
	for _, pair := range strings.FieldsFunc(s, func(r rune) bool { return r == '&' }) {
		k, v, _ := strings.Cut(pair, "=")
		dk, _ := url.QueryUnescape(k)
		dv, _ := url.QueryUnescape(v)
		if _, ok := out[dk]; !ok {
			keys = append(keys, dk)
		}
		out[dk] = dv
	}
	return out, keys
}

func intOf(v pyjson.Value) int64 { i, _ := v.(int64); return i }

func (f *Fake) render(req *http.Request, spec *pyjson.Object, query map[string]string, rpc *pyjson.Object) (*http.Response, error) {
	kind := spec.GetStr("kind")
	if kind == "connect_error" {
		return nil, &client.TransportError{Kind: "ConnectError", Msg: spec.GetStr("message")}
	}
	status := 200
	if s, ok := spec.Get("status").(int64); ok {
		status = int(s)
	}
	switch kind {
	case "timetable_entries":
		lo, hi := query["start"], query["end"]
		days := []pyjson.Value{}
		for _, d := range spec.GetList("days") {
			date := pyjson.AsObject(d).GetStr("date")
			if lo <= date && date <= hi {
				days = append(days, d)
			}
		}
		return jsonResp(req, status, pyjson.Obj("days", days)), nil
	case "rpc_timetable":
		opts := rpc.GetObj("params").GetObj("options")
		lo, hi := intOf(opts.Get("startDate")), intOf(opts.Get("endDate"))
		lessons := []pyjson.Value{}
		for _, l := range spec.GetList("lessons") {
			d := intOf(pyjson.AsObject(l).Get("date"))
			if lo <= d && d <= hi {
				lessons = append(lessons, l)
			}
		}
		return jsonResp(req, status, pyjson.Obj("jsonrpc", "2.0", "id", "fake", "result", lessons)), nil
	}
	if spec.Has("json") {
		return jsonResp(req, status, spec.Get("json")), nil
	}
	return respond(req, status, spec.GetStr("text"), map[string]string{"Content-Type": "text/plain"}), nil
}

// RoundTrip answers a request like the Python fake.
func (f *Fake) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	if msg := f.S.GetStr("unreachable"); msg != "" {
		return nil, &client.TransportError{Kind: "ConnectError", Msg: msg}
	}
	path := req.URL.Path
	query, qkeys := parseQS(req.URL.RawQuery)
	host := req.URL.Hostname()
	if host == "mobile.webuntis.com" && path == "/ms/schoolquery2" {
		v, _ := pyjson.Loads(body)
		term := pyjson.AsObject(pyjson.AsList(pyjson.AsObject(v).Get("params"))[0]).GetStr("search")
		spec := f.S.GetObj("school_search").GetObj(term)
		if spec == nil {
			spec = pyjson.Obj("json", pyjson.Obj("result", pyjson.Obj("schools", []pyjson.Value{})))
		}
		return f.render(req, spec, query, nil)
	}
	sid, hasSid := cookies(req.Header.Get("Cookie"))["JSESSIONID"]
	if path == "/WebUntis/" && req.Method == "GET" {
		return respond(req, 200, "<html>", map[string]string{"Set-Cookie": htmlCookie}), nil
	}
	if path == "/WebUntis/j_spring_security_check" {
		if st, ok := f.S.Get("login_status").(int64); ok && st != 0 {
			return respond(req, int(st), "blocked", nil), nil
		}
		form, _ := parseQS(string(body))
		if form["j_username"] == f.S.GetStr("username") && form["j_password"] == f.S.GetStr("password") && hasSid && sid != "" {
			return respond(req, 302, "", map[string]string{"Location": "/WebUntis/index.do", "Set-Cookie": authCookie}), nil
		}
		return respond(req, 302, "", map[string]string{"Location": "/WebUntis/"}), nil
	}
	if path == "/WebUntis/jsonrpc_intern.do" {
		if st, ok := f.S.Get("login_status").(int64); ok && st != 0 {
			return respond(req, int(st), "blocked", nil), nil
		}
		v, _ := pyjson.Loads(body)
		auth := pyjson.AsObject(pyjson.AsList(pyjson.AsObject(v).Get("params"))[0]).GetObj("auth")
		code, _ := mobilekey.OneTimeCode(f.S.GetStr("mobile_key"), time.UnixMilli(intOf(auth.Get("clientTime"))))
		if auth.GetStr("user") != f.S.GetStr("username") || code == "" || auth.GetStr("otp") != code {
			return jsonResp(req, 200, pyjson.Obj("error", pyjson.Obj("code", int64(-8504), "message", "bad credentials"))), nil
		}
		resp := jsonResp(req, 200, pyjson.Obj("result", pyjson.NewObject()))
		resp.Header.Set("Set-Cookie", authCookie)
		return resp, nil
	}
	expired := false
	for _, e := range f.S.GetList("expired") {
		if e == sid {
			expired = true
		}
	}
	if !strings.HasPrefix(sid, "auth-") || expired {
		return respond(req, 302, "", map[string]string{"Location": "https://" + host + "/WebUntis/index.do"}), nil
	}
	if path == "/WebUntis/api/token/new" {
		return respond(req, 200, JWT(pyjson.Or(f.S.Get("claims"), pyjson.NewObject())), nil), nil
	}
	if strings.HasPrefix(path, "/WebUntis/api/rest/") && !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer ") {
		return jsonResp(req, 404, pyjson.Obj("errorCode", "NOT_FOUND")), nil
	}
	routes := f.S.GetObj("routes")
	var spec *pyjson.Object
	var rpc *pyjson.Object
	if path == "/WebUntis/jsonrpc.do" {
		v, _ := pyjson.Loads(body)
		rpc = pyjson.AsObject(v)
		spec = routes.GetObj("RPC " + pyjson.Str(rpc.Get("method")))
	} else {
		key := req.Method + " " + path
		full := key
		if len(qkeys) > 0 {
			sort.Strings(qkeys)
			var parts []string
			for _, k := range qkeys {
				parts = append(parts, k+"="+query[k])
			}
			full += "?" + strings.Join(parts, "&")
		}
		spec = routes.GetObj(full)
		if spec == nil {
			spec = routes.GetObj(key)
		}
	}
	if spec == nil {
		return jsonResp(req, 404, pyjson.Obj("errorCode", "NOT_FOUND")), nil
	}
	return f.render(req, spec, query, rpc)
}
