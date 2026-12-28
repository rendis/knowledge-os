#!/usr/bin/env bash
# Says which lines of REPOSITORIES.md are missing, or older than their code in the remote.
#
#   refresh.sh [<repository>...]     without names, every one
#
# No file or branch of a clone changes.
set -euo pipefail
here=$(cd -P "$(dirname "$0")" && pwd)
domain=$(git -C "$here" rev-parse --show-toplevel)
list="$domain/REPOSITORIES.md"
place=$(sed -n 's/^Repositories cloned in: *//p' "$domain/AGENTS.personal.md" 2>/dev/null | head -1)
case "$place" in "~") clones=$HOME ;; "~/"*) clones="$HOME/${place#\~/}" ;; *) clones=$place ;; esac
[ -d "$clones" ] || { echo "refresh: AGENTS.personal.md does not say in which folder the repositories are cloned" >&2; exit 2; }

one() {
  local name=$1 clone="$clones/$1" now line seen old new
  say() { printf '%-14s %s\n' "$1" "$name${2:+: $2}"; }
  [ -e "$clone/.git" ] || { say "no clone"; return; }
  now=$("$here/reference.sh" "$clone" 2>&1) || {
    if [ $? = 3 ]; then say "bad line" "${now#reference: *: }"; else say "not fetched" "${now#reference: *: }"; fi; return; }
  now=${now##*$'\n'}
  line=$(NAME="- **$name**" awk 'index($0, ENVIRON["NAME"]) == 1' "$list")
  [ -n "$line" ] || { say "not listed"; return; }
  seen=$(printf '%s\n' "$line" | sed -n 's/.*|[[:space:]]*seen[[:space:]]*:[[:space:]]*\([^[:space:]|]*\).*/\1/p')
  [[ "$seen" =~ ^[0-9a-f]{7,64}$ ]] || { say "bad line" "its seen: is not a commit"; return; }
  old=$(git -C "$clone" rev-parse --verify -q "$seen^{tree}") || { say "changed" "the commit in seen is not in this clone"; return; }
  new=$(git -C "$clone" rev-parse --verify -q "$now^{tree}") || { say "not fetched" "its commit cannot be read"; return; }
  if [ "$old" = "$new" ]; then echo current; else say "changed" "from $seen to ${now:0:10}"; fi
}
export -f one; export here list clones

names=$(if [ $# -gt 0 ]; then printf '%s\n' "$@"; else
  { sed -n 's/^- \*\*\([^*]*\)\*\*.*/\1/p' "$list"; find -L "$clones" -mindepth 2 -maxdepth 2 -name .git | sed 's#/\.git$##; s#.*/##'; } | sort -u
fi)
result=$(printf '%s\n' "$names" | tr '\n' '\0' | xargs -0 -P 8 -I{} bash -c 'one "$1"' _ {} | sort)
if [ $# = 0 ]; then
  bad=$(awk '/^[-*] .*\|/ && !/^- \*\*[^*]+\*\*/ { printf "%-14s %s\n", "bad line", substr($0, 1, 60) }' "$list")
  result=$(printf '%s\n' "$result" "$bad" | grep .) || true
fi
printf '%s\n' "$result" | grep -v '^current$' || true
if [ $# = 0 ]; then
  find -L "$clones" -mindepth 3 -maxdepth 3 -name .git 2>/dev/null | while IFS= read -r deep; do
    deep=${deep%/.git}; [ -e "$(dirname "$deep")/.git" ] || printf '%-14s %s\n' "not looked at" "${deep#"$clones"/}: a clone inside another folder"
  done
fi
echo "$(printf '%s\n' "$result" | grep -c '^current$' || true) of $(printf '%s\n' "$result" | grep -c . || true) repositories have a line written from their current commit"
[ $# -gt 0 ] || echo "It looked at REPOSITORIES.md and at the clones directly in $place"
