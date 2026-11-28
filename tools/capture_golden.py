#!/usr/bin/env python3
"""Generate the golden files for the Go port from the Python implementation.

    python tools/capture_golden.py            # writes go/testdata/
    python tools/capture_golden.py --check    # captures into a temp dir and
                                              # compares with go/testdata/

The Python package in src/untis is the reference. Nothing here changes it:
it is copied to a temporary "site-packages" directory (so it behaves like an
installed package, not like the dev checkout), and every run gets

* a fixed clock (date.today()/datetime.now() of the untis modules),
* a sandbox for HOME and the XDG directories, COLUMNS=100, TZ=UTC, umask 022,
  an empty PATH (no notify-send) and no other environment,
* the fake WebUntis of tools/golden/fake.py instead of the network.

Layout of go/testdata/:

  fake/<scenario>.json         the fake WebUntis data
  func/<module>/<function>/<case>.input   {"args": [...], "kwargs": {...}}
  func/shared/<name>.json      fixtures referenced from inputs as {"$ref": name}
  func/<module>/<function>/<case>.golden  the result (canonical JSON, see enc())
  cli/<case>.args              argv, env, files, clock, scenario, prepare runs
  cli/<case>.golden            stdout of the (last) run
  cli/<case>.stderr            stderr of the (last) run without log lines
  cli/<case>.exit              exit code of the (last) run
  cli/<case>.files             every file and directory left in the sandbox

Canonical JSON (enc): dict -> object (insertion order); list/tuple -> array;
set -> {"$set": [sorted]}; date -> {"$date": iso}; datetime ->
{"$datetime": iso}; dict with non-string keys -> {"$dict": [[k, v], ...]};
exception -> {"$error": class name, "message": str(exc)}. Output is
json.dumps(..., ensure_ascii=False, indent=2) plus a newline. Paths of the
sandbox are written as $ROOT.
"""
from __future__ import annotations

import argparse
import base64
import io
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
from datetime import date as real_date, datetime as real_datetime
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
TESTDATA = REPO / "go" / "testdata"
sys.path.insert(0, str(Path(__file__).resolve().parent))

LOG_LINE = re.compile(r"^\d\d:\d\d:\d\d \[[A-Z]+ *\] [\w.]+: ")
DEFAULT_NOW = "2026-10-06T10:05:00"
BASE_ENV = {"COLUMNS": "100", "LINES": "24", "TZ": "UTC", "PATH": "", "LANG": "C.UTF-8"}


# --------------------------------------------------------------------------
# canonical encoding
# --------------------------------------------------------------------------
def enc(x):
    if isinstance(x, BaseException):
        return {"$error": type(x).__name__, "message": str(x)}
    if x is None or isinstance(x, (bool, int, float, str)):
        return x
    if isinstance(x, real_datetime):
        return {"$datetime": x.isoformat()}
    if isinstance(x, real_date):
        return {"$date": x.isoformat()}
    if isinstance(x, Path):
        return {"$path": str(x)}
    if isinstance(x, (list, tuple)):
        return [enc(v) for v in x]
    if isinstance(x, (set, frozenset)):
        return {"$set": sorted((enc(v) for v in x), key=lambda v: json.dumps(v))}
    if isinstance(x, dict):
        if all(isinstance(k, str) for k in x):
            return {k: enc(v) for k, v in x.items()}
        return {"$dict": [[enc(k), enc(v)] for k, v in x.items()]}
    raise TypeError(f"can't encode {type(x).__name__}")


def dec(x):
    if isinstance(x, list):
        return [dec(v) for v in x]
    if isinstance(x, dict):
        if len(x) == 1:
            (k, v), = x.items()
            if k == "$date":
                return real_date.fromisoformat(v)
            if k == "$datetime":
                return real_datetime.fromisoformat(v)
            if k == "$set":
                return {dec(i) if not isinstance(i, list) else tuple(dec(i)) for i in v}
            if k == "$tuple":
                return tuple(dec(v))
            if k == "$dict":
                return {(tuple(dec(a)) if isinstance(a, list) else dec(a)): dec(b)
                        for a, b in v}
        return {k: dec(v) for k, v in x.items()}
    return x


