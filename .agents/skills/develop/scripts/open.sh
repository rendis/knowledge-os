#!/usr/bin/env bash
# Opens the code of a case: a worktree in .work/<case>/<repository>/, connected to the domain's Railguard.
#
#   open.sh <case> <clone> <branch>
#
# A branch that exists, here or in the remote, is continued. A new one starts at the remote's default branch, or
# at the one that `ref:` names in the repository's line of REPOSITORIES.md.
set -euo pipefail
[ $# = 3 ] && [ -n "$1" ] && [ -n "$3" ] || { sed -n '2,7s/^# \{0,1\}//p' "$0" >&2; exit 2; }
domain=$(git -C "$(cd -P "$(dirname "$0")" && pwd)" rev-parse --show-toplevel)
clone=$(git -C "$2" rev-parse --show-toplevel)
branch=$3
case "$1" in */* | .*) echo "open: the case is one folder name, not $1" >&2; exit 2 ;; esac
target="$domain/.work/$1/$(basename "$clone")"
[ ! -e "$target" ] || { echo "open: $target is already there" >&2; exit 1; }

# A Git command run by mistake between worktrees fails here instead of acting on the domain.
[ -e "$domain/.work/.git" ] || git init -q --bare "$domain/.work/.git"
git -C "$clone" fetch -q origin
if git -C "$clone" show-ref -q --verify "refs/heads/$branch"; then
  git -C "$clone" worktree add -q "$target" "$branch"
elif git -C "$clone" show-ref -q --verify "refs/remotes/origin/$branch"; then
  git -C "$clone" worktree add -q --track -b "$branch" "$target" "origin/$branch"
else
  ref=$(grep -F -- "- **$(basename "$clone")**" "$domain/REPOSITORIES.md" 2>/dev/null | sed -n 's/.*| ref: *\([^ |]*\).*/\1/p' | head -1) || true
  # A clone keeps the default branch it was made with until it is asked again.
  [ -n "$ref" ] || git -C "$clone" remote set-head origin --auto >/dev/null
  git -C "$clone" worktree add -q --no-track -b "$branch" "$target" "origin/${ref:-HEAD}"
fi
echo "opened ${target#"$domain"/} on $branch"
# What Git ignores does not come along. The clone's .env files are linked, so that no secret is copied.
while IFS= read -r -d '' file; do
  case "${file##*/}" in .env | .env.*) ;; *) continue ;; esac
  [ ! -e "$target/$file" ] && git -C "$target" check-ignore -q "$file" || continue
  mkdir -p "$(dirname "$target/$file")"
  ln -s "$clone/$file" "$target/$file"
  echo "linked $file from your clone"
done < <(git -C "$clone" ls-files -z --others --ignored --exclude-standard --directory)
[ ! -f "$domain/.railguard/project.yaml" ] || "$domain/.railguard/bin/railguard" connect "$target" || {
  echo "open: the worktree is open, but Railguard does not check its commits" >&2; exit 4; }
