"""CLI golden cases: name -> {"argv", "env", "files", "now", "scenario",
"stdin", "prepare": [runs before the compared one]}.

Paths: the sandbox root is $ROOT, with $ROOT/home (HOME), $ROOT/config
(XDG_CONFIG_HOME), $ROOT/data (XDG_DATA_HOME) and $ROOT/cwd (working dir).
"""
from __future__ import annotations

from .scenarios import MOBILE_KEY

CFG = "config/untis/config.json"
ENV = "config/untis/.env"
BASE_CFG = {"server": "x", "school": "demo_school", "username": "erika"}
GOOD_ENV = 'UNTIS_PASSWORD="s3cret"\n'


def configured(extra=None, env=GOOD_ENV, **more):
    files = {CFG: {**BASE_CFG, **(extra or {})}, ENV: {"content": env, "mode": "0600"}}
    files.update(more)
    return files


def cases() -> dict[str, dict]:
    c: dict[str, dict] = {}

    def add(name, argv, **kw):
        c[name] = {"argv": argv, **kw}

    # --- help, version, completion, parse errors (no config needed) --------
    help_env = {"XDG_CONFIG_HOME": "/home/user/.config", "XDG_DATA_HOME": "/home/user/.local/share"}
    add("help", ["-h"], env=help_env)
    add("help_long", ["--help"], env={**help_env, "COLUMNS": "140"})
    add("help_narrow", ["-h"], env={**help_env, "COLUMNS": "60"})
    add("help_abbrev", ["--he"], env=help_env)
    add("init_help", ["init", "--help"], env=help_env)
    add("init_help_narrow", ["init", "-h"], env={**help_env, "COLUMNS": "50"})
    add("version", ["-V"])
    add("version_long", ["--version", "--today"])
    for sh in ("bash", "zsh", "fish"):
        add(f"completion_{sh}", ["--completion", sh], env=help_env)
    add("completion_bad", ["--completion", "tcsh"])
    errors = {
        "err_oneline_table": ["--oneline", "--table"],
        "err_unknown": ["--frobnicate"],
        "err_unknown_positional": ["extra", "args"],
        "err_ambiguous": ["--no-"],
        "err_ambiguous2": ["--to", "mon", "--t"],
        "err_days_back": ["--days-back", "-1"],
        "err_days_back_nan": ["--days-back", "x"],
        "err_days_missing": ["--days-forward"],
        "err_mutex": ["--today", "--week"],
        "err_mutex_q": ["--start", "--free", "mon"],
        "err_date": ["--date", "31.02."],
        "err_from": ["--from", "someday"],
        "err_to_before": ["--from", "12.10.", "--to", "01.10."],
        "err_shortcut_days": ["--today", "--days-forward", "2"],
        "err_from_shortcut": ["--from", "mon", "--week"],
        "err_query_window": ["--start", "--today"],
        "err_sections_table": ["--tests", "--table"],
        "err_now_window": ["--now", "--week"],
        "err_waybar": ["--format", "waybar"],
        "err_changes_now": ["--changes", "--now"],
        "err_who_view": ["--who", "X", "-s"],
        "err_long_query": ["--long", "--end"],
        "err_only_now": ["--only", "MATH", "--now"],
        "err_only_empty": ["--only", " , "],
        "err_notify": ["--notify"],
        "err_live_changes": ["--live", "--changes"],
        "err_live_interval": ["--live", "30s"],
        "err_json_target": ["--json", "out.json"],
        "err_json_short": ["--json", "-", "-s"],
        "err_json_live": ["--json", "-", "--live"],
        "err_keep": ["--keep", "-2"],
        "err_keep_word": ["--keep=many"],
        "err_transport": ["--transport", "carrier-pigeon"],
        "err_format": ["--format=xml"],
        "err_max_age": ["--max-age", "soon"],
        "err_lang": ["--lang", "fr"],
        "err_query_day": ["--end", "someday"],
        "err_color": ["--color"],
        "err_short_cluster": ["-sX"],
    }
    for name, argv in errors.items():
        add(name, argv)

    # --- legend (no login) --------------------------------------------------
    add("legend", ["--legend"])
    add("legend_de", ["--legend", "--lang", "de"])
    add("legend_color", ["--legend", "--color", "always"])
    add("legend_config_lang", ["--legend"], files={CFG: {"language": "auto", "locale": "de-AT"}})
    add("legend_config_bad_lang", ["--legend"], files={CFG: {"language": "xx"}})

    # --- config problems -----------------------------------------------------
    add("no_config", ["-s"])
    add("config_not_object", ["-s"], files={CFG: {"content": "[1, 2]"}})
    add("config_invalid_json", ["-s"], files={CFG: {"content": "{\"server\": "}})
    add("config_bad_keep", ["-s"], files=configured({"keep_json": "lots"}))
    add("config_bad_transport", ["-s"], files=configured({"transport": "ftp"}))
    add("config_bad_language", ["-s"], files=configured({"language": "klingon"}))
    add("config_negative_days", ["-s"], files=configured({"days_forward": -2}))
    add("config_env_overrides", ["-s", "--today"], files=configured(
        {"server": "wrong"}, env="# comment\nexport UNTIS_SERVER=x\nUNTIS_SCHOOL='demo_school'\n"
        "UNTIS_USERNAME=erika  # trailing\nUNTIS_PASSWORD=\"s3cret\"\nEMPTY=\nNOVALUE\n"))
    add("config_password_missing", ["-s", "--today"], files=configured(env=""))
    add("config_custom_paths", ["-s", "--today", "--config", "$ROOT/home/c.json",
                                "--env", "$ROOT/home/e.env"],
        files={"home/c.json": {**BASE_CFG, "days_forward": "x", "headless": "no",
                               "unknown_key": 1, "pretty_json": "0"},
               "home/e.env": "UNTIS_PASSWORD=s3cret\n"})
    add("config_default_args", ["--today"], files=configured({"default_args": ["--short",
                                                                              "--week"]}))
    add("config_default_args_str", ["--no-short", "--oneline"],
        files=configured({"default_args": "--short --lang de"}))
    add("config_default_args_bad", ["-s"], files=configured({"default_args": [1, 2]}))
    add("config_default_args_forbidden", ["-s"], files=configured({"default_args": ["--config=x"]}))
    add("config_default_args_parse_error", ["-s"],
        files=configured({"default_args": ["--days-back", "x"]}))
    add("env_default_args", ["--today"], env={"UNTIS_DEFAULT_ARGS": "--oneline --lang 'de'"},
        files=configured())
    add("env_default_args_json_conflict", ["--json", "-", "--today"],
        env={"UNTIS_DEFAULT_ARGS": "-s --legend"}, files=configured())
    add("default_args_live_forbidden", ["-s"], env={"UNTIS_DEFAULT_ARGS": "--live"},
        files=configured())

    # --- the views ------------------------------------------------------------
    views = {
        "short_default": ["-s"],
        "short_today": ["-s", "--today"],
        "short_today_color": ["-s", "--today", "--color", "always"],
        "short_today_de": ["-s", "--today", "--lang", "de"],
        "short_tomorrow": ["-s", "--tomorrow"],
        "short_next": ["-s", "--next"],
        "short_week": ["-s", "--week"],
        "short_next_week": ["-s", "--next-week", "--color=always"],
        "short_date": ["-s", "--date", "08.10."],
        "short_date_iso": ["-s", "--date=2026-10-12"],
        "short_from_to": ["-s", "--from", "wed", "--to", "mon"],
        "short_from_only": ["-s", "--from", "fri"],
        "short_to_only": ["-s", "--to", "do"],
        "short_days": ["-s", "--days-forward", "3", "--days-back", "2"],
        "short_days_holidays": ["-s", "--days-forward", "16"],
        "short_calendar": ["-s", "--days-forward", "3", "--calendar-days"],
        "short_days_zero": ["-s", "--days-forward", "0"],
        "short_long": ["-s", "--week", "--long"],
        "short_only": ["-s", "--week", "--only", "MATH,eng", "--only", "Geography"],
        "short_except": ["-s", "--week", "--except", "math"],
        "oneline_week": ["--oneline", "--week"],
        "oneline_color": ["--oneline", "--days-forward", "8", "--color", "always"],
        "oneline_de": ["--oneline", "--week", "--lang", "de", "--long"],
        "table_week": ["--table", "--week"],
        "table_week_color": ["--table", "--week", "--color", "always"],
        "table_two_weeks": ["--table", "--from", "mon", "--to", "2026-10-16"],
        "table_de_legend": ["--table", "--today", "--lang", "de", "--legend"],
        "short_legend": ["-s", "--today", "--legend"],
        "tests": ["--tests"],
        "tests_color": ["-t", "--color", "always"],
        "tests_window": ["--exams", "--from", "01.09.", "--to", "31.10."],
        "tests_only": ["-t", "--only", "eng"],
        "homework": ["--homework"],
        "homework_window": ["-H", "--week"],
        "homework_color_narrow": ["-H", "--color", "always"],
        "absences": ["--absences"],
        "absences_window": ["-A", "--from", "01.09.", "--to", "30.09."],
        "holidays": ["--holidays"],
        "holidays_next": ["--holidays", "--next"],
        "sections_all": ["-t", "-H", "-A", "--holidays"],
        "sections_long": ["-t", "-H", "--long"],
        "json_stdout": ["--json", "-", "--today"],
        "json_stdout_raw": ["--json", "-", "--today", "--keep-raw", "--only", "MATH"],
        "json_stdout_holidays": ["--json", "-", "--holidays", "--no-short"],
        "no_json": ["-s", "--today", "--no-json"],
        "keep_zero": ["--today", "--keep", "0"],
        "write_files": ["--today"],
        "quiet_nothing": ["--today", "--no-json"],
        "transport_http": ["-s", "--today", "--transport", "http"],
        "form_login": ["-s", "--today", "--form-login"],
        "clear_session": ["-s", "--today", "--clear-session"],
        "verbose": ["-s", "--today", "-v"],
    }
    for name, argv in views.items():
        add(name, argv, files=configured())
    c["homework_color_narrow"]["env"] = {"COLUMNS": "50"}
    c["keep_zero"]["files"] = configured(**{
        "data/untis/out/untis_20260101_000000.json": "{}",
        "data/untis/out/notes.txt": "keep me"})
    add("keep_prune", ["--today", "--keep", "2"], files=configured(**{
        f"data/untis/out/untis_2026010{i}_000000.json": "{}" for i in range(1, 5)}))
    add("keep_all", ["--today", "--keep", "all"], files=configured(**{
        f"data/untis/out/untis_2026010{i}_000000.json": "{}" for i in range(1, 3)}))
    add("config_keep_and_compact", ["--today"], files=configured(
        {"keep_json": 1, "pretty_json": False, "include_raw": "yes"}, **{
            "data/untis/out/untis_20260101_000000.json": "{}"}))
    add("config_write_json_false", ["--today"], files=configured({"write_json": False}))
    add("config_write_json_false_forced", ["--today", "--json"],
        files=configured({"write_json": "false"}))
    add("config_output_dir_relative", ["--today"], files=configured({"output_dir": "exports"}))
    add("config_output_dir_absolute", ["--today"],
        files=configured({"output_dir": "$ROOT/home/exports"}))
    add("config_modules_off", ["-s", "--today"], files=configured(
        {"scrape_exams": False, "scrape_homework": "off", "scrape_absences": 0,
         "scrape_messages": "no", "scrape_holidays": True}))
    add("config_language_de", ["-s", "--today"], files=configured({"language": "de"}))
    add("config_language_auto", ["--oneline", "--week"],
        files=configured({"language": "auto", "locale": "de-AT"}))
    add("config_calendar_days", ["-s"], files=configured({"calendar_days": True,
                                                          "days_forward": 2}))
    add("config_days_back", ["--oneline"], files=configured({"days_back": 3,
                                                             "days_forward": 1}))

    # --- questions ------------------------------------------------------------
    q = {
        "q_start": ["--start"], "q_end": ["--end"], "q_free": ["--free"],
        "q_start_tomorrow": ["--start", "tomorrow"], "q_end_wed": ["--end", "wed"],
        "q_free_wed": ["--free", "mi"], "q_free_json": ["--free", "mon", "--format", "json"],
        "q_start_next": ["--start", "next"], "q_start_sat": ["--start", "sat"],
        "q_start_sat_json": ["--start", "sat", "--format", "json"],
        "q_end_date": ["--end", "08.10."], "q_start_cancelled_day": ["--start", "12.10."],
        "q_free_none": ["--free", "fri"],
    }
    for name, argv in q.items():
        add(name, argv, files=configured())
    add("q_start_next_evening", ["--start", "next"], files=configured(),
        now="2026-10-06T18:00:00")
    add("q_start_next_friday_evening", ["--start", "next"], files=configured(),
        now="2026-10-09T18:00:00")

    # --- --now at different times -------------------------------------------
    for hm, when in [("0600", "2026-10-06T06:00:00"), ("0800", "2026-10-06T08:00:00"),
                     ("0841", "2026-10-06T08:41:00"), ("1005", "2026-10-06T10:05:00"),
                     ("1040", "2026-10-06T10:40:00"), ("1300", "2026-10-06T13:00:00"),
                     ("1800", "2026-10-06T18:00:00"), ("sat", "2026-10-10T12:00:00"),
                     ("fri_eve", "2026-10-23T17:00:00")]:
        for fmt in ("text", "json", "waybar"):
            add(f"now_{fmt}_{hm}", ["--now", "--format", fmt], files=configured(), now=when)
        add(f"now_idle_{hm}", ["--now", "--idle-empty", "--format", "waybar"],
            files=configured(), now=when)
        add(f"now_idle_text_{hm}", ["--now", "--idle-empty"], files=configured(), now=when)
    add("now_christmas", ["--now"], files=configured(), now="2026-12-23T16:30:00")

    # --- --changes --------------------------------------------------------------
    add("changes_first", ["--changes"], files=configured())
    add("changes_none", ["--changes"], files=configured(),
        prepare=[{"argv": ["--changes"], "now": "2026-10-06T07:00:00"}])
    add("changes_found", ["--changes", "--notify"], files=configured(), scenario="changed",
        prepare=[{"argv": ["--changes"], "now": "2026-10-05T07:00:00", "scenario": "school"}])
    add("changes_other_account", ["--changes"], files=configured(),
        prepare=[{"argv": ["--changes", "--config", "$ROOT/home/other.json"]}],
        **{"_extra": None})
    c["changes_other_account"]["files"]["home/other.json"] = {**BASE_CFG, "server": "x",
                                                              "username": "erika",
                                                              "school": "other"}
    c["changes_other_account"].pop("_extra")
    add("changes_corrupt_snapshot", ["--changes"], files=configured(**{
        "data/untis/state/changes.json": "{\"version\": 1, \"saved_at\": "}))

    # --- cache: --offline / --max-age -------------------------------------------
    add("offline_no_cache", ["-s", "--offline"], files=configured())
    add("offline_after_fetch", ["-s", "--today", "--offline"], files=configured(),
        prepare=[{"argv": ["--week", "--no-json"], "now": "2026-10-06T08:00:00"}])
    add("offline_now", ["--now", "--offline"], files=configured(),
        prepare=[{"argv": ["--week", "--no-json"], "now": "2026-10-06T08:00:00"}])
    add("offline_not_covered", ["-s", "--next-week", "--offline"], files=configured(),
        prepare=[{"argv": ["--week"], "now": "2026-10-06T08:00:00"}])
    add("offline_other_account", ["-s", "--today", "--offline"],
        files=configured({"username": "max"}), prepare=[
            {"argv": ["--week", "--config", "$ROOT/home/erika.json"],
             "now": "2026-10-06T08:00:00"}])
    c["offline_other_account"]["files"]["home/erika.json"] = BASE_CFG
    add("max_age_fresh", ["-s", "--today", "--max-age", "2h"], files=configured(),
        prepare=[{"argv": ["--week"], "now": "2026-10-06T08:30:00"}])
    add("max_age_stale", ["-s", "--today", "--max-age", "10m"], files=configured(),
        prepare=[{"argv": ["--week"], "now": "2026-10-06T08:30:00"}])
    add("offline_sections", ["-t", "-H", "--offline"], files=configured(),
        prepare=[{"argv": ["-t", "-H", "--no-json"], "now": "2026-10-06T08:00:00"}])
    add("offline_tests_missing", ["-t", "--offline"], files=configured(),
        prepare=[{"argv": ["-H", "--no-json"], "now": "2026-10-06T08:00:00"}])
    add("offline_days_school", ["--oneline", "--offline", "--days-forward", "2"],
        files=configured(), prepare=[{"argv": ["--days-forward", "5", "--no-json"],
                                      "now": "2026-10-06T08:00:00"}])
    add("offline_tomorrow", ["-s", "--tomorrow", "--offline"], files=configured(),
        prepare=[{"argv": ["--days-forward", "5", "--no-json"], "now": "2026-10-06T08:00:00"}])
    add("cache_corrupt", ["-s", "--today", "--offline"], files=configured(**{
        "data/untis/cache/last.json": "not json"}))

    # --- --who --------------------------------------------------------------
    for name, code in [("who_teacher", "TCH1"), ("who_subject", "math"), ("who_long", "alpha"),
                       ("who_room", "aula"), ("who_class_teacher", "TCH10"),
                       ("who_unknown", "XYZ"), ("who_short", "Ma")]:
        add(name, ["--who", code], files=configured())
    add("who_offline_unknown", ["--who", "AULA", "--offline"], files=configured(),
        prepare=[{"argv": ["--today", "--no-json"]}])
    add("who_cached", ["--who", "R301"], files=configured(),
        prepare=[{"argv": ["--week", "--no-json"]}])

    # --- login and server problems --------------------------------------------
    add("bad_password", ["-s", "--today"], files=configured(env="UNTIS_PASSWORD=nope\n"))
    add("waf_http", ["-s", "--today", "--transport", "http"], files=configured(), scenario="waf")
    add("unreachable", ["-s", "--today"], files=configured(), scenario="unreachable")
    add("connect_error_later", ["-s", "--today"], files=configured(), scenario="down")
    add("rpc_fallback", ["-s", "--week"], files=configured(), scenario="rpc")
    add("rpc_fallback_table", ["--table", "--week", "--color", "always"], files=configured(),
        scenario="rpc")
    add("rpc_error", ["-s", "--week"], files=configured(), scenario="rpc_empty")
    add("rpc_error_now", ["--now"], files=configured(), scenario="rpc_empty")
    add("rpc_error_question", ["--end"], files=configured(), scenario="rpc_empty")
    add("broken_sections", ["-s", "--today"], files=configured(), scenario="broken")
    add("broken_sections_views", ["-t", "-H", "-A", "--holidays"], files=configured(),
        scenario="broken")
    add("broken_json", ["--json", "-", "--today"], files=configured(), scenario="broken")
    add("nodata", ["-s"], files=configured(), scenario="nodata")
    add("nodata_sections", ["-t", "-H", "-A", "--holidays"], files=configured(),
        scenario="nodata")
    add("nodata_tomorrow", ["-s", "--tomorrow"], files=configured(), scenario="nodata")
    add("parent", ["-s", "--today"], files=configured(), scenario="parent")
    add("teacher", ["--json", "-", "--today"], files=configured(), scenario="teacher")
    add("noperson", ["-s", "--today", "--transport", "http"], files=configured(),
        scenario="noperson")
    session = {"cookies": [{"name": "JSESSIONID", "value": "auth-old", "domain": "x.webuntis.com",
                            "path": "/WebUntis", "expires": -1, "httpOnly": True,
                            "secure": True, "sameSite": "Lax"},
                           {"name": "gone", "value": "1", "domain": "x.webuntis.com",
                            "path": "/", "expires": 1.0, "httpOnly": False, "secure": True,
                            "sameSite": "Lax"}],
               "origins": [{"origin": "https://x.webuntis.com", "localStorage": []}]}
    add("session_reused", ["-s", "--today"], files=configured(**{
        "data/untis/sessions/storage_state.json": session}))
    add("session_expired", ["-s", "--today"], scenario="expired", files=configured(**{
        "data/untis/sessions/storage_state.json": session}))
    add("session_cleared", ["-s", "--today", "--clear-session"], files=configured(**{
        "data/untis/sessions/storage_state.json": session}))
    add("session_corrupt", ["-s", "--today"], files=configured(**{
        "data/untis/sessions/storage_state.json": "garbage"}))
    add("permissions_fixed", ["--today", "--no-json"], files=configured(**{
        ENV: {"content": GOOD_ENV, "mode": "0644"},
        "data/untis/out/old.json": {"content": "{}", "mode": "0644"}}))

    # --- Untis Mobile key -------------------------------------------------------
    key_env = f'UNTIS_MOBILE_KEY="{MOBILE_KEY}"\n'
    wrong_env = 'UNTIS_MOBILE_KEY="AAAAAAAAAAAAAAAA"\n'
    add("key_login", ["-s", "--today"], files=configured(env=key_env))
    add("key_before_password", ["-s", "--today"], files=configured(env=GOOD_ENV + wrong_env))
    add("key_invalid", ["-s", "--today"], files=configured(env='UNTIS_MOBILE_KEY="n0pe"\n'))
    add("key_waf", ["-s", "--today"], files=configured(env=GOOD_ENV + key_env), scenario="waf")
    add("key_browser", ["-s", "--today", "--transport", "browser"],
        files=configured(env=key_env))
    add("key_no_headless", ["-s", "--today", "--no-headless"], files=configured(env=key_env))

    # --- untis init ------------------------------------------------------------
    login_url = "https://x.webuntis.com/WebUntis/?school=demo_school#/basic/login"
    add("init_url", ["init", "--url", login_url, "--username", "erika"], stdin="s3cret\n")
    add("init_url_bad_password", ["init", "--url", login_url, "--username", "erika"],
        stdin="wrong\n")
    add("init_no_verify", ["init", "--url", "x.webuntis.com/?school=demo_school", "--username",
                           "erika", "--no-verify", "--dir", "$ROOT/home/conf"],
        stdin='pa"ss\\word\n')
    add("init_search", ["init", "--search", "Demo", "--username", "erika"], stdin="s3cret\n")
    add("init_search_many", ["init", "--search", "HTL", "--username", "erika"], stdin="x\n")
    add("init_search_too_many", ["init", "--search", "Too", "--username", "erika"],
        stdin="x\n")
    add("init_search_error", ["init", "--search", "Err", "--username", "erika"], stdin="x\n")
    add("init_search_down", ["init", "--search", "Down", "--username", "erika"], stdin="x\n")
    add("init_search_bad_server", ["init", "--search", "Bad", "--username", "erika"],
        stdin="x\n")
    add("init_url_no_school", ["init", "--url", "https://x.webuntis.com/today",
                               "--username", "erika"], stdin="s3cret\n")
    add("init_url_no_school_many", ["init", "--url", "https://y.webuntis.com/today",
                                    "--username", "erika"], stdin="s3cret\n")
    add("init_bad_url", ["init", "--url", "https://example.com/", "--username", "u"],
        stdin="x\n")
    add("init_exists", ["init", "--url", login_url, "--username", "erika"], stdin="s3cret\n",
        files={CFG: {"server": "old", "days_forward": 5}})
    add("init_exists_force", ["init", "--url", login_url, "--username", "erika", "--force"],
        stdin="s3cret\n", files={CFG: {"server": "old", "days_forward": 5, "ä": "ö"},
                                 ENV: "FOO=bar\nUNTIS_PASSWORD=old\n  UNTIS_PASSWORD=x\n"})
    add("init_exists_broken", ["init", "--url", login_url, "--username", "erika", "--force"],
        stdin="s3cret\n", files={CFG: "{broken"})
    add("init_interactive_url", ["init"], stdin=f"{login_url}\n")
    add("init_interactive_exists_no", ["init", "--url", login_url], stdin="n\n",
        files={CFG: {"server": "old"}})
    add("init_interactive_eof", ["init"], stdin="")
    add("init_search_interactive", ["init", "--search", "HTL"], stdin="7\n")
    add("init_unknown_arg", ["init", "--bogus"])
    add("init_waf", ["init", "--url", login_url, "--username", "erika"], stdin="s3cret\n",
        scenario="waf")
    add("init_unreachable", ["init", "--url", login_url, "--username", "erika"],
        stdin="s3cret\n", scenario="unreachable")
    add("init_teacher", ["init", "--url", login_url, "--username", "erika"], stdin="s3cret\n",
        scenario="teacher")
    add("init_missing_password", ["init", "--url", login_url, "--username", "erika"])
    key_args = ["init", "--url", login_url, "--username", "erika", "--mobile-key"]
    add("init_key", key_args, stdin=MOBILE_KEY + "\n")
    add("init_key_link", key_args,
        stdin=f"untis://setschool?url=x.webuntis.com&school=demo_school&user=other&key={MOBILE_KEY}\n")
    add("init_key_replaces_password", [*key_args, "--force"], stdin=MOBILE_KEY + "\n",
        files={CFG: {"server": "old"}, ENV: "FOO=bar\nUNTIS_PASSWORD=old\n"})
    add("init_password_replaces_key", ["init", "--url", login_url, "--username", "erika",
                                       "--force"], stdin="s3cret\n",
        files={CFG: {"server": "old"}, ENV: key_env})
    add("init_key_wrong", key_args, stdin="AAAAAAAAAAAAAAAA\n")
    add("init_key_invalid", key_args, stdin="my-password!\n")
    add("init_key_missing", key_args)
    add("init_list", ["init", "--search", "HTL", "--list"])
    add("init_list_one", ["init", "--search", "Demo", "--list"])
    add("init_list_quoted", ["init", "--search", "Space", "--list"])
    add("init_list_none", ["init", "--search", "Nothing", "--list"])
    add("init_list_bad_server", ["init", "--search", "Bad", "--list"])
    add("init_list_too_many", ["init", "--search", "Too", "--list"])
    add("init_list_down", ["init", "--search", "Down", "--list"])
    add("init_list_no_search", ["init", "--list"])
    add("init_list_url", ["init", "--url", login_url, "--list"])
    add("init_list_exists", ["init", "--search", "Demo", "--list"],
        files={CFG: {"server": "old"}})
    return c
