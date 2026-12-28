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
clone=$(cd "$2" && pwd)
[ -e "$clone/.git" ] || { echo "open: $2 is not the root of a clone" >&2; exit 2; }
branch=$3
case "$1" in */* | .*) echo "open: the case is one folder name, not $1" >&2; exit 2 ;; esac
target="$domain/.work/$1/$(basename "$clone")"
[ ! -e "$target" ] || { echo "open: $target is already there" >&2; exit 1; }

# A Git command run by mistake between worktrees fails here instead of acting on the domain.
[ -e "$domain/.work/.git" ] || git init -q --bare "$domain/.work/.git"
# The remote decides, not what the clone remembers of it.
there=0; git -C "$clone" ls-remote --exit-code origin "refs/heads/$branch" >/dev/null 2>&1 || there=$?
[ $there != 0 ] || git -C "$clone" fetch -q --no-write-fetch-head origin "+refs/heads/$branch:refs/remotes/origin/$branch"
if git -C "$clone" show-ref -q --verify "refs/heads/$branch"; then
  git -C "$clone" worktree add -q "$target" "$branch"
elif [ $there = 0 ]; then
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
if [ $there = 0 ]; then
  behind=$(git -C "$target" rev-list --count "HEAD..refs/remotes/origin/$branch")
  ahead=$(git -C "$target" rev-list --count "refs/remotes/origin/$branch..HEAD")
  [ "$behind" = 0 ] || echo "the remote has $behind commit(s) of $branch that this copy lacks; this copy has $ahead that the remote lacks"
elif [ $there != 2 ]; then
  echo "could not ask the remote whether $branch has newer commits"
fi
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
