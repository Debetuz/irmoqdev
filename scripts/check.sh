#!/usr/bin/env bash
# check.sh - kod tekşiruvi bitta buyruqda; faqat xatolar va har qismga bir qator yakun çiqadi.
#   quick          yig'iş, vet, gofmt, uzun tire va testlar (~1 daqiqa); api va brauzer testlaridan faqat özgargan test fayllari
#   full           hamma test, brauzer va PostgreSQL bilan (~6 daqiqa); vaqtinçalik PostgreSQL özi oçiladi va yopiladi
#   staged         git hook: commitga tayyorlangan fayllar
#   message <fayl> git hook: commit xabari
#   hooks          git hook'larni şu repozitoriyning hamma worktree papkasida yoqiş
# Çiqiş kodi: 0 - ötdi, 1 - xato, 3 - yuk ostida yiqilib, yolg'iz qayta yuritilganda ötgan test bor (sababini qarang).
# IRMOQ_PG_BIN - PostgreSQL dasturlari papkasi (topilmasa), IRMOQ_CHECK_LOG - jurnallar papkasi.
set -uo pipefail
mode=${1:-quick}
root=$(git rev-parse --show-toplevel) || exit 1
cd "$root" || exit 1
bad=0
fail() { bad=1; echo "XATO: $*"; }

code=('*.go' '*.js' '*.css' '*.html' '*.ps1' '*.cmd' '*.sh' '*.md' '*.yaml' '*.yml' '*.json' '*.tengo' '*.sql' '.githooks/*'
  ':(exclude)api/ui/i18n/*' ':(exclude)telegram/*' ':(exclude)*/testdata/*')

