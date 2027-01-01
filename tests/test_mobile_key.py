"""Tests for the login with the Untis Mobile key instead of the password."""
from __future__ import annotations

import io
import json
import logging
import time
from pathlib import Path
from unittest.mock import AsyncMock

import httpx
import pytest
from dotenv import dotenv_values
from test_http_transport import FakeUntis, _client

from untis import mobile_key
from untis import setup_wizard as sw
from untis.config import ScraperConfig, load_config
from untis.untis_client import LoginError

KEY = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"        # RFC 6238 test secret
LINK = f"untis://setschool?url=demo.webuntis.com&school=demo-school&user=max&key={KEY}"
URL = "https://demo.webuntis.com/WebUntis/?school=demo-school"


class FakeKeyUntis(FakeUntis):
    """Answers the app's login like the real server does."""

    def __init__(self, answer: httpx.Response | None = None):
        super().__init__()
        self.answer = answer
        self.key_logins: list[dict] = []

    def handler(self, request: httpx.Request) -> httpx.Response:
        if request.url.path != "/WebUntis/jsonrpc_intern.do":
            return super().handler(request)
        auth = json.loads(request.content)["params"][0]["auth"]
        self.key_logins.append(auth)
        if self.answer:
            return self.answer
        now = time.time()
        if auth["otp"] not in {mobile_key.one_time_code(KEY, t) for t in (now, now - 30)}:
            return httpx.Response(200, json={
                "error": {"code": -8504, "message": "bad credentials"}})
        self.valid.add("key-session")
        return httpx.Response(200, json={"result": {}}, headers={
            "set-cookie": "JSESSIONID=key-session; Path=/WebUntis; HttpOnly"})


@pytest.fixture
def cfg(tmp_path: Path) -> ScraperConfig:
    return ScraperConfig(server="x", school="x", base_url="https://x.webuntis.com",
                         username="max", mobile_key=KEY,
                         storage_state_path=str(tmp_path / "state.json"))


# --- codes and input -----------------------------------------------------------
@pytest.mark.parametrize("now, code", [(59, "287082"), (1111111109, "081804"),
                                       (1234567890, "005924"), (20000000000, "353130")])
def test_rfc_6238_vectors(now, code):
    assert mobile_key.one_time_code(KEY, now) == code


@pytest.mark.parametrize("text, expected", [
    (KEY, (KEY, None)), (f"  {KEY}\n", (KEY, None)), (LINK, (KEY, "max"))])
def test_parse(text, expected):
    assert mobile_key.parse(text) == expected


def test_unpadded_lowercase_and_grouped_keys():
    assert mobile_key.one_time_code("gezd gnbv-gy3t qojq", 59) == \
        mobile_key.one_time_code("GEZDGNBVGY3TQOJQ", 59)


@pytest.mark.parametrize("text", ["", "my-pässword1", "untis://setschool?user=max", "untis://[",
                                  "s3cret!"])
def test_invalid_keys_are_rejected_without_showing_them(text):
    with pytest.raises(ValueError, match="not a valid Untis Mobile key") as exc:
        mobile_key.parse(text)
    assert not text or text not in str(exc.value)


# --- login ---------------------------------------------------------------------
@pytest.mark.parametrize("transport", ["auto", "http"])
async def test_login_with_the_key(cfg, transport):
    cfg.transport = transport
    fake = FakeKeyUntis()
    client, session = _client(cfg, fake)
    await client.login()
    assert client._logged_in and client._person_id == 4242
    assert fake.login_posts == 0 and len(fake.key_logins) == 1
    assert fake.key_logins[0]["user"] == "max"
    session.new_page.assert_not_called()


async def test_key_wins_over_a_password(cfg):
    cfg.password = "s3cret"
    fake = FakeKeyUntis()
    await _client(cfg, fake)[0].login()
    assert fake.login_posts == 0


