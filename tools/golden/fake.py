"""A fake WebUntis for golden captures (no real servers, no credentials).

The fake is driven by a scenario file (go/testdata/fake/<name>.json) and is
stateless, so the Go tests can implement exactly the same rules
(go/internal/golden/fake.go):

* GET  /WebUntis/                          -> 200 "<html>", Set-Cookie JSESSIONID=anon
* POST /WebUntis/j_spring_security_check   -> scenario "login_status" if set (body "blocked");
  correct username/password and a JSESSIONID cookie -> 302 /WebUntis/index.do and
  Set-Cookie JSESSIONID=auth-1; otherwise 302 /WebUntis/
* POST /WebUntis/jsonrpc_intern.do         -> scenario "login_status" if set (body "blocked");
  correct username and the one-time code of "mobile_key" at the sent clientTime
  -> 200 and Set-Cookie JSESSIONID=auth-1; otherwise error -8504
* any other WebUntis path without a JSESSIONID starting with "auth-" (or one
  listed in "expired") -> 302 to the login page
* GET /WebUntis/api/token/new              -> the JWT built from "claims"
* /WebUntis/api/rest/... without "Authorization: Bearer" -> 404
* JSON-RPC (POST /WebUntis/jsonrpc.do)     -> route "RPC <method>"
* everything else                          -> route "<METHOD> <path>?<sorted query>",
  then "<METHOD> <path>", else 404 {"errorCode":"NOT_FOUND"}
* POST https://mobile.webuntis.com/ms/schoolquery2 -> "school_search"[term]

A route is {"status": int, "json": value} / {"status": int, "text": str} /
{"kind": "timetable_entries", "days": [...]} (filtered by ?start/?end) /
{"kind": "rpc_timetable", "lessons": [...]} (filtered by startDate/endDate) /
{"kind": "connect_error", "message": str}.
With "unreachable": message, every request fails with a connect error.
"""
from __future__ import annotations

import base64
import json
from urllib.parse import parse_qsl

import httpx

HTML_COOKIE = "JSESSIONID=anon; Path=/WebUntis; HttpOnly"
AUTH_COOKIE = "JSESSIONID=auth-1; Path=/WebUntis; HttpOnly"
JWT_HEADER = "eyJhbGciOiJSUzI1NiJ9"


def compact(value) -> str:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))


def jwt(claims: dict) -> str:
    body = base64.urlsafe_b64encode(compact(claims).encode()).decode().rstrip("=")
    return f"{JWT_HEADER}.{body}.sig"


def _cookies(header: str) -> dict[str, str]:
    out = {}
    for part in header.split(";"):
        if "=" in part:
            k, v = part.strip().split("=", 1)
            out[k] = v
    return out


class FakeUntis:
    def __init__(self, scenario: dict):
        self.s = scenario

    def _render(self, spec: dict, request: httpx.Request, query: dict[str, str],
                rpc: dict | None = None) -> httpx.Response:
        kind = spec.get("kind")
        if kind == "connect_error":
            raise httpx.ConnectError(spec.get("message", ""), request=request)
        status = spec.get("status", 200)
        if kind == "timetable_entries":
            lo, hi = query.get("start", ""), query.get("end", "")
            days = [d for d in spec["days"] if lo <= d["date"] <= hi]
            return self._json(status, {"days": days})
        if kind == "rpc_timetable":
            opts = (rpc or {}).get("params", {}).get("options", {})
            lo, hi = opts.get("startDate", 0), opts.get("endDate", 0)
            lessons = [x for x in spec["lessons"] if lo <= x["date"] <= hi]
            return self._json(status, {"jsonrpc": "2.0", "id": "fake", "result": lessons})
        if "json" in spec:
            return self._json(status, spec["json"])
        return httpx.Response(status, text=spec.get("text", ""),
                              headers={"content-type": "text/plain"})

    @staticmethod
    def _json(status: int, value) -> httpx.Response:
        return httpx.Response(status, content=compact(value).encode(),
                              headers={"content-type": "application/json"})

    def handler(self, request: httpx.Request) -> httpx.Response:
        url = request.url
        path = url.path
        if self.s.get("unreachable"):
            raise httpx.ConnectError(self.s["unreachable"], request=request)
        query = dict(parse_qsl(url.query.decode(), keep_blank_values=True))
        if url.host == "mobile.webuntis.com" and path == "/ms/schoolquery2":
            term = json.loads(request.content)["params"][0]["search"]
            spec = (self.s.get("school_search") or {}).get(
                term, {"json": {"result": {"schools": []}}})
            return self._render(spec, request, query)
        sid = _cookies(request.headers.get("cookie", "")).get("JSESSIONID")
        if path == "/WebUntis/" and request.method == "GET":
            return httpx.Response(200, text="<html>", headers={"set-cookie": HTML_COOKIE})
        if path == "/WebUntis/j_spring_security_check":
            if self.s.get("login_status"):
                return httpx.Response(self.s["login_status"], text="blocked")
            form = dict(parse_qsl(request.content.decode(), keep_blank_values=True))
            if (form.get("j_username") == self.s.get("username")
                    and form.get("j_password") == self.s.get("password") and sid):
                return httpx.Response(302, headers={"location": "/WebUntis/index.do",
                                                    "set-cookie": AUTH_COOKIE})
            return httpx.Response(302, headers={"location": "/WebUntis/"})
        if path == "/WebUntis/jsonrpc_intern.do":
            from untis.mobile_key import one_time_code
            if self.s.get("login_status"):
                return httpx.Response(self.s["login_status"], text="blocked")
            auth = json.loads(request.content)["params"][0]["auth"]
            if (auth["user"] != self.s.get("username")
                    or auth["otp"] != one_time_code(self.s["mobile_key"],
                                                    auth["clientTime"] / 1000)):
                return self._json(200, {"error": {"code": -8504, "message": "bad credentials"}})
            response = self._json(200, {"result": {}})
            response.headers["set-cookie"] = AUTH_COOKIE
            return response
        if not sid or not sid.startswith("auth-") or sid in (self.s.get("expired") or []):
            return httpx.Response(302, headers={
                "location": f"https://{url.host}/WebUntis/index.do"})
        if path == "/WebUntis/api/token/new":
            return httpx.Response(200, text=jwt(self.s.get("claims") or {}))
        if path.startswith("/WebUntis/api/rest/") and not request.headers.get(
                "authorization", "").startswith("Bearer "):
            return self._json(404, {"errorCode": "NOT_FOUND"})
        routes = self.s.get("routes") or {}
        rpc = None
        if path == "/WebUntis/jsonrpc.do":
            rpc = json.loads(request.content)
            spec = routes.get(f"RPC {rpc.get('method')}")
        else:
            key = f"{request.method} {path}"
            full = key + ("?" + "&".join(f"{k}={v}" for k, v in sorted(query.items()))
                          if query else "")
            spec = routes.get(full) or routes.get(key)
        if spec is None:
            return self._json(404, {"errorCode": "NOT_FOUND"})
        return self._render(spec, request, query, rpc)
