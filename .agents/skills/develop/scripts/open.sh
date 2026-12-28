#!/usr/bin/env bash
# Opens the code of a case: a worktree in .work/<case>/<repository>/, connected to the domain's Railguard.
#
#   open.sh <case> <clone> <branch>
#
# A branch that exists, here or in the remote, is continued. A new one starts at the remote's default branch, or
# at the `ref` of the repository in repositories.conf. One that is already open stays as it is. Then it says how
# the branch compares with the remote.
set -euo pipefail
[ $# = 3 ] && [ -n "$1" ] && [ -n "$3" ] || { sed -n '2,8s/^# \{0,1\}//p' "$0" >&2; exit 2; }
domain=$(git -C "$(cd -P "$(dirname "$0")" && pwd)" rev-parse --show-toplevel)
clone=$(cd "$2" && pwd)
[ -e "$clone/.git" ] || { echo "open: $2 is not the root of a clone" >&2; exit 2; }
branch=$3
case "$1" in */* | .*) echo "open: the case is one folder name, not $1" >&2; exit 2 ;; esac
target="$domain/.work/$1/$(basename "$clone")"
common() { git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null; }
if [ -e "$target" ]; then
  [ "$(common "$target")" = "$(common "$clone")" ] && [ "$(git -C "$target" branch --show-current)" = "$branch" ] || {
    echo "open: $target is already there, and it is not $branch of that clone" >&2; exit 1; }
  echo "already open: ${target#"$domain"/} on $branch"
else
  # A Git command run by mistake between worktrees fails here instead of acting on the domain.
  [ -e "$domain/.work/.git" ] || git init -q --bare "$domain/.work/.git"
  # The remote decides, not what the clone remembers of it.
  there=0; git -C "$clone" ls-remote --exit-code origin "refs/heads/$branch" >/dev/null 2>&1 || there=$?
  if git -C "$clone" show-ref -q --verify "refs/heads/$branch"; then
    git -C "$clone" worktree add -q "$target" "$branch"
  elif [ $there = 0 ]; then
    git -C "$clone" fetch -q --no-tags --no-write-fetch-head origin "+refs/heads/$branch:refs/remotes/origin/$branch"
    git -C "$clone" worktree add -q --no-track -b "$branch" "$target" "refs/remotes/origin/$branch"
    git -C "$clone" config "branch.$branch.remote" origin
    git -C "$clone" config "branch.$branch.merge" "refs/heads/$branch"
  elif [ $there = 2 ]; then
    start=$("$domain/.agents/skills/map-repositories/scripts/reference.sh" "$clone")
    git -C "$clone" worktree add -q --no-track -b "$branch" "$target" "$start"
  else
    echo "open: the remote of $clone does not answer" >&2; exit 1
  fi
  echo "opened ${target#"$domain"/} on $branch"
fi
"$domain/.agents/skills/develop/scripts/compare.sh" "$target" || true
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
