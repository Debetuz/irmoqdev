#!/usr/bin/env bash
# citest.sh <api|rest|ui> - CI testlarining bir qismi (.github/workflows/ci.yml). api alohida: u eng uzun paket va
# PostgreSQL bazasini boşqalar bilan ulaşmasligi kerak. Yiqilgan testning nomi va sababi iş sahifasiga annotatsiya
# bölib çiqadi - jurnalni oçiş (GitHub'ga kiriş) şart emas.
set -uo pipefail
part=${1:?api, rest yoki ui}
case "$part" in
  api) args=(-race -p 1 ./api) ;;
  rest)
    pkgs=$(go list ./...) || exit 1
    mapfile -t list < <(grep -v '/irmoqdev/api$' <<<"$pkgs")
    args=(-race -p 1 "${list[@]}")
    ;;
  ui) args=(./internal/uitest) ;;
  *) echo "nomaʼlum qism: $part" >&2; exit 2 ;;
esac
log=$(mktemp)
# Go standarti - paketga 10 daqiqa; -race bilan api sekin runner'da undan oşadi.
go test -count=1 -timeout "${CITEST_TIMEOUT:-25m}" "${args[@]}" 2>&1 | tee "$log"
rc=${PIPESTATUS[0]}
if [ "$rc" -ne 0 ] && [ "${GITHUB_ACTIONS:-}" = true ]; then
  text=$(grep -v 'INFO http' "$log" | grep -E -A6 '^ *--- FAIL|^panic:|WARNING: DATA RACE|^FAIL.*(build|setup) failed' | head -c 3500)
  text=${text//'%'/%25}
  text=${text//$'\r'/}
  echo "::error title=yiqilgan testlar ($part)::${text//$'\n'/%0A}"
fi
exit "$rc"
