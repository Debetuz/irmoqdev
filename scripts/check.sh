#!/usr/bin/env bash
# check.sh - kod tekşiruvi bitta buyruqda; faqat xatolar va har qismga bir qator yakun çiqadi.
#   quick          yig'iş, vet, gofmt, uzun tire va testlar (~1 daqiqa); api va brauzer testlaridan faqat özgargan test fayllari
#   full           hamma test, brauzer va PostgreSQL bilan (~6 daqiqa); vaqtinçalik PostgreSQL özi oçiladi va yopiladi
#   staged         git hook: commitga tayyorlangan fayllar
#   message <fayl> git hook: commit xabari
#   hooks [--force] git hook'larni şu repozitoriyning hamma worktree papkasida yoqiş (--force - boşqa hook'lar örniga)
# Çiqiş kodi: 0 - ötdi, 1 - xato, 3 - yuk ostida yiqilib, yolg'iz qayta yuritilganda ötgan test bor (sababini qarang),
# 4 - full PostgreSQL'siz yurdi: uning testlari ötkazib yuborilgan, bu commit yoki reliz uçun yetarli emas.
# IRMOQ_PG_BIN - PostgreSQL dasturlari papkasi (berilsa faqat şu qaraladi), IRMOQ_CHECK_LOG - jurnallar papkasi.
set -uo pipefail
mode=${1:-quick}
start=$PWD
root=$(git rev-parse --show-toplevel) || exit 1
cd "$root" || exit 1
bad=0
fail() { bad=1; echo "XATO: $*"; }

code=('*.go' '*.js' '*.css' '*.html' '*.ps1' '*.cmd' '*.sh' '*.md' '*.yaml' '*.yml' '*.json' '*.tengo' '*.sql' '.githooks/*'
  ':(exclude)api/ui/i18n/*' ':(exclude)telegram/*' ':(exclude)*/testdata/*')

