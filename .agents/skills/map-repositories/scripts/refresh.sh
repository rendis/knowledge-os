#!/usr/bin/env bash
# Says which repositories nobody read, or changed in the remote after they were read.
#
#   refresh.sh [<repository>...]     without names, every one
#
# No file or branch of a clone changes.
set -euo pipefail
here=$(cd -P "$(dirname "$0")" && pwd)
domain=$(git -C "$here" rev-parse --show-toplevel)
conf="$domain/repositories.conf" list="$domain/REPOSITORIES.md"
place=$(sed -n 's/^Repositories cloned in: *//p' "$domain/AGENTS.personal.md" 2>/dev/null | head -1)
case "$place" in "~") clones=$HOME ;; "~/"*) clones="$HOME/${place#\~/}" ;; *) clones=$place ;; esac
[ -d "$clones" ] || { echo "refresh: AGENTS.personal.md does not say in which folder the repositories are cloned" >&2; exit 2; }
"$here/reference.sh"
[ -r "$list" ] || { echo "refresh: REPOSITORIES.md cannot be read" >&2; exit 2; }

one() {
  local name=$1 clone="$clones/$1" now seen old
  say() { printf '%-14s %s\n' "$1" "$name${2:+: $2}"; }
  [ -e "$clone/.git" ] || { say "no clone"; return; }
  now=$("$here/reference.sh" "$clone" 2>&1) || {
    if [ $? = 3 ]; then say "bad record" "${now#reference: *: }"; else say "not fetched" "${now#reference: *: }"; fi; return; }
  now=${now##*$'\n'}
  seen=$(git config --file "$conf" --get-all "repository.$name.seen") || { say "not read"; return; }
  [[ "$seen" =~ ^[0-9a-f]{7,64}$ ]] || { say "bad record" "repositories.conf needs one commit in its seen"; return; }
  grep -qF "**$name**" "$list" || { say "not listed" "REPOSITORIES.md has no line for it"; return; }
  old=$(git -C "$clone" rev-parse --verify -q "$seen^{commit}") || { say "changed" "the commit in seen is not in this clone"; return; }
  if [ "$old" = "$now" ]; then echo current; else say "changed" "from $seen to ${now:0:10}"; fi
}
export -f one; export here conf list clones

names=$(if [ $# -gt 0 ]; then printf '%s\n' "$@"; else {
  git config --file "$conf" --name-only --list | sed 's/^repository\.//; s/\.[a-z]*$//'
  sed -n 's/^[-*+] *\*\*\([^*]*\)\*\*.*/\1/p' "$list"
  find -L "$clones" -mindepth 2 -maxdepth 2 -name .git | sed 's#/\.git$##; s#.*/##'
} | sort -u; fi)
result=$(printf '%s\n' "$names" | tr '\n' '\0' | xargs -0 -P 8 -I{} bash -c '[ -z "$1" ] || one "$1"' _ {} | sort)
printf '%s\n' "$result" | grep -v '^current$' || true
if [ $# = 0 ]; then
  find -L "$clones" -mindepth 3 -maxdepth 3 -name .git 2>/dev/null | while IFS= read -r deep; do
    deep=${deep%/.git}; [ -e "$(dirname "$deep")/.git" ] || printf '%-14s %s\n' "not looked at" "${deep#"$clones"/}: a clone inside another folder"
  done
fi
echo "$(printf '%s\n' "$result" | grep -c '^current$' || true) of $(printf '%s\n' "$result" | grep -c . || true) repositories did not change since they were read"
[ $# -gt 0 ] || echo "It looked at repositories.conf, REPOSITORIES.md and the clones directly in $place"