def dumps(value) -> str:
    return json.dumps(value, ensure_ascii=False, indent=2) + "\n"


# --------------------------------------------------------------------------
# the fixed clock
# --------------------------------------------------------------------------
class _Meta(type):
    def __instancecheck__(cls, obj):
        return isinstance(obj, cls._real)

    def __subclasscheck__(cls, sub):
        return issubclass(sub, cls._real)


def install_clock(now: real_datetime) -> None:
    class FakeDate(real_date, metaclass=_Meta):
        _real = real_date

        @classmethod
        def today(cls):
            return real_date(now.year, now.month, now.day)

    class FakeDatetime(real_datetime, metaclass=_Meta):
        _real = real_datetime

        @classmethod
        def now(cls, tz=None):
            return now

        @classmethod
        def today(cls):
            return now

    for name, mod in list(sys.modules.items()):
        if name == "untis" or name.startswith("untis."):
            if getattr(mod, "date", None) in (real_date,) or isinstance(
                    getattr(mod, "date", None), _Meta):
                mod.date = FakeDate
            if getattr(mod, "datetime", None) in (real_datetime,) or isinstance(
                    getattr(mod, "datetime", None), _Meta):
                mod.datetime = FakeDatetime


def import_untis(pkg_dir: str):
    sys.path.insert(0, pkg_dir)
    import untis.main  # noqa: F401  (imports nearly everything)
    import untis.now, untis.dayinfo, untis.school_picker, untis.setup_wizard  # noqa
    import untis.http_transport, untis.untis_client, untis.scraper  # noqa


def install_fake(scenario: dict) -> None:
    import httpx
    from golden.fake import FakeUntis
    fake = FakeUntis(scenario)
    for cls in (httpx.AsyncClient, httpx.Client):
        orig = cls.__init__

        def init(self, *a, __orig=orig, **kw):
            if kw.get("transport") is None:
                kw["transport"] = httpx.MockTransport(fake.handler)
            __orig(self, *a, **kw)
        cls.__init__ = init
    from untis.untis_client import WebUntisClient

    async def no_throttle(self):
        return None
    WebUntisClient._throttle = no_throttle


# --------------------------------------------------------------------------
# one CLI run (in a fresh interpreter)
# --------------------------------------------------------------------------
def run_one(spec_path: str, result_path: str) -> None:
    spec = json.loads(Path(spec_path).read_text(encoding="utf-8"))
    os.environ.clear()
    os.environ.update(spec["env"])
    import time
    time.tzset()
    os.umask(0o022)
    os.chdir(spec["cwd"])
    out, err = io.StringIO(), io.StringIO()
    sys.stdout, sys.stderr = out, err
    sys.stdin = io.StringIO(spec.get("stdin", ""))
    import_untis(spec["pkg"])
    install_clock(real_datetime.fromisoformat(spec["now"]))
    install_fake(spec["scenario"])
    from untis.main import main
    sys.argv = ["untis", *spec["argv"]]
    try:
        code = main()
    except SystemExit as exc:
        code = exc.code if isinstance(exc.code, int) else (0 if exc.code is None else 1)
        if isinstance(exc.code, str):
            err.write(exc.code + "\n")
    Path(result_path).write_text(json.dumps(
        {"stdout": out.getvalue(), "stderr": err.getvalue(), "exit": code}), encoding="utf-8")


# --------------------------------------------------------------------------
# capture
# --------------------------------------------------------------------------
def make_pkg() -> str:
    pkg = tempfile.mkdtemp(prefix="untis-site-")
    shutil.copytree(REPO / "src" / "untis", Path(pkg) / "untis",
                    ignore=shutil.ignore_patterns("__pycache__"))
    return pkg


