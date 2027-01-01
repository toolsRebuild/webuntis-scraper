# Changelog

All notable changes to this project. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions
follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- `untis init --mobile-key`: log in with the Untis Mobile key from your
  WebUntis profile instead of the password (`UNTIS_MOBILE_KEY` in `.env`).
  The password is then no longer stored. Python and Go; the Go library has
  `Account.MobileKey`.

## [1.3.0] - 2026-11-28

### Added

- The Go version is now also a library: `github.com/toolsRebuild/webuntis-scraper/go/untis`.
  Programs import it instead of shipping and running a separate `untis`
  binary; it runs the same code as the command, in-process, with the
  same options, output, files and exit codes.
  - `untis.Run(ctx, args, stdin)` runs any untis command line and returns
    its output and exit code.
  - `untis.Fetch`, `untis.Who`, `untis.SearchSchools` and `untis.Login`
    (`untis init` without a terminal) return typed results and an
    `*untis.Error` with a kind (config, login, unreachable, …).
  - Network requests follow the caller's context, so cancelling it stops
    a run.

## [1.2.0] - 2026-11-28

### Added

- `untis init --search NAME --list` prints the matching schools as JSON
  (`name`, `address`, `server`, `school` and `url`, the login page for
  `untis init --url`) and exits without changing anything. GUIs use it
  to show a school list to pick from (webuntis-frontend's login).
- The project is licensed under the GNU General Public License v2.0
  (`GPL-2.0-only`, see `LICENSE`). The release archives and the Python
  package include the license.

## [1.1.0] - 2026-11-28

The first release with downloads. Besides the Python package, `untis` now
comes as a single Go binary for every common platform: no Python, no
virtualenv and no Chromium needed.

### Added

- Go version of the whole CLI (`go/`). It behaves exactly like the Python
  version: same options, output, exit codes and files, checked by golden
  tests generated from the Python code (see `go/PORTING.md`).
- Release downloads `untis-VERSION-OS-ARCH.tar.gz` (`.zip` on Windows) for
  Linux, Windows, macOS, the BSDs, illumos and Solaris, with `SHA256SUMS`.
  `scripts/release.sh` builds them; pushing a `v*` tag publishes them.
- The Go version is also installable with
  `go install github.com/toolsRebuild/webuntis-scraper/go/cmd/untis@latest`.
- `--long` shows full names instead of short codes, `--who CODE` explains
  a short code (subject, teacher, room or class).
- `untis init` finds your school while you type.
- `--completion bash|zsh|fish` prints a shell completion script.
- `--lang de|en` for the day view, `--only` / `--except` to filter the
  views by subject, `--holidays` with a countdown to the next holiday.

### Not in the Go version

- The browser transport (Playwright). `--transport browser`,
  `--no-headless` and the browser fallback of `--transport auto` stop
  with the same "Chromium is not installed" error the Python version
  shows without Chromium. Accounts with 2FA or SSO need the Python
  version.

## [1.0.0]

The Python package as it was before the first tagged release (never
published as a download).

[1.3.0]: https://github.com/toolsRebuild/webuntis-scraper/releases/tag/v1.3.0
[1.2.0]: https://github.com/toolsRebuild/webuntis-scraper/releases/tag/v1.2.0
[1.1.0]: https://github.com/toolsRebuild/webuntis-scraper/releases/tag/v1.1.0
