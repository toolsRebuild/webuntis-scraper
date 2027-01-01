# Porting `untis` from Python to Go

This document is the plan and, at the end, the report for the Go port of
the `untis` command-line tool. The Python package in `src/untis/` is the
single source of truth: the Go code in this directory must behave exactly
like it (stdout, stderr messages, exit codes, written files). Equivalence
is checked with golden files that are generated from the Python code
(`tools/capture_golden.py`) and replayed by the Go tests.

## 1. Inventory of the Python package

Entry points:

| Entry point | Where | What |
|---|---|---|
| `untis` console script | `pyproject.toml` → `untis.main:main` | the whole CLI |
| `python -m untis` | `src/untis/__main__.py` | same as `untis` |
| `untis init` | `main.main` dispatches to `setup_wizard.run(argv[2:])` | config/.env wizard |
| `untis --completion SHELL` | `completion.script` | prints a shell completion script |

Modules and their public API (private helpers that carry important
behaviour are listed in parentheses):

| Module | Public functions / classes |
|---|---|
| `__init__` | `__version__ = "1.0.0"` |
| `main` | `main()`; exit-code constants `EXIT_*`; (`_build_parser`, `_parse_args`, `_load_default_args`, `_async_main`, `_answer_who`, `_answer_question`, `_answer_now`, `_answer_changes`, `_live_loop`, `_describe_error`, `_legend_language`, argparse `type=` helpers) |
| `config` | `ScraperConfig` (dataclass, `derived_urls`, `to_dict`), `ConfigError`, `load_config`, `parse_keep`, `resolve_language`, constants `TRANSPORTS`, `VIEW_LANGUAGES`, `DEFAULT_KEEP_JSON`, path constants (`CONFIG_DIR`, `DATA_DIR`, `CACHE_PATH`, `CHANGES_PATH`, …); (`_project_root`, `_xdg_dir`, `_pick_dirs`, `_coerce_bool`, `_load_json`, `_secure_data_dirs`) |
| `privacy` | `ensure_private_dir`, `make_private`, `tighten_dir`, `write_private_text`, `is_readable_by_others` |
| `dates` | `homework_date`, `parse_date`, `week_range`, `active_spans`, `pick_school_day`, `trim_timetable`, `school_days`, `school_day_span`, `merge_timetables`, `parse_day_spec`, `resolve_from_to`, `school_day_window`, tables `WEEKDAY_NAMES`, `RELATIVE_DAYS` |
| `normalize` | `normalize_timetable_lesson`, `normalize_exam`, `normalize_homework`, `normalize_absence`, `normalize_message`, `normalize_timetable_grid`; (`_untis_date`, `_untis_time`, `_epoch_ms`, `_collect_elements`, `_own_class_removed`, `_no_teacher_left`) |
| `filters` | `parse_subjects`, `subject_names`, `keep`, `filter_payload` |
| `names` | `use_long_names`, `collect_names`, `names_from_filter`, `lookup`, `format_who` |
| `exporter` | `dump_json`, `write_json`, `write_latest`, `prune`, `export`; (`_strip_raw`) |
| `summary` | `tr`, `resolve_color`, `use_color`, `render_summary`, `render_legend`, `render_tests`, `render_homework`; (`_Style`, `_fmt_day`, `_shorts`, `_elements`, `_label`, `_rows_from_grid`, `_rows_from_lessons`, `_days_rows`, `_render_timetable`, `_render_oneline`, `_render_table`, `_draw_table`, `_live_state`, `_cache_age`, `_fmt_minutes`, `_minutes_between`, `_relative_day`, …) |
| `now` | `now_state`, `now_data`, `format_text`, `short_minutes`, `format_waybar`, `has_anything`, `target_day`, `answer` |
| `dayinfo` | `query_day`, `free_periods`, `day_info`, `format_answer`, `MIN_GAP_MINUTES` |
| `holidays` | `normalize_holiday`, `normalize_holidays`, `merge_breaks`, `upcoming`, `is_holiday`, `school_days_until`, `countdown`, `render_holidays` |
| `absences` | `absence_days`, `count_lessons`, `totals`, `status`, `range_label`, `render_absences` |
| `changes` | `snapshot`, `load`, `save`, `diff`, `format_change`, `notify` |
| `cache` | `CacheMiss`, `parse_duration`, `account_key`, `save`, `load`, `age_seconds`, `offline_window`, `slice_payload`, `from_cache` |
| `live` | `parse_interval`, `color_mode`, `format_interval`, `footer`, `frame`, `DEFAULT_INTERVAL`, `MIN_INTERVAL`, `CLEAR` |
| `completion` | `Option`, `short_help`, `options`, `bash_script`, `zsh_script`, `fish_script`, `script`, `SHELLS` |
| `mobile_key` | `one_time_code`, `parse` |
| `http_transport` | `HttpTransport` (`get`, `post_json`, `form_login`, `key_login`, `save_cookies`, `aclose`) |
| `untis_client` | `WebUntisClient` (`login`, `get_schoolyears`, `get_timetable_grid`, `get_own_classes`, `get_filter`, `get_timetable`, `get_exams`, `get_homework`, `get_absences`, `get_messages`, `close`, `user_display`), `WebUntisError`, `LoginError`, `AUTH_ERRORS`; (`_weeks`, `_decode_jwt_claims`, `_time_grid`, `_with_reasons`, `_school_year_bound`) |
| `scraper` | `Scraper.run` (window logic, school-day counting, `--tomorrow`/`--next` look-ahead, module fallbacks) |
| `browser` | `BrowserSession`, `chromium_args` (Playwright + stealth) |
| `setup_wizard` | `run`, `parse_webuntis_url`, `search_schools`, `schools_on_server`, `describe_school`, `update_config`, `update_env`, `verify_login`, `school_target`, `SetupError` |
| `school_picker` | `Picker` (`type`, `backspace`, `clear`, `move`, `stale`, `refresh`, `choice`, `render`), `parse_keys`, `run`, `available`, `pick`, `looks_like_url`, `describe` |

