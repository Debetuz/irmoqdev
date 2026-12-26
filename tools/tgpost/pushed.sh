#!/usr/bin/env bash
# pushed.sh <avvalgi commit> <yangi commit> - şu push'da "sana: hozir" qatori qöşilgan postlar (yuboriladi) va "xabar:"
# qatori bor özgargan postlar (kanaldagi xabar tuzatiladi) nomi, tartib bilan.
set -euo pipefail
git diff --name-only --no-renames --diff-filter=AM "$1" "$2" -- 'telegram/*.md' | sort | while read -r f; do
  if git show "$2:$f" | tr -d '\r' | sed -n '1,/^---$/p' | grep '^xabar: ' >/dev/null ||
    git diff --no-renames -U0 "$1" "$2" -- "$f" | tr -d '\r' | grep -x '+sana: hozir' >/dev/null; then
    basename "$f" .md
  fi
done