def sub_root(text: str, root: str) -> str:
    return text.replace(root, "$ROOT")


def strip_logs(text: str) -> str:
    return "".join(l for l in text.splitlines(keepends=True) if not LOG_LINE.match(l))


def snapshot_files(root: Path) -> list[dict]:
    out = []
    for p in sorted(root.rglob("*"), key=lambda p: p.relative_to(root).as_posix()):
        rel = p.relative_to(root).as_posix()
        mode = f"{stat.S_IMODE(p.lstat().st_mode):04o}"
        if p.is_dir():
            out.append({"path": rel, "type": "dir", "mode": mode})
            continue
        data = p.read_bytes()
        try:
            content, encoding = sub_root(data.decode("utf-8"), str(root)), "text"
        except UnicodeDecodeError:
            content, encoding = base64.b64encode(data).decode(), "base64"
        out.append({"path": rel, "type": "file", "mode": mode, "encoding": encoding,
                    "content": content})
    return out


def setup_sandbox(root: Path, case: dict) -> None:
    for d in ("home", "config", "data", "cwd"):
        (root / d).mkdir(mode=0o755)
    for rel, spec in (case.get("files") or {}).items():
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        content = spec["content"] if isinstance(spec, dict) and "content" in spec else spec
        if not isinstance(content, str):
            content = json.dumps(content, ensure_ascii=False, indent=2)
        path.write_text(content.replace("$ROOT", str(root)), encoding="utf-8")
        os.chmod(path, int(spec.get("mode", "0644"), 8) if isinstance(spec, dict) else 0o644)


def run_env(case_env: dict, root: Path) -> dict:
    env = {"HOME": "$ROOT/home", "XDG_CONFIG_HOME": "$ROOT/config",
           "XDG_DATA_HOME": "$ROOT/data", **BASE_ENV}
    for k, v in (case_env or {}).items():
        if v is None:
            env.pop(k, None)
        else:
            env[k] = v
    return {k: v.replace("$ROOT", str(root)) for k, v in env.items()}


def capture_cli(name: str, case: dict, pkg: str, scenarios: dict, out_dir: Path) -> None:
    from golden.scenarios import resolve
    root = Path(tempfile.mkdtemp(prefix="untis-golden-"))
    os.chmod(root, 0o755)
    try:
        setup_sandbox(root, case)
        result = None
        for run in [*(case.get("prepare") or []), case]:
            spec = {
                "argv": [a.replace("$ROOT", str(root)) for a in run["argv"]],
                "env": run_env({**(case.get("env") or {}), **(run.get("env") or {})}, root),
                "cwd": str(root / "cwd"),
                "stdin": run.get("stdin", ""),
                "now": run.get("now") or case.get("now") or DEFAULT_NOW,
                "scenario": resolve(scenarios[run.get("scenario") or case.get("scenario")
                                              or "school"], scenarios),
                "pkg": pkg,
            }
            with tempfile.TemporaryDirectory() as tmp:
                sp, rp = Path(tmp) / "spec.json", Path(tmp) / "result.json"
                sp.write_text(json.dumps(spec), encoding="utf-8")
                subprocess.run([sys.executable, "-I", "-W", "ignore", __file__,
                                "--run-one", str(sp), str(rp)], check=True,
                               start_new_session=True, timeout=120, env={})
                result = json.loads(rp.read_text(encoding="utf-8"))
        files = snapshot_files(root)
        base = out_dir / "cli" / name
        base.parent.mkdir(parents=True, exist_ok=True)
        (base.with_suffix(".args")).write_text(dumps(case), encoding="utf-8")
        (base.with_suffix(".golden")).write_text(sub_root(result["stdout"], str(root)),
                                                 encoding="utf-8")
        (base.with_suffix(".stderr")).write_text(
            sub_root(strip_logs(result["stderr"]), str(root)), encoding="utf-8")
        (base.with_suffix(".exit")).write_text(f"{result['exit']}\n", encoding="utf-8")
        (base.with_suffix(".files")).write_text(dumps(files), encoding="utf-8")
    finally:
        shutil.rmtree(root, ignore_errors=True)