## 2. Third-party dependencies

| Python dependency | Used for | Go equivalent |
|---|---|---|
| `httpx` (async client, cookies, MockTransport) | HTTP transport, school search | `net/http` + `net/http/cookiejar`; tests inject an `http.RoundTripper` |
| `python-dotenv` (`dotenv_values`) | reading `.env` | small hand-written parser in `internal/config` that mirrors `dotenv_values` for the syntax the project writes and documents (`KEY=value`, quotes, `export`, comments) |
| `playwright`, `playwright-stealth` | browser transport / fallback login | **not ported** (see "Features not ported") |
| `argparse` (stdlib) | CLI parsing, `--help`, usage errors, completion | `internal/argparse`: a small re-implementation of the argparse features the CLI uses (prefix matching, `--x=value`, short flags, `BooleanOptionalAction`, mutually exclusive groups, `nargs="?"`, `extend`, the Python 3.13 help/usage formatter) |
| `textwrap` (stdlib) | wrapping help texts, homework/absence text | `internal/pytext.Wrap`, a port of `textwrap.TextWrapper` (incl. hyphen breaking) |
| `json` (stdlib) | payloads, cache, snapshot, config | `internal/pyjson`: insertion-ordered JSON values and an encoder that reproduces `json.dumps` byte for byte (`ensure_ascii=False`, `indent`, separators, float `repr`) |
| `shlex.split` | `UNTIS_DEFAULT_ARGS`, string `default_args` | `internal/pytext.ShlexSplit` (POSIX mode) |
| `hashlib.sha1` | homework keys in the `--changes` snapshot | `crypto/sha1` |
| `logging` | log lines on stderr | `log/slog`-free minimal logger in `internal/logx` using the same format; log lines are not part of the golden contract (see below) |
| `termios`/`tty`/`select` | live school search in `untis init` | `golang.org/x/term` for raw mode; the picker state machine is pure Go |
| `subprocess` (`notify-send`/`osascript`) | `--notify` | `os/exec` |

## 3. Planned Go layout