@pytest.mark.parametrize("answer, message", [
    (httpx.Response(200, json={"error": {"code": -8504, "message": "bad credentials"}}),
     r"rejected the Untis Mobile key: bad credentials \(-8504\)"),
    (httpx.Response(403, text="<html>blocked"), "HTTP login failed.*HTTP 403"),
    (httpx.Response(200, json={"result": {}}), "no web session"),
])
async def test_failures_try_once_and_never_use_the_password(cfg, answer, message):
    cfg.password = "s3cret"
    fake = FakeKeyUntis(answer)
    client, _ = _client(cfg, fake)
    client._login_browser = AsyncMock()
    with pytest.raises(LoginError, match=message) as exc:
        await client.login()
    assert KEY not in str(exc.value)
    assert len(fake.key_logins) == 1 and fake.login_posts == 0
    client._login_browser.assert_not_awaited()


async def test_invalid_key_sends_no_login(cfg):
    cfg.mobile_key = "nope!"
    fake = FakeKeyUntis()
    with pytest.raises(LoginError, match="UNTIS_MOBILE_KEY is not a valid"):
        await _client(cfg, fake)[0].login()
    assert not fake.key_logins


@pytest.mark.parametrize("change", [{"transport": "browser"}, {"headless": False}])
async def test_browser_modes_are_refused(cfg, change):
    for k, v in change.items():
        setattr(cfg, k, v)
    with pytest.raises(LoginError, match="doesn't work with the browser"):
        await _client(cfg, FakeKeyUntis())[0].login()


# --- config --------------------------------------------------------------------
def test_config_reads_the_key_and_never_logs_it(tmp_path, caplog):
    (tmp_path / "config.json").write_text(json.dumps(
        {"server": "s", "school": "sc", "username": "max"}))
    (tmp_path / ".env").write_text(f'UNTIS_MOBILE_KEY="{KEY}"\n')
    with caplog.at_level(logging.DEBUG):
        cfg = load_config(tmp_path / "config.json", tmp_path / ".env")
    assert cfg.mobile_key == KEY and cfg.password == ""
    assert "password is empty" not in caplog.text and KEY not in caplog.text


# --- untis init ----------------------------------------------------------------
def _init(tmp_path, argv, secret=KEY, answers=(), stdin=None):
    out, calls, asked = [], [], list(answers)

    class Tty(io.StringIO):
        def isatty(self):
            return True

    async def verify(*args):
        calls.append(args)
        return "Max Muster, student"
    code = sw.run(["--url", URL, "--dir", str(tmp_path), "--mobile-key", *argv],
                  ask=lambda prompt: asked.pop(0), ask_secret=lambda prompt: secret,
                  stdin=stdin or Tty(), out=out.append, verify=verify)
    return code, "\n".join(out), calls


def test_init_link_brings_the_username_and_replaces_the_password(tmp_path):
    (tmp_path / ".env").write_text("OTHER=1\nUNTIS_PASSWORD=old\n")
    code, out, calls = _init(tmp_path, [], secret=LINK)
    assert code == 0 and calls == [("demo", "demo-school", "max", "", KEY)]
    assert dotenv_values(tmp_path / ".env") == {"OTHER": "1", "UNTIS_MOBILE_KEY": KEY}
    assert json.loads((tmp_path / "config.json").read_text())["username"] == "max"
    assert KEY not in out and "✓ key read (32 characters)" in out


def test_init_plain_key_asks_for_the_username(tmp_path):
    code, _, calls = _init(tmp_path, [], answers=["erika"])
    assert code == 0 and calls[0][2] == "erika"


def test_init_non_interactive_reads_the_key_from_stdin(tmp_path):
    code, _, calls = _init(tmp_path, ["--username", "erika"], stdin=io.StringIO(KEY + "\n"))
    assert code == 0 and calls[0][2:] == ("erika", "", KEY)


def test_init_invalid_key_saves_nothing(tmp_path):
    code, out, calls = _init(tmp_path, [], secret="my-password!")
    assert code == 2 and "not a valid Untis Mobile key" in out and "my-password!" not in out
    assert not calls and not (tmp_path / ".env").exists()


def test_going_back_to_a_password_removes_the_key(tmp_path):
    sw.update_env(tmp_path, KEY, "UNTIS_MOBILE_KEY")
    sw.update_env(tmp_path, "s3cret")
    assert dotenv_values(tmp_path / ".env") == {"UNTIS_PASSWORD": "s3cret"}