# Uzun tire faqat köpayganda xato: eski qatorni tuzatgan odam undagi eski tire uçun töxtatilmaydi.
dashes() { # git diff argumentlari
  git -c core.quotepath=off diff -U0 --no-color --no-ext-diff "$@" -- "${code[@]}" 2>/dev/null | LC_ALL=C awk '
    function cnt(s) { return gsub(/\342\200[\223\224]/, "", s) }
    function flush() { if (net > 0) printf "%s", out; net = 0; out = "" }
    /^\+\+\+ / { flush(); f = substr($0, 7); next }
    /^--- / { next }
    /^@@/ { split($3, a, ","); ln = substr(a[1], 2) + 0; next }
    /^-/ { net -= cnt($0); next }
    /^\+/ { n = cnt($0); if (n) { net += n; out = out "  " f ":" ln "\n" } ln++ }
    END { flush() }'
}
check_dashes() {
  local d; d=$(dashes "$@")
  [ -z "$d" ] || { fail "uzun tire, oddiy '-' yozing (matnda şart bölsa \\u2014):"; echo "$d" | head -20; }
}
check_vet() { # papkalar
  local pkgs out
  [ $# -gt 0 ] || return 0
  # Hamma fayli boşqa tizim yoki teg uçun bölgan papkani vet xato deydi - u ötkazib yuboriladi.
  pkgs=$(go list -e -f '{{if or .GoFiles .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' "$@") || { fail "go list"; return; }
  [ -n "$pkgs" ] || return 0
  # shellcheck disable=SC2086
  out=$(go vet $pkgs 2>&1) || { fail "go vet"; echo "$out" | head -40; }
}

staged() {
  local f out dirs=()
  while IFS= read -r f; do
    out=$(git show ":$f" | gofmt -l 2>&1)
    [ -z "$out" ] || fail "gofmt: $f ${out#<standard input>}"
    dirs+=("./$(dirname "$f")")
  done < <(git -c core.quotepath=off diff --cached --name-only --diff-filter=ACMR -- '*.go')
  check_dashes --cached
  [ ${#dirs[@]} -eq 0 ] || { mapfile -t dirs < <(printf '%s\n' "${dirs[@]}" | sort -u); check_vet "${dirs[@]}"; }
}

message() {
  local text
  text=$(sed '/^# -* >8 -*$/,$d; /^#/d' "$1")
  if grep -qiE '^(co-authored-by|signed-off-by|generated-by|assisted-by):|generated with|noreply@(anthropic|openai)' <<<"$text" || grep -qF '🤖' <<<"$text"; then
    fail "commit xabarida SI yoki hammuallif belgisi bor - olib taşlang (CLAUDE.md, «Iş tartibi»)"
  fi
  if LC_ALL=C grep -q $'\xe2\x80[\x93\x94]' <<<"$text"; then fail "commit xabarida uzun tire bor - oddiy '-' yozing"; fi
}

# --- quick va full ---------------------------------------------------------------------------------------------------
build_checks() {
  local base f out idx
  base=$(git merge-base HEAD origin/main) || { fail "origin/main topilmadi: git fetch origin"; return; }
  # Yangi, git'ga qöşilmagan fayllar ham tekşirilsin: haqiqiy indeksga tegmay, nusxasida belgilanadi.
  idx="$log/index"
  cp "$(git rev-parse --git-path index)" "$idx"
  export GIT_INDEX_FILE="$idx"
  git add -N . 2>/dev/null
  mapfile -t changed < <(git -c core.quotepath=off diff --name-only --diff-filter=ACMR "$base" -- 2>/dev/null)
  check_dashes "$base"
  unset GIT_INDEX_FILE
  for f in "${changed[@]}"; do
    [[ $f == *.go ]] || continue
    out=$(tr -d '\r' <"$f" | gofmt -l 2>&1)
    [ -z "$out" ] || fail "gofmt: $f ${out#<standard input>}"
  done
  out=$(go build ./... 2>&1) || { fail "go build"; echo "$out" | head -40; return; }
  out=$(CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./... 2>&1) || { fail "Windows yig'işi (CGO'siz)"; echo "$out" | head -40; }
  check_vet ./...
}

# Yiqilgan testning öz xabarlari: -test.v da ular "=== RUN" bilan "--- FAIL" orasida turadi.
show_failure() { # jurnal test
  tr -d '\r' <"$1" | awk -v t="$2" '
    $1 == "===" && $2 == "RUN" { split($3, p, "/"); on = (p[1] == t) }
    on && /^ *[^ ]+_test\.go:[0-9]+: / { if (++n <= 12) print "    " substr($0, 1, 300) }
    index($0, "--- FAIL: " t " ") == 1 { exit }'
}

shard() { # nom dastur papka qism qismlar_soni [baza]
  local name=$1 bin=$2 dir=$3 rc fails again="" t l="$log/$1.log"
  [ -z "${6:-}" ] || export IRMOQ_TEST_DATABASE_URL="$6"
  cd "$dir" || return 1
  "$bin" -test.list . | tr -d '\r' | grep -E '^(Test|Example|Fuzz)' | LC_ALL=C sort | awk -v n="$4" -v k="$5" 'NR % k == n % k' >"$log/$name.names"
  # Röyxat olinmasa hamma test "ötdi" bölib körinmasin.
  [ "$(wc -l <"$log/$name.names")" -ge 20 ] || { echo "XATO: $name - testlar röyxati olinmadi"; return 1; }
  "$bin" -test.count=1 -test.v -test.timeout 25m -test.run "^($(paste -sd'|' "$log/$name.names"))\$" >"$l" 2>&1
  rc=$?
  fails=$(tr -d '\r' <"$l" | sed -nE 's/^--- FAIL: ([^ ]+) .*/\1/p')
  echo "$name: $(grep -c '^--- PASS' "$l") ötdi, $(grep -c '^--- SKIP' "$l") ötkazib yuborildi, $(grep -c . <<<"$fails") yiqildi (${SECONDS} s)"
  [ $rc -ne 0 ] || return 0
  if [ -z "$fails" ] || grep -q '^panic:' "$l"; then
    grep -m1 -A12 '^panic:' "$l" || tail -5 "$l"
    echo "XATO: $name testlari oxirigaça yurmadi, jurnal: $l"
    return 1
  fi
  for t in $fails; do
    echo "  yiqildi: $t"
    show_failure "$l" "$t"
    if "$bin" -test.count=1 -test.v -test.timeout 10m -test.run "^$t\$" >"$log/$name.$t.log" 2>&1; then
      echo "  BEQAROR: $t yolg'iz qayta yuritilganda ötdi"
    else
      again="$again $t"
    fi
  done
  echo "  jurnal: $l"
  [ -z "$again" ] || { echo "XATO: yolg'iz ham yiqildi:$again"; return 1; }
  return 3
}

go_tests() { # nom [bazali]: api va brauzerdan boşqa paketlar
  local l="$log/$1.log" rc args=()
  # Bazali testlar bitta bazani navbat bilan işlatadi (AGENTS.md, "Build, test, verify").
  [ -z "${2:-}" ] || { export IRMOQ_TEST_DATABASE_URL="$2"; args=(-count=1 -p 1); }
  # shellcheck disable=SC2046
  go test -timeout 25m "${args[@]}" $(go list ./... | grep -vE '/irmoqdev/api$|/internal/uitest$') >"$l" 2>&1
  rc=$?
  echo "$1: $(grep -c '^ok' "$l") paket ötdi (${SECONDS} s)"
  [ $rc -eq 0 ] || { grep -v 'INFO http' "$l" | grep -E -A6 '^ *--- FAIL|^panic:|(build|setup) failed|^[^ ]+\.go:[0-9]+:[0-9]+: ' | head -60; echo "XATO: $1, jurnal: $l"; return 1; }
}

changed_tests() { # papka: özgargan test fayllaridagi testlar
  local dir=$1 f names="" l
  l="$log/$(basename "$dir").log"
  for f in "${changed[@]}"; do
    [[ $(dirname "$f") == "$dir" && $f == *_test.go ]] && names="$names $(sed -nE 's/^func (Test[A-Za-z0-9_]+)\(t .*/\1/p' "$f")"
  done
  names=$(xargs -n1 <<<"$names" | sort -u | grep -v '^TestMain$')
  [ -n "$names" ] || return 0
  IRMOQ_UITEST=1 go test -v -timeout 15m "./$dir" -run "^($(paste -sd'|' <<<"$names"))\$" >"$l" 2>&1
  local rc=$?
  echo "$dir, özgargan test fayllari: $(grep -c '^--- PASS' "$l") ötdi, $(grep -c '^--- SKIP' "$l") ötkazib yuborildi (${SECONDS} s)"
  [ $rc -eq 0 ] && return 0
  for f in $(tr -d '\r' <"$l" | sed -nE 's/^--- FAIL: ([^ ]+) .*/\1/p'); do echo "  yiqildi: $f"; show_failure "$l" "$f"; done
  echo "XATO: $dir, jurnal: $l"
  return 1
}

find_pg() {
  local d
  # Disk harflari sanab çiqiladi: Git Bash'da /[c-z]/ şabloni disklarni topmaydi.
  while IFS= read -r d; do
    if [ -n "$d" ] && ls "$d"/initdb* >/dev/null 2>&1 && ls "$d"/pg_ctl* >/dev/null 2>&1; then echo "$d"; return 0; fi
  done < <(
    echo "${IRMOQ_PG_BIN:-}"
    dirname "$(command -v pg_ctl 2>/dev/null || echo /yoq/x)"
    ls -d /usr/lib/postgresql/*/bin {/c,/d,/e,/f,/g}/"Program Files"/PostgreSQL/*/bin 2>/dev/null | sort -rV
  )
  return 1
}
pgdir=""
stop_pg() {
  # Yol qulf faylidan öqilgan bölişi mumkin: faqat özimiz yaratgan vaqtinçalik papka öçiriladi.
  [[ $pgdir == */tmp.*/data ]] || { pgdir=""; return 0; }
  "$pgbin/pg_ctl" -D "$pgdir" -w stop -m immediate >/dev/null 2>&1
  rm -rf "$(dirname "$pgdir")"
  pgdir=""
}
start_pg() { # bazalar
  local port db try
  pgdir=$(mktemp -d)/data
  echo "$pgdir" >"$lock/pg"
  # Til tizimniki: "C" da PostgreSQL kirill harflarining katta-kiçigini ajratmaydi va qidiruv testlari yiqiladi.
  "$pgbin/initdb" -D "$pgdir" -U irmoq -A trust -E UTF8 -N >"$log/pg.log" 2>&1 || { pgdir=""; return 1; }
  for try in 1 2 3 4 5; do
    port=$((20000 + RANDOM % 20000))
    # Çiqiş faylga: quvurga ulansa, server uni uşlab turadi va buyruq qaytmaydi.
    "$pgbin/pg_ctl" -D "$pgdir" -w -l "$log/pgserver.log" -o "-p $port -c listen_addresses=127.0.0.1 -c max_connections=400 -c fsync=off" start >>"$log/pg.log" 2>&1 && break
    [ $try -lt 5 ] || return 1
  done
  for db in "$@"; do "$pgbin/createdb" -h 127.0.0.1 -p "$port" -U irmoq "$db" >>"$log/pg.log" 2>&1 || return 1; done
  pgurl="postgres://irmoq@127.0.0.1:$port/%s?sslmode=disable"
}

# Ikki töliq tekşiruv birga yurmasin: kompyuter yuklansa, vaqtga bog'liq testlar yolg'ondan yiqiladi.
lock=""
take_lock() {
  local l owner said=""
  l="$(cd "$(git rev-parse --git-common-dir)" && pwd)/irmoq-check.lock"
  until mkdir "$l" 2>/dev/null; do
    owner=$(cat "$l/pid" 2>/dev/null)
    if [ -n "$owner" ] && ! kill -0 "$owner" 2>/dev/null; then
      # Majburan töxtatilgan tekşiruvdan qolgan PostgreSQL ham yopiladi.
      pgdir=$(cat "$l/pg" 2>/dev/null)
      [ -z "$pgdir" ] || { pgbin=$(find_pg) && stop_pg; }
      rm -rf "$l"
      continue
    fi
    [ -n "$said" ] || { echo "Boşqa töliq tekşiruv ketyapti ($(cat "$l/where" 2>/dev/null)), kutilmoqda"; said=1; }
    sleep 5
  done
  lock=$l
  echo $$ >"$l/pid"
  echo "$root" >"$l/where"
}
cleanup() { stop_pg; [ -z "$lock" ] || rm -rf "$lock"; }

run_parts() { # fondagi qismlarni kutadi
  local p rc
  for p in "$@"; do
    wait "$p"; rc=$?
    case $rc in 0) ;; 3) flaky=1 ;; *) bad=1 ;; esac
  done
}

