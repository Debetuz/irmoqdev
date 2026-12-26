#!/usr/bin/env bash
# pushed.sh <avvalgi commit> <yangi commit> - şu push'da "sana: hozir" qatori qöşilgan postlar nomi, tartib bilan.
set -euo pipefail
git diff --name-only --no-renames --diff-filter=AM "$1" "$2" -- 'telegram/*.md' | sort | while read -r f; do
  if git diff --no-renames -U0 "$1" "$2" -- "$f" | tr -d '\r' | grep -qx '+sana: hozir'; then basename "$f" .md; fi
done