# Uzun tire faqat köpayganda xato: eski qatorni tuzatgan odam undagi eski tire uçun töxtatilmaydi.
dashes() { # git diff argumentlari
  git -c core.quotepath=off -c core.safecrlf=false diff -U0 --no-color --no-ext-diff "$@" -- "${code[@]}" | LC_ALL=C awk '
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
  local d; d=$(dashes "$@") || { fail "git diff yiqildi, uzun tire tekşirilmadi"; return; }
  [ -z "$d" ] || { fail "uzun tire, oddiy '-' yozing (matnda şart bölsa \\u2014):"; echo "$d" | head -20; }
}
vetdir=.
check_vet() { # papkalar (vetdir içida)
  local pkgs out
  [ $# -gt 0 ] || return 0
  # Hamma fayli boşqa tizim yoki teg uçun bölgan papkani vet xato deydi - u ötkazib yuboriladi.
  pkgs=$(go -C "$vetdir" list -e -f '{{if or .GoFiles .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' "$@") || { fail "go list"; return; }
  [ -n "$pkgs" ] || return 0
  # shellcheck disable=SC2086
  out=$(go -C "$vetdir" vet $pkgs 2>&1) || { fail "go vet"; echo "$out" | head -40; }
}

# Commitga tayyorlangan holat turgan papka. Papkada boşqa özgariş bölmasa - şu papkaning özi (yiğiş keşi tayyor), aks holda
# indeks nusxasi: papkadagi tuzatiş commitdagi xatoni yaşirmasin, papkadagi boşqa iş commitni töxtatmasin. Go fayllaridan
# taşqari go.mod va go:embed fayllari ham yiğişga kiradi, faqat .md kirmaydi.
index_dir() {
  local snap tree others f
  others=$(git ls-files --others --exclude-standard -- ':(exclude)*.md') || return 1
  # Öçirişga tayyorlangan faylning nusxasi papkada qolsa, git uni eʼtiborsiz qoldirsa ham yiğişga kiradi.
  while IFS= read -r -d '' f; do
    if [ -e "$f" ]; then others=$f; break; fi
  done < <(git diff --cached --no-renames --name-only --diff-filter=D -z -- ':(exclude)*.md')
  if [ -z "$others" ] && git diff --quiet -- ':(exclude)*.md'; then echo .; return; fi
  snap=$(git rev-parse --absolute-git-dir)/irmoq-vet && mkdir -p "$snap" && tree=$(git write-tree) || return 1
  GIT_INDEX_FILE="$snap.index" git --work-tree="$snap" read-tree --reset -u "$tree" || return 1
  echo "$snap"
}

staged() {
  local st f out list all="" files="" dirs=()
  list=$(git -c core.quotepath=off diff --cached --no-renames --name-status --diff-filter=ACMDT -- ':(exclude)*.md') || { fail "git diff --cached"; return; }
  while IFS=$'\t' read -r st f; do
    case $st:$f in
      :*) continue ;;
      *:go.mod | *:go.sum | D:*.go) all=1; continue ;; # öçirilgan fayldagi narsani boşqa paket işlatayotgan bölişi mumkin
      *:*.go) ;;
      M:*) continue ;;
      *) files=1; continue ;; # u go:embed röyxatida bölişi mumkin
    esac
    out=$(git show ":$f" | gofmt -l 2>&1)
    [ -z "$out" ] || fail "gofmt: $f ${out#<standard input>}"
    dirs+=("./$(dirname "$f")")
  done <<<"$list"
  check_dashes --cached
  [ -n "$all$files" ] || [ ${#dirs[@]} -gt 0 ] || return 0
  vetdir=$(index_dir) || { fail "commitga tayyorlangan holat nusxasi olinmadi, go vet yurmadi"; return; }
  if [ -n "$files" ]; then
    out=$(go -C "$vetdir" list -f '{{len .EmbedFiles}}' ./... 2>&1 >/dev/null) || { fail "go list (go:embed fayllari)"; echo "$out" | head -20; return; }
  fi
  [ -z "$all" ] || dirs=(./...)
  [ ${#dirs[@]} -gt 0 ] || return 0
  mapfile -t dirs < <(printf '%s\n' "${dirs[@]}" | sort -u)
  check_vet "${dirs[@]}"
}

message() {
  local text
  text=$(sed '/^# -* >8 -*$/,$d; /^#/d' "$1")
  # Signed-off-by - odamning rozilik imzosi (DCO), u faqat SI nomidan bölsa rad etiladi: Claude Martin - odam, Claude - yöq.
  local ai='(claude( (code|opus|sonnet|haiku|fable)[^<]*)?|anthropic|openai|chatgpt|(openai |github )?(codex|copilot)|gemini|cursor( agent)?|grok) *(\[bot\])?'
  if grep -qiE "^(co-authored-by|generated-by|assisted-by):|^signed-off-by: *($ai *(<|\$)|.*@(anthropic|openai)\.com)|generated with|noreply@(anthropic|openai)" <<<"$text" || grep -qF '🤖' <<<"$text"; then
    fail "commit xabarida SI yoki hammuallif belgisi bor - olib taşlang (CLAUDE.md, «Iş tartibi»)"
  fi
  if LC_ALL=C grep -q $'\xe2\x80[\x93\x94]' <<<"$text"; then fail "commit xabarida uzun tire bor - oddiy '-' yozing"; fi
}

enable_hooks() { # [--force]
  local old own
  old=$(git config core.hooksPath)
  if [ "$old" != .githooks ] && [ "${1:-}" != --force ]; then
    own=$(find "$(git rev-parse --git-common-dir)/hooks" -mindepth 1 -maxdepth 1 ! -type d ! -name '*.sample' 2>/dev/null | head -5 | xargs -r -n1 basename | paste -sd' ')
    if [ -n "$old$own" ]; then
      fail "boşqa hook'lar bor (${old:-.git/hooks: $own}), ular işlamay qoladi. Almaştiriş: bash scripts/check.sh hooks --force"
      return
    fi
  fi
  git config core.hooksPath .githooks || { fail "git sozlamasi yozilmadi"; return; }
  old=$(git config --show-origin core.hooksPath)
  [ "${old##*$'\t'}" = .githooks ] || { fail "boşqa sozlama ustun, hook'lar yoqilmadi: $old"; return; }
  echo "git hook'lar yoqildi (hamma worktree uçun)"
}

# --- quick va full ---------------------------------------------------------------------------------------------------
build_checks() {
  local base f out
  base=$(git merge-base HEAD origin/main) || { fail "origin/main topilmadi: git fetch origin"; return; }
  # Yangi, git'ga qöşilmagan fayllar ham tekşirilsin: haqiqiy indeksga tegmay, nusxasida belgilanadi.
  cp "$(git rev-parse --git-path index)" "$work/index" || { fail "git indeksining nusxasi olinmadi"; return; }
  GIT_INDEX_FILE="$work/index" git -c core.safecrlf=false add -N . || { fail "git add -N (indeks nusxasida)"; return; }
  GIT_INDEX_FILE="$work/index" git -c core.quotepath=off -c core.safecrlf=false diff --name-only --diff-filter=ACMR "$base" -- >"$work/changed" ||
    { fail "git diff: özgargan fayllar röyxati olinmadi"; return; }
  mapfile -t changed <"$work/changed"
  GIT_INDEX_FILE="$work/index" check_dashes "$base"
  for f in "${changed[@]}"; do
    [[ $f == *.go ]] || continue
    out=$(tr -d '\r' <"$f" | gofmt -l 2>&1)
    [ -z "$out" ] || fail "gofmt: $f ${out#<standard input>}"
  done
  out=$(go build ./... 2>&1) || { fail "go build"; echo "$out" | head -40; return; }
  out=$(CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./... 2>&1) || { fail "Windows yig'işi (CGO'siz)"; echo "$out" | head -40; }
  if [ "$mode" = full ]; then # reliz kuni çiqmasin: scripts/release.ps1 şularni ham yig'adi
    out=$(CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./... 2>&1) || { fail "Linux arm64 yig'işi"; echo "$out" | head -40; }
    if [ "$(go env GOOS)" != windows ] || ! command -v gcc >/dev/null; then
      echo "Yurmagani: oynali dastur (-tags webview) - unga Windows va gcc kerak"
    elif ! out=$(CGO_ENABLED=1 go vet -tags webview ./cmd/irmoq ./launcher ./standalone ./internal/webview2 2>&1); then
      fail "oynali dastur (-tags webview)"; echo "$out" | head -40
    fi
  fi
  check_vet ./...
}

# Yiqilgan testning öz xabarlari: -test.v da ular "=== RUN" bilan "--- FAIL" orasida turadi.
show_failure() { # jurnal test
  tr -d '\r' <"$1" | awk -v t="$2" '
    $1 == "===" && $2 == "RUN" { split($3, p, "/"); on = (p[1] == t) }
    on && /^ *[^ ]+_test\.go:[0-9]+: / { if (++n <= 12) print "    " substr($0, 1, 300) }
    index($0, "--- FAIL: " t " ") == 1 { exit }'
}

test_names() { # dastur ifoda; moslari bölmasa röyxat böş, dastur yurmasa - xato
  local out
  out=$("$1" -test.list "$2" 2>&1) || { echo "$out" | tail -5 >&2; return 1; }
  tr -d '\r' <<<"$out" | grep -E '^(Test|Example|Fuzz)' | LC_ALL=C sort
  return 0
}

shard() { # nom dastur papka qism qismlar_soni [baza]
  local name=$1 bin=$2 dir=$3 rc fails again="" t l="$log/$1.log" all names
  [ -z "${6:-}" ] || export IRMOQ_TEST_DATABASE_URL="$6"
  cd "$dir" || return 1
  # Röyxat olinmasa hamma test "ötdi" bölib körinmasin.
  if ! all=$(test_names "$bin" .) || [ "$(wc -l <<<"$all")" -lt 20 ]; then
    echo "XATO: $name - testlar röyxati olinmadi"
    return 1
  fi
  names=$(awk -v n="$4" -v k="$5" 'NR % k == n % k' <<<"$all" | paste -sd'|')
  [ -n "$names" ] || { echo "XATO: $name - bu qismga test tuşmadi"; return 1; }
  "$bin" -test.count=1 -test.v -test.timeout 25m -test.run "^($names)\$" >"$l" 2>&1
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
  local l="$log/$1.log" rc mod pkgs args=()
  # Bazali testlar bitta bazani navbat bilan işlatadi (AGENTS.md, "Build, test, verify").
  [ -z "${2:-}" ] || { export IRMOQ_TEST_DATABASE_URL="$2"; args=(-count=1 -p 1); }
  mod=$(go list -m) && pkgs=$(go list ./...) || { echo "XATO: $1 - paketlar röyxati töliq olinmadi"; return 1; }
  pkgs=$(grep -vxF -e "$mod/api" -e "$mod/internal/uitest" <<<"$pkgs")
  # shellcheck disable=SC2086
  go test -timeout 25m "${args[@]}" $pkgs >"$l" 2>&1
  rc=$?
  echo "$1: $(grep -c '^ok' "$l") paket ötdi (${SECONDS} s)"
  [ $rc -eq 0 ] || { grep -v 'INFO http' "$l" | grep -E -A6 '^ *--- FAIL|^panic:|(build|setup) failed|^[^ ]+\.go:[0-9]+:[0-9]+: ' | head -60; echo "XATO: $1, jurnal: $l"; return 1; }
}

changed_tests() { # papka: özgargan test fayllaridagi testlar
  local dir=$1 f names="" run missing bin l="$log/${1//\//-}.log" rc
  for f in "${changed[@]}"; do
    [[ $(dirname "$f") == "$dir" && $f == *_test.go ]] || continue
    names="$names $(sed -nE 's/^func ((Test|Example|Fuzz)[^( ]*)\(.*/\1/p' "$f")"
  done
  names=$(xargs -n1 <<<"$names" | LC_ALL=C sort -u | grep -v '^TestMain$')
  [ -n "$names" ] || return 0
  bin="$work/${dir//\//-}.exe"
  go test -c -o "$bin" "./$dir" >"$l" 2>&1 || { tail -20 "$l"; echo "XATO: $dir testlari yiğilmadi"; return 1; }
  # Brauzer testlari dasturi IRMOQ_UITEST'siz röyxatni ham bermaydi (uning TestMain'i darrov çiqadi).
  export IRMOQ_UITEST=1
  run=$(cd "$dir" && test_names "$bin" "^($(paste -sd'|' <<<"$names"))\$") || { echo "XATO: $dir - testlar röyxati olinmadi"; return 1; }
  # Boşqa tizim yoki teg uçun yozilgan fayldagi test dasturga kirmaydi.
  missing=$(LC_ALL=C comm -23 <(echo "$names") <(echo "$run") | paste -sd' ')
  [ -z "$missing" ] || echo "DIQQAT: $dir, bu tizimda yiğilmagani uçun yurmadi: $missing"
  [ -n "$run" ] || return 0
  (cd "$dir" && "$bin" -test.count=1 -test.v -test.timeout 15m -test.run "^($(paste -sd'|' <<<"$run"))\$") >"$l" 2>&1
  rc=$?
  echo "$dir, özgargan test fayllari: $(grep -c '^--- PASS' "$l") ötdi, $(grep -c '^--- SKIP' "$l") ötkazib yuborildi (${SECONDS} s)"
  [ $rc -eq 0 ] && return 0
  for f in $(tr -d '\r' <"$l" | sed -nE 's/^--- FAIL: ([^ ]+) .*/\1/p'); do echo "  yiqildi: $f"; show_failure "$l" "$f"; done
  grep -m1 -A12 '^panic:' "$l"
  echo "XATO: $dir, jurnal: $l"
  return 1
}

find_pg() {
  local d
  # Disk harflari sanab çiqiladi: Git Bash'da /[c-z]/ şabloni disklarni topmaydi.
  while IFS= read -r d; do
    if [ -n "$d" ] && ls "$d"/initdb* >/dev/null 2>&1 && ls "$d"/pg_ctl* >/dev/null 2>&1; then echo "$d"; return 0; fi
  done < <(
    if [ -n "${IRMOQ_PG_BIN:-}" ]; then echo "$IRMOQ_PG_BIN"; exit; fi
    dirname "$(command -v pg_ctl 2>/dev/null || echo /yoq/x)"
    ls -d /usr/lib/postgresql/*/bin {/c,/d,/e,/f,/g}/"Program Files"/PostgreSQL/*/bin 2>/dev/null | sort -rV
  )
  return 1
}
pgdir=""
pgfile="" # vaqtinçalik PostgreSQL papkalari röyxati: majburan töxtatilgan tekşiruvdan keyin ularni keyingisi yopadi
stop_pg() { # 1 - yopilmadi: papkasi ham, röyxatdagi yozuvi ham qoladi, keyingi tekşiruv yana urinadi
  local dir=$pgdir rc
  pgdir=""
  # Yol fayldan öqilgan bölişi mumkin: faqat şu skript (tmp.* - uning eski versiyasi) yasagan papka öçiriladi.
  [[ $dir == */irmoq-pg.*/data || $dir == */tmp.*/data ]] || return 0
  "$pgbin/pg_ctl" -D "$dir" -w stop -m immediate >/dev/null 2>&1
  "$pgbin/pg_ctl" -D "$dir" status >/dev/null 2>&1
  rc=$?
  # 3 - server işlamayapti, 4 - bunday papka yöq. Boşqasi: işlab turgan serverning papkasi öçirilmaydi.
  if [ $rc -ne 3 ] && [ $rc -ne 4 ]; then echo "DIQQAT: vaqtinçalik PostgreSQL yopilmadi: $dir"; return 1; fi
  rm -rf "${dir%/data}" || { echo "DIQQAT: vaqtinçalik PostgreSQL papkasi öçmadi: ${dir%/data}"; return 1; }
  # Yangi röyxat avval yonidagi faylga: yoziş yarmida uzilsa ham eskisi butun qoladi.
  grep -vxF "$dir" "$pgfile" >"$pgfile.yangi"
  [ $? -le 1 ] && mv -f "$pgfile.yangi" "$pgfile"
}
start_pg() { # bazalar
  local port db try
  pgdir=$(mktemp -d "${TMPDIR:-/tmp}/irmoq-pg.XXXXXX") || return 1
  pgdir=$pgdir/data
  # Röyxatga yozilmagan server oçilmaydi: tekşiruv majburan töxtatilsa, uni heç kim topolmasdi.
  echo "$pgdir" >>"$pgfile" || { rm -rf "${pgdir%/data}"; pgdir=""; return 1; }
  # Til tizimniki: "C" da PostgreSQL kirill harflarining katta-kiçigini ajratmaydi va qidiruv testlari yiqiladi.
  "$pgbin/initdb" -D "$pgdir" -U irmoq -A trust -E UTF8 -N >"$log/pg.log" 2>&1 || return 1
  for try in 1 2 3 4 5; do
    port=$((20000 + RANDOM % 20000))
    # Çiqiş faylga: quvurga ulansa, server uni uşlab turadi va buyruq qaytmaydi.
    "$pgbin/pg_ctl" -D "$pgdir" -w -l "$log/pgserver.log" -o "-p $port -c listen_addresses=127.0.0.1 -c max_connections=400 -c fsync=off" start >>"$log/pg.log" 2>&1 9>&- && break
    [ $try -lt 5 ] || return 1
  done
  for db in "$@"; do "$pgbin/createdb" -h 127.0.0.1 -p "$port" -U irmoq "$db" >>"$log/pg.log" 2>&1 || return 1; done
  pgurl="postgres://irmoq@127.0.0.1:$port/%s?sslmode=disable"
}

# Ikki töliq tekşiruv birga yurmasin: kompyuter yuklansa, vaqtga bog'liq testlar yolg'ondan yiqiladi.
take_lock() {
  local dir old
  dir="$(cd "$(git rev-parse --git-common-dir)" && pwd)" || exit 1
  . "$root/scripts/lock.sh"
  exec 9>>"$dir/irmoq-check.flock" || exit 1
  os_lock 9 nowait
  case $? in
    0) ;;
    1) echo "Boşqa töliq tekşiruv ketyapti ($(cat "$dir/irmoq-check.where" 2>/dev/null)), kutilmoqda"
      os_lock 9 || { echo "XATO: navbat kutib bölmadi"; exit 1; } ;;
    *) echo "XATO: qulflab bölmadi (flock yoki perl kerak)"; exit 1 ;;
  esac
  echo "$root" >"$dir/irmoq-check.where"
  # Qulf bizda: röyxatda qolgan PostgreSQL'larning egasi yöq.
  pgfile="$dir/irmoq-check.pg"
  old_lock "$dir/irmoq-check.lock"
  mapfile -t old < <(cat "$pgfile" 2>/dev/null)
  [ ${#old[@]} -eq 0 ] || pgbin=$(find_pg) || return 0
  for pgdir in "${old[@]}"; do stop_pg || stale=1; done
}
# Eski versiyaning qulfi - papka. Boşqa worktree'da hali öşa versiya yurişi mumkin: egasi tirik bölsa kutiladi, tugagan bölsa
# undan qolgan PostgreSQL röyxatga ötadi. Keyin papkani özimiz olamiz - eski versiya ham bizni kutsin. Içidagi flock fayli - papka
# yangi versiyaniki: asosiy qulf bizda ekan, uning egasi tugagan.
papka=""
old_lock() {
  local l=$1 owner empty="" failed=0 said=""
  until mkdir "$l" 2>/dev/null; do
    if [ ! -d "$l" ]; then
      [ $((++failed)) -lt 3 ] && continue
      echo "XATO: qulf papkasi oçilmadi: $l"
      exit 1
    fi
    owner=$(cat "$l/pid" 2>/dev/null)
    if [ ! -e "$l/flock" ] && { kill -0 "$owner" 2>/dev/null || [ -z "$owner$empty" ]; }; then
      [ -n "$owner" ] || empty=1 # pid hali yozilmagan bölişi mumkin, bir marta kutiladi
      [ -n "$said" ] || echo "Boşqa töliq tekşiruv ketyapti ($(cat "$l/where" 2>/dev/null), qulfi: $l), kutilmoqda"
      said=1
      sleep 5
      continue
    fi
    [ ! -s "$l/pg" ] || cat "$l/pg" >>"$pgfile" || { stale=1; return; }
    rm -rf "$l" || { echo "XATO: qolgan qulf papkasi öçmadi: $l"; exit 1; }
    empty=""
  done
  papka=$l
  echo $$ >"$l/pid"
  echo "$root" >"$l/where"
  : >"$l/flock"
}
stale=0 # oldingi tekşiruvdan qolgan PostgreSQL yopilmadi
work="" # oraliq fayllar
own=""  # özimiz oçgan jurnal papkasi. Foydalanuvçi bergan papka heç qaçon öçirilmaydi
cleanup() { stop_pg; [ -z "$work" ] || rm -rf "$work"; [ -z "$papka" ] || rm -rf "$papka"; }

run_parts() { # fondagi qismlarni kutadi
  local p rc
  for p in "$@"; do
    wait "$p"; rc=$?
    case $rc in 0) ;; 3) flaky=1 ;; *) bad=1 ;; esac
  done
}

