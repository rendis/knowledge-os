#!/usr/bin/env bash
# Fetches the clones and says which lines of REPOSITORIES.md are missing or older than their code.
#
#   refresh.sh [<repository>...]     without names, every one
#
# After it, each clone can be read at its reference branch. No file or branch of a clone changes.
set -euo pipefail
domain=$(git -C "$(cd -P "$(dirname "$0")" && pwd)" rev-parse --show-toplevel)
list="$domain/REPOSITORIES.md"
clones=$(sed -n 's/^Repositories cloned in: *//p' "$domain/AGENTS.personal.md" 2>/dev/null | head -1)
case "$clones" in "~") clones=$HOME ;; "~/"*) clones="$HOME/${clones#\~/}" ;; esac
[ -d "$clones" ] || { echo "refresh: AGENTS.personal.md does not say in which folder the repositories are cloned" >&2; exit 2; }

one() {
  local name=$1 clone="$clones/$1" line ref seen now files
  say() { printf '%-12s %s\n' "$1" "$name${2:+: $2}"; }
  line=$(grep -F -- "- **$name**" "$list" | head -1) || true
  [ -e "$clone/.git" ] || { say "no clone"; return; }
  ref=origin/$(printf '%s' "$line" | sed -n 's/.*| ref: *\([^ |]*\).*/\1/p')
  [ "$ref" != origin/ ] || ref=origin/HEAD
  # A clone keeps the default branch it was made with until it is asked again.
  { git -C "$clone" fetch -q origin && { [ "$ref" != origin/HEAD ] || git -C "$clone" remote set-head origin --auto; } &&
    now=$(git -C "$clone" rev-parse --verify -q "$ref^{commit}"); } >/dev/null 2>&1 ||
    { say "not fetched" "what is on disk is from $(git -C "$clone" log -1 --format=%cs "$ref" 2>/dev/null || echo "an unknown date")"; return; }
  [ -n "$line" ] || { say "not listed"; return; }
  seen=$(printf '%s' "$line" | sed -n 's/.*| seen: *\([0-9a-f]*\).*/\1/p')
  git -C "$clone" rev-parse --verify -q "${seen:-none}^{commit}" >/dev/null || { say "changed" "the commit in seen is not in this clone"; return; }
  files=$(git -C "$clone" diff --name-only "$seen" "$now" | wc -l | tr -d ' ')
  if [ "$files" = 0 ]; then echo current; else say "changed" "$files file(s) from $seen to $(git -C "$clone" rev-parse --short "$now")"; fi
}
export -f one; export list clones

result=$(if [ $# -gt 0 ]; then printf '%s\n' "$@"; else
  { sed -n 's/^- \*\*\([^*]*\)\*\*.*/\1/p' "$list"; find -H "$clones" -mindepth 2 -maxdepth 2 -name .git | sed 's#/\.git$##; s#.*/##'; } | sort -u
fi | tr '\n' '\0' | xargs -0 -P 8 -I{} bash -c 'one "$1"' _ {} </dev/stdin | sort)
printf '%s\n' "$result" | grep -v '^current$' || true
echo "$(printf '%s\n' "$result" | grep -c '^current$' || true) of $(printf '%s\n' "$result" | grep -c .) repositories have a line that matches their code"
