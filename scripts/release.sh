#!/usr/bin/env bash
# Release helpers for the Go version of untis. Run from anywhere; paths
# are relative to the repo.
#
#   release.sh version            print the version (src/untis/__init__.py)
#   release.sh check TAG          fail unless TAG is v<version> and the Go version matches
#   release.sh build GOOS GOARCH [GOARM]   pack untis for one platform into release/
#   release.sh all                pack untis for every platform in TARGETS
#   release.sh targets            list TARGETS (GOOS/GOARCH[/GOARM])
#   release.sh notes VERSION      print the CHANGELOG section of VERSION (release notes)
#   release.sh checksums          write release/SHA256SUMS
#
# Archive names: untis-VERSION-GOOS-ARCH.tar.gz (.zip on Windows), ARCH
# being the Go name plus "v7"/"v6" for 32-bit ARM, e.g.
# untis-1.1.0-linux-armv7.tar.gz. Each archive holds one folder with the
# untis binary, README.txt and LICENSE. webuntis-frontend downloads these files,
# so keep the names stable.
set -euo pipefail
export LC_ALL=C

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=$ROOT/release

# Every platform untis is built for: GOOS/GOARCH[/GOARM]. Keep it a
# superset of WEB_TARGETS in webuntis-frontend's scripts/release.sh.
TARGETS=(
  linux/amd64 linux/arm64 linux/arm/7 linux/arm/6 linux/386 linux/riscv64 linux/ppc64le linux/s390x linux/loong64
  windows/amd64 windows/arm64 windows/386
  darwin/amd64 darwin/arm64
  freebsd/amd64 freebsd/arm64 freebsd/386 freebsd/arm/7
  openbsd/amd64 openbsd/arm64 openbsd/386 openbsd/arm/7
  netbsd/amd64 netbsd/arm64 netbsd/386 netbsd/arm/7
  dragonfly/amd64
  illumos/amd64
  solaris/amd64
)

die() { echo "release.sh: $*" >&2; exit 1; }

# The Python package is the source of truth for the version.
version() {
  sed -n 's/^__version__ = "\(.*\)"$/\1/p' "$ROOT/src/untis/__init__.py"
}

go_version() {
  sed -n 's/^const Version = "\(.*\)"$/\1/p' "$ROOT/go/internal/cli/parser.go"
}

check() {
  local tag=$1 v gv
  v=$(version)
  gv=$(go_version)
  [[ -n $v ]] || die "no __version__ in src/untis/__init__.py"
  [[ $gv == "$v" ]] || die "Go version $gv (go/internal/cli/parser.go) differs from Python version $v"
  [[ $tag == "v$v" ]] || die "tag $tag does not match version $v (expected v$v)"
  grep -q "^## \[$v\]" "$ROOT/CHANGELOG.md" || die "CHANGELOG.md has no section for $v"
  echo "$v"
}

build() {
  local goos=$1 goarch=$2 goarm=${3:-} v
  v=$(version)
  local suffix=$goarch${goarm:+v$goarm}
  local name=untis-$v-$goos-$suffix
  local stage bin=untis
  [[ $goos == windows ]] && bin=untis.exe
  stage=$(mktemp -d)
  mkdir -p "$stage/$name" "$OUT"
  (cd "$ROOT/go" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch GOARM=$goarm \
    go build -trimpath -ldflags "-s -w" -o "$stage/$name/$bin" ./cmd/untis)
  cp "$ROOT/LICENSE" "$stage/$name/LICENSE"
  cat >"$stage/$name/README.txt" <<TXT
untis $v ($goos/$suffix), the Go version of the untis command line tool.

Put $bin somewhere in your PATH, then run:

  untis init      set up your school and login (tests the login first)
  untis           today's timetable

The Go version talks to WebUntis over plain HTTP only. Accounts that
need the browser login (2FA, SSO) need the Python version:
https://github.com/toolsRebuild/webuntis-scraper

License: GNU General Public License v2.0 (GPL-2.0-only), see LICENSE.
TXT
  if [[ $goos == windows ]]; then
    (cd "$stage" && zip -qr "$OUT/$name.zip" "$name")
    echo "$OUT/$name.zip"
  else
    tar -C "$stage" -czf "$OUT/$name.tar.gz" "$name"
    echo "$OUT/$name.tar.gz"
  fi
  rm -rf "$stage"
}

all() {
  local t goos goarch goarm
  for t in "${TARGETS[@]}"; do
    IFS=/ read -r goos goarch goarm <<<"$t"
    build "$goos" "$goarch" "$goarm"
  done
}

# notes VERSION: the changelog section, plus how to verify the downloads.
notes() {
  local v=$1
  awk -v v="$v" '
    $0 ~ "^## \\[" v "\\]" { on = 1; next }
    on && /^## \[/ { exit }
    on && /^\[/ { next }
    on { print }
  ' "$ROOT/CHANGELOG.md" | sed '/./,$!d'
  cat <<MD

### Downloads

\`untis-$v-OS-ARCH.tar.gz\` (\`.zip\` on Windows) holds the \`untis\` binary
for one platform; it needs nothing else installed. The Python version is
still installed with \`pipx install git+https://github.com/toolsRebuild/webuntis-scraper\`.
Verify downloads with \`sha256sum -c SHA256SUMS\`.
MD
}

checksums() {
  [[ -d $OUT ]] || die "nothing in $OUT"
  (cd "$OUT" && find . -maxdepth 1 -type f ! -name SHA256SUMS -printf '%f\n' | sort | xargs sha256sum >SHA256SUMS)
  echo "$OUT/SHA256SUMS"
}

case ${1:-} in
  version) version ;;
  check) check "${2:?tag}" ;;
  build) build "${2:?goos}" "${3:?goarch}" "${4:-}" ;;
  all) all ;;
  targets) printf '%s\n' "${TARGETS[@]}" ;;
  notes) notes "${2:?version}" ;;
  checksums) checksums ;;
  *) sed -n '2,18p' "$0"; exit 2 ;;
esac
