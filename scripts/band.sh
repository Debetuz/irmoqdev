#!/usr/bin/env bash
# band.sh - rejadagi O bandlarini sessiyalar orasida böliş: raqam ikki marta berilmaydi, bitta bandni ikki sessiya olmaydi.
#   list             kim qaysi band ustida işlayapti
#   new "<matn>"     keyingi böş raqamni oladi va band qiladi (rejaga özingiz yozasiz)
#   take O81         mavjud bandni band qiladi
#   free O81         bandni böşatadi
# Yozuvlar git'ning umumiy papkasida (.git/irmoq-bandlar): şu kompyuterdagi hamma worktree köradi, GitHub'ga çiqmaydi.
# Egasi - şoxça. Şoxça main'ga kirib papkasi boşqa şoxçaga ötgan yoki şoxça öçirilgan bölsa, yozuv eskirgan hisoblanadi.
set -uo pipefail
cd "$(git rev-parse --show-toplevel)" || exit 1
plan=docs/irmoq_improvement_plan.md
dir="$(cd "$(git rev-parse --git-common-dir)" && pwd)/irmoq-bandlar"
mkdir -p "$dir"
. scripts/lock.sh
exec 9>>"$dir/.qulf"
case "${1:-list}" in
  # Egasini öqiş, eskirganini öçiriş va yangisini yoziş - bitta navbatda: orasiga boşqa sessiya kirmaydi.
  new | take | free) os_lock 9 || { echo "XATO: qulflab bölmadi (flock yoki perl kerak)"; exit 1; } ;;
esac
branch=$(git symbolic-ref --quiet --short HEAD) || { echo "XATO: avval şoxça oçing (HEAD ajratilgan)"; exit 1; }

owner() { sed -n 1p "$dir/$1"; }
state() { # şoxça -> "" (işda) yoki eskirganining sababi
  git show-ref --verify --quiet "refs/heads/$1" || { echo "şoxça yöq"; return; }
  git worktree list --porcelain | grep -qxF "branch refs/heads/$1" && return
  git merge-base --is-ancestor "$1" origin/main 2>/dev/null && echo "main'ga kirgan"
}
claim() { # raqam matn
  (set -o noclobber; printf '%s\n%s\n%s\n' "$branch" "$(date +%F)" "$2" >"$dir/$1") 2>/dev/null
}
title() { git show "origin/main:$plan" 2>/dev/null | cat - "$plan" | tr -d '\r' | sed -nE "s/^- \[[ x]\] $1\. (.*)/\1/p" | head -1 | cut -c1-90; }
number() { [[ ${1:-} =~ ^O[0-9]+$ ]] || { echo "XATO: raqam O81 körinişida bölsin"; exit 2; }; }

last_number() { # hamma şoxça, worktree papkalari va band qilinganlar içida eng kattasi
  local refs
  mapfile -t refs < <(git for-each-ref --format='%(refname)' refs/heads refs/remotes)
  {
    git grep -hoE '\bO[0-9]+\b' "${refs[@]}" -- "$plan"
    git worktree list --porcelain | sed -n 's/^worktree //p' | while IFS= read -r w; do grep -hoE '\bO[0-9]+\b' "$w/$plan" 2>/dev/null; done
    ls "$dir"
    cat "$dir/.oxirgi" 2>/dev/null # berilgan eng katta raqam: böşatilib, rejaga yozilmagani ham qayta berilmaydi
  } | tr -dc '0-9\n' | sort -n | tail -1
}

case "${1:-list}" in
  list)
    found=""
    for f in "$dir"/O*; do
      [ -e "$f" ] || continue
      n=${f##*/}; b=$(owner "$n"); s=$(state "$b"); found=1
      echo "$n  $b  $(sed -n 2p "$f")${s:+  [eskirgan: $s]}  $(sed -n 3p "$f")"
    done
    [ -n "$found" ] || echo "Band qilingani yöq"
    echo "Keyingi böş raqam: O$(($(last_number) + 1))"
    ;;
  new)
    [ -n "${2:-}" ] || { echo 'XATO: matn kerak: band.sh new "<matn>"'; exit 2; }
    n=$(($(last_number) + 1))
    # Avval hisoblagiç (yonidagi fayl orqali, yarim yozilmasin), keyin band: orada uzilsa raqam ötkazib yuboriladi, qaytarilmaydi.
    echo "$n" >"$dir/.oxirgi.yangi" && mv -f "$dir/.oxirgi.yangi" "$dir/.oxirgi" && claim "O$n" "$2" || { echo "XATO: $dir ga yozib bölmadi"; exit 1; }
    echo "O$n"
    ;;
  take)
    number "${2:-}"
    if git show "origin/main:$plan" 2>/dev/null | grep -q "^- \[x\] $2\."; then echo "XATO: $2 main'da yopilgan"; exit 1; fi
    if grep -q "^- \[x\] $2\." "$plan"; then echo "XATO: $2 şu şoxçada yopilgan"; exit 1; fi
    t=$(title "$2")
    [ -n "$t" ] || { echo "XATO: $2 rejada yöq (yangi band: band.sh new \"<matn>\")"; exit 1; }
    if [ -e "$dir/$2" ]; then
      b=$(owner "$2")
      [ "$b" != "$branch" ] || { echo "$2 allaqaçon sizda"; exit 0; }
      s=$(state "$b")
      [ -n "$s" ] || { echo "XATO: $2 band: $b ($(sed -n 2p "$dir/$2"))"; exit 1; }
      rm -f "$dir/$2"
    fi
    claim "$2" "$t" || { echo "XATO: $dir ga yozib bölmadi"; exit 1; }
    echo "$2 sizda ($branch): $t"
    ;;
  free)
    number "${2:-}"
    [ -e "$dir/$2" ] || { echo "$2 band emas"; exit 0; }
    b=$(owner "$2")
    if [ "$b" != "$branch" ] && [ -z "$(state "$b")" ]; then echo "XATO: $2 sizniki emas: $b"; exit 1; fi
    rm -f "$dir/$2" && echo "$2 böşatildi"
    ;;
  *) echo "nomaʼlum buyruq: $1 (list, new, take, free)" >&2; exit 2 ;;
esac