checks() {
  local pids=() flaky=0 n
  log=${IRMOQ_CHECK_LOG:-$(mktemp -d)}
  mkdir -p "$log"
  unset IRMOQ_TEST_DATABASE_URL IRMOQ_UITEST
  trap cleanup EXIT
  trap 'exit 130' INT TERM
  [ "$mode" = quick ] || take_lock
  SECONDS=0
  build_checks
  [ $bad -eq 0 ] || { echo "Testlar boşlanmadi"; exit 1; }
  echo "yig'iş, vet, gofmt: ötdi (${SECONDS} s)"
  if [ "$mode" = quick ]; then
    go_tests "paketlar" & pids+=($!)
    changed_tests api & pids+=($!)
    changed_tests internal/uitest & pids+=($!)
    run_parts "${pids[@]}"
    echo "Yurmagani: api va brauzerning qolgan testlari, PostgreSQL testlari - bular full rejimida"
  else
    go test -c -o "$log/api.exe" ./api & pids+=($!)
    go test -c -o "$log/ui.exe" ./internal/uitest & pids+=($!)
    run_parts "${pids[@]}"
    [ $bad -eq 0 ] || { echo "XATO: test dasturi yig'ilmadi"; exit 1; }
    pgurl=""
    if pgbin=$(find_pg); then
      start_pg api1 api2 api3 rest || { echo "XATO: vaqtinçalik PostgreSQL oçilmadi, jurnal: $log/pg.log"; exit 1; }
    else
      echo "DIQQAT: PostgreSQL topilmadi, uning testlari ötkazib yuboriladi (IRMOQ_PG_BIN ni bering)"
    fi
    url() { [ -z "$pgurl" ] || printf "$pgurl" "$1"; }
    pids=()
    for n in 1 2 3; do (trap - EXIT; IRMOQ_UITEST=1 shard "api$n" "$log/api.exe" "$root/api" $n 3 "$(url api$n)") & pids+=($!); done
    for n in 1 2; do (trap - EXIT; export IRMOQ_UITEST=1; shard "ui$n" "$log/ui.exe" "$root/internal/uitest" $n 2) & pids+=($!); done
    (trap - EXIT; go_tests "paketlar" "$(url rest)") & pids+=($!)
    run_parts "${pids[@]}"
  fi
  [ "$(git config core.hooksPath)" = .githooks ] || echo "Eslatma: git hook'lar yoqilmagan - bash scripts/check.sh hooks"
  if [ $bad -ne 0 ]; then echo "YIQILDI (${SECONDS} s), jurnallar: $log"; exit 1; fi
  if [ $flaky -ne 0 ]; then echo "BEQAROR TEST BOR (${SECONDS} s), jurnallar: $log"; exit 3; fi
  echo "ÖTDI (${SECONDS} s)"
  stop_pg # u jurnalni oçiq tutadi, Windows'da papka öçmay qolardi
  [ -n "${IRMOQ_CHECK_LOG:-}" ] || rm -rf "$log"
}

case "$mode" in
  staged) staged ;;
  message) message "${2:?xabar fayli}" ;;
  hooks) git config core.hooksPath .githooks && echo "git hook'lar yoqildi (hamma worktree uçun)" ;;
  quick | full) checks ;;
  *) echo "nomaʼlum rejim: $mode (quick, full, staged, message, hooks)" >&2; exit 2 ;;
esac
exit $bad