checks() {
  local pids=() flaky=0 nopg=0 n
  work=$(mktemp -d) && [ -n "$work" ] || { echo "XATO: vaqtinçalik papka oçilmadi"; exit 1; }
  trap cleanup EXIT
  log=${IRMOQ_CHECK_LOG:-}
  if [ -z "$log" ]; then
    own=$(mktemp -d) && [ -n "$own" ] || { echo "XATO: vaqtinçalik papka oçilmadi"; exit 1; }
    log=$own
  fi
  [[ $log == /* || $log == [A-Za-z]:* ]] || log="$start/$log"
  mkdir -p "$log" && log=$(cd "$log" && pwd) || { echo "XATO: jurnal papkasi oçilmadi: $log"; exit 1; }
  unset IRMOQ_TEST_DATABASE_URL IRMOQ_UITEST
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
    go test -c -o "$work/api.exe" ./api & pids+=($!)
    go test -c -o "$work/ui.exe" ./internal/uitest & pids+=($!)
    run_parts "${pids[@]}"
    [ $bad -eq 0 ] || { echo "XATO: test dasturi yig'ilmadi"; exit 1; }
    pgurl=""
    if pgbin=$(find_pg); then
      start_pg api1 api2 api3 rest || { echo "XATO: vaqtinçalik PostgreSQL oçilmadi, jurnal: $log/pg.log"; exit 1; }
    else
      nopg=1
      echo "DIQQAT: PostgreSQL topilmadi, uning testlari ötkazib yuboriladi (IRMOQ_PG_BIN ni bering)"
    fi
    url() { [ -z "$pgurl" ] || printf "$pgurl" "$1"; }
    pids=()
    for n in 1 2 3; do (trap - EXIT; IRMOQ_UITEST=1 shard "api$n" "$work/api.exe" "$root/api" $n 3 "$(url api$n)") & pids+=($!); done
    for n in 1 2; do (trap - EXIT; export IRMOQ_UITEST=1; shard "ui$n" "$work/ui.exe" "$root/internal/uitest" $n 2) & pids+=($!); done
    (trap - EXIT; go_tests "paketlar" "$(url rest)") & pids+=($!)
    run_parts "${pids[@]}"
  fi
  stop_pg || bad=1 # u jurnalni oçiq tutadi: yopilmaguncha Windows'da jurnal papkasi öçmaydi
  [ $stale -eq 0 ] || fail "oldingi tekşiruvdan qolgan PostgreSQL yopilmadi (papkasi yuqorida), uni özingiz töxtating"
  [ "$(git config core.hooksPath)" = .githooks ] || echo "Eslatma: git hook'lar yoqilmagan - bash scripts/check.sh hooks"
  if [ $bad -ne 0 ]; then echo "YIQILDI (${SECONDS} s), jurnallar: $log"; exit 1; fi
  if [ $flaky -ne 0 ]; then echo "BEQAROR TEST BOR (${SECONDS} s), jurnallar: $log"; fi
  if [ $nopg -ne 0 ]; then echo "TÖLIQ EMAS: PostgreSQL testlari yurmadi (${SECONDS} s), jurnallar: $log"; exit 4; fi
  [ $flaky -eq 0 ] || exit 3
  echo "ÖTDI (${SECONDS} s)"
  [ -z "$own" ] || rm -rf "$own"
}

case "$mode" in
  staged) staged ;;
  message) message "${2:?xabar fayli}" ;;
  hooks) enable_hooks "${2:-}" ;;
  quick | full) checks ;;
  *) echo "nomaʼlum rejim: $mode (quick, full, staged, message, hooks)" >&2; exit 2 ;;
esac
exit $bad
