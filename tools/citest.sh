#!/usr/bin/env bash
# citest.sh <api1|api2|api3|rest|ui|service|webview> - CI testlarining bir qismi (.github/workflows/ci.yml). api alohida: u eng uzun paket va
# PostgreSQL bazasini boşqalar bilan ulaşmasligi kerak. Uning testlari uçga bölinadi: nomi böyiça tartiblangan röyxatning
# har uçinçi qatori - yangi test özi biriga tuşadi, röyxat qölda yuritilmaydi. Yiqilgan testning nomi va sababi iş
# sahifasiga annotatsiya bölib çiqadi - jurnalni oçiş (GitHub'ga kiriş) şart emas.
set -uo pipefail
part=${1:?api1, api2, api3, rest, ui, service yoki webview}
log=$(mktemp)
# Go standarti - paketga 10 daqiqa; -race bilan api sekin runner'da undan oşadi.
limit=${CITEST_TIMEOUT:-25m}
api_part() { # $1 - 1, 2 yoki 3
  local bin names total run
  bin=$(mktemp -d)/api.test
  go test -race -c -o "$bin" ./api || return 1
  cd api || return 1
  names=$("$bin" -test.list . | grep -E '^(Test|Example|Fuzz)' | LC_ALL=C sort)
  total=$(wc -l <<<"$names")
  if [ "$total" -lt 100 ]; then # röyxat olinmadi: hamma test "ötdi" bölib körinmasin
    echo "FAIL: api testlari röyxati olinmadi ($total ta) [setup failed]"
    return 1
  fi
  run=$(awk -v n="$1" 'NR % 3 == n % 3' <<<"$names")
  echo "api, $1-qism: $(wc -l <<<"$run") ta test, jami $total"
  "$bin" -test.count=1 -test.timeout "$limit" -test.run "^($(paste -sd'|' <<<"$run"))\$"
}
case "$part" in
  api1 | api2 | api3) ;;
  rest)
    pkgs=$(go list ./...) || exit 1
    mapfile -t list < <(grep -v '/irmoqdev/api$' <<<"$pkgs")
    args=(-race -p 1 "${list[@]}")
    ;;
  ui) args=(./internal/uitest) ;;
  service) args=(-v ./internal/winsvc ./internal/secfile) show=TestRealService must=TestRealService title="Windows xizmati testi" ;;
  webview) args=(-v -tags webview ./internal/webview2) show=TestOpen must="TestOpen TestOpen_ClosedEarly" title="Dastur oynasi testi"; export CGO_ENABLED=1 ;;
  *) echo "nomaʼlum qism: $part" >&2; exit 2 ;;
esac
if [[ $part == api? ]]; then
  api_part "${part#api}" 2>&1 | tee "$log"
else
  go test -count=1 -timeout "$limit" "${args[@]}" 2>&1 | tee "$log"
fi
rc=${PIPESTATUS[0]}
if [ -n "${must:-}" ]; then # haqiqiy xizmat yoki oyna testi yurmay qolsa ham go test "ok" deydi
  seen=$(grep -oE -- "--- (PASS|FAIL|SKIP): $show[^ ]* \([0-9.]+s\)" "$log" | cut -c5- | paste -sd';')
  [ "${GITHUB_ACTIONS:-}" != true ] || echo "::notice title=$title::${seen:-$show yurmadi}"
  for name in $must; do
    [ "$rc" -ne 0 ] || grep -q -- "--- PASS: $name " "$log" || { echo "::error title=$title::$name ötmadi: ${seen:-yurmadi}"; exit 1; }
  done
fi
if [ "$rc" -ne 0 ] && [ "${GITHUB_ACTIONS:-}" = true ]; then
  text=$(grep -v 'INFO http' "$log" | grep -E -A6 '^ *--- FAIL|^ +[^ ]+_test\.go:[0-9]+: |^panic:|WARNING: DATA RACE|^FAIL.*(build|setup) failed|^[^ ]+\.go:[0-9]+:[0-9]+: ' | head -c 3500)
  # Hali birorta test boşlanmay yiqilgan (masalan Chrome işga tuşmadi): sababi - çiqişning oxirida.
  [ -n "$text" ] || text=$(grep -v 'INFO http' "$log" | tail -n 20 | head -c 3500)
  text=${text//'%'/%25}
  text=${text//$'\r'/}
  echo "::error title=yiqilgan testlar ($part)::${text//$'\n'/%0A}"
fi
exit "$rc"