```
go/
  cmd/untis/main.go          # thin wrapper around cli.Main
  internal/pyjson            # ordered JSON values, Python json.dumps/loads semantics, truthiness
  internal/pytext            # textwrap, shlex, code-point helpers (len/ljust/slicing)
  internal/argparse          # the argparse subset the CLI needs (parsing + help/usage)
  internal/logx              # logging.basicConfig look-alike
  internal/privacy           # privacy.py
  internal/config            # config.py (+ .env parser)
  internal/dates             # dates.py
  internal/normalize         # normalize.py
  internal/filters           # filters.py
  internal/names             # names.py
  internal/exporter          # exporter.py
  internal/summary           # summary.py
  internal/now               # now.py
  internal/dayinfo           # dayinfo.py
  internal/holidays          # holidays.py
  internal/absences          # absences.py
  internal/changes           # changes.py
  internal/cache             # cache.py
  internal/live              # live.py
  internal/completion        # completion.py
  internal/mobilekey         # mobile_key.py
  internal/client            # http_transport.py + untis_client.py (HTTP transport only)
  internal/scraper           # scraper.py
  internal/setup             # setup_wizard.py + school_picker.py
  internal/cli               # main.py
  internal/golden            # test helpers: golden walking, fake WebUntis server, diffs
  testdata/                  # golden files generated by tools/capture_golden.py
```

Dependency order (leaves first): pyjson, pytext → argparse, logx, privacy
→ config → dates, normalize, filters, names, exporter → summary → now,
dayinfo, holidays, absences, changes, cache, live, completion → client →
scraper → setup → cli.

## 4. Python features that need special care

* **Dynamic payloads.** The payload is a tree of dicts built from raw API
  JSON and is written to disk in insertion order. Go uses an ordered JSON
  value model (`pyjson.Object`) for it instead of structs, so key order,
  pass-through of unknown API fields and Python's `dict.get(...) or ...`
  idioms carry over exactly. Truthiness (`""`, `0`, `[]`, `{}`, `None` are
  false) is implemented once in `pyjson.Truthy`.
* **`json.dumps` output.** `ensure_ascii=False`, `indent=2` / compact
  separators / default `", "`+`": "` separators, float `repr`
  (`1.0`, `1e-05`, `1e+16`), big integers kept as written.
* **Strings are code points.** `len`, `ljust`, `[:80]`, `[11:16]` and
  `textwrap` work on runes, not bytes.
* **Dates.** `date.fromisoformat` (accepts `YYYY-MM-DD`, `YYYYMMDD`,
  week dates in 3.11+), `weekday()`, `isocalendar()`, `strftime`
  (`%d.%m.`), `datetime.fromisoformat`, `fromtimestamp` (local time zone).
* **Sorting.** `sorted()` is stable and compares tuples element-wise, with
  `None` vs `str` comparisons raising `TypeError` in Python. Go uses
  `slices.SortStableFunc` with the same keys.
* **`min`/`max` with defaults** and string comparison of `"HH:MM"` times.
* **Exceptions → errors.** `ValueError` for parsing helpers, `ConfigError`,
  `CacheMiss`, `WebUntisError`/`LoginError`, `SetupError`,
  `DefaultArgsError`; each gets a Go error type so `_describe_error` can map
  it to the same exit code and message.
* **argparse.** Exact usage/help formatting (width from `COLUMNS`), error
  messages (`argument --x: …`, `unrecognized arguments`, `ambiguous
  option`, `not allowed with argument`, `invalid choice`), prefix matching
  of long options, `SUPPRESS` defaults to detect explicitly given options.
* **Clock.** `date.today()` / `datetime.now()` are injected (`cli.Env`), so
  golden runs use a fixed time.
* **Terminal width.** `shutil.get_terminal_size` → `COLUMNS`, then the
  terminal, then the fallback.

## 5. Golden tests

`tools/capture_golden.py` runs the Python implementation and writes
`go/testdata/`:

* `testdata/func/<module>/<function>/<case>.input` – JSON list of
  arguments, `.golden` – the result in the canonical serialisation
  described in `tools/capture_golden.py` (ordered JSON; dates, tuples,
  sets and errors tagged explicitly).
* `testdata/cli/<case>.args` – JSON: argv, environment, files to create,
  fixed clock and the fake WebUntis scenario; `.golden` – stdout,
  `.stderr` – stderr without log lines, `.exit` – exit code, `.files` –
  every file the run left in the sandbox.
* `testdata/fake/` – the fake WebUntis data both sides serve (no real
  servers, no credentials).

Results of the type-analysis step and the final report follow below.