def with_refs(x, shared: dict):
    """The case arguments with the shared fixtures (by identity) replaced
    by {"$ref": name}; they are stored once in func/shared/<name>.json."""
    for name, obj in shared.items():
        if x is obj:
            return {"$ref": name}
    if isinstance(x, list):
        return [with_refs(v, shared) for v in x]
    if isinstance(x, dict):
        return {k: with_refs(v, shared) for k, v in x.items()}
    return x


def capture_func(cases: list, out_dir: Path) -> None:
    from golden import cases_func
    shared_dir = out_dir / "func" / "shared"
    shared_dir.mkdir(parents=True, exist_ok=True)
    for name, obj in cases_func.SHARED.items():
        (shared_dir / f"{name}.json").write_text(dumps(obj), encoding="utf-8")
    for module, func, name, args, *rest in cases:
        kwargs = rest[0] if rest else {}
        base = out_dir / "func" / module / func / name
        base.parent.mkdir(parents=True, exist_ok=True)
        try:
            result = enc(cases_func.call(module, func, dec(args), dec(kwargs)))
        except Exception as exc:          # the error is the expected result
            result = enc(exc)
        (base.with_suffix(".input")).write_text(
            dumps(with_refs({"args": args, "kwargs": kwargs}, cases_func.SHARED)),
            encoding="utf-8")
        (base.with_suffix(".golden")).write_text(dumps(result), encoding="utf-8")


def capture(out_dir: Path) -> None:
    from golden import cases_cli, cases_func, scenarios
    if out_dir.exists():
        shutil.rmtree(out_dir)
    out_dir.mkdir(parents=True)
    all_scen = scenarios.all_scenarios()
    (out_dir / "fake").mkdir()
    for name, scen in all_scen.items():
        (out_dir / "fake" / f"{name}.json").write_text(
            json.dumps(scen, ensure_ascii=False, indent=1) + "\n", encoding="utf-8")

    pkg = make_pkg()
    try:
        # function cases run in this process, with the same environment
        os.environ.clear()
        os.environ.update({**BASE_ENV, "HOME": "/nonexistent/home",
                           "XDG_CONFIG_HOME": "/nonexistent/config",
                           "XDG_DATA_HOME": "/nonexistent/data"})
        import time
        time.tzset()
        import_untis(pkg)
        install_clock(real_datetime.fromisoformat(DEFAULT_NOW))
        capture_func(cases_func.cases(), out_dir)
        for name, case in cases_cli.cases().items():
            capture_cli(name, case, pkg, all_scen, out_dir)
    finally:
        shutil.rmtree(pkg, ignore_errors=True)


def main() -> int:
    if sys.argv[1:2] == ["--run-one"]:
        run_one(sys.argv[2], sys.argv[3])
        return 0
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--check", action="store_true",
                    help="capture into a temp dir and compare with go/testdata")
    ap.add_argument("--out", type=Path, default=TESTDATA)
    args = ap.parse_args()
    if not args.check:
        capture(args.out)
        print(f"wrote {args.out}")
        return 0
    with tempfile.TemporaryDirectory() as tmp:
        capture(Path(tmp) / "testdata")
        new = Path(tmp) / "testdata"
        old_files = {p.relative_to(args.out) for p in args.out.rglob("*") if p.is_file()}
        new_files = {p.relative_to(new) for p in new.rglob("*") if p.is_file()}
        bad = sorted(str(p) for p in old_files ^ new_files)
        bad += sorted(str(p) for p in old_files & new_files
                      if (args.out / p).read_bytes() != (new / p).read_bytes())
        for p in bad:
            print("differs:", p)
        print("identical" if not bad else "DIFFERENT")
        return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
