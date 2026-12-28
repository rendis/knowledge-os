#!/usr/bin/env bash
# Asks the remote what it has now, and compares it with a worktree: its branch, and the commits that no branch
# of the remote has. Nothing that the clone remembers of the remote counts as published.
#
#   compare.sh <worktree>
#
# Only origin/<branch> changes in the clone. Exits 1 when the remote does not answer.
set -euo pipefail
[ $# = 1 ] || { sed -n '2,5s/^# \{0,1\}//p' "$0" >&2; exit 2; }
in_it() { git -C "$1" "${@:2}"; }
tree=$1
silent() { echo "could not ask the remote: it may have newer commits, or lack some of these"; exit 1; }
heads=$(in_it "$tree" ls-remote --heads origin 2>/dev/null) || silent
branch=$(in_it "$tree" branch --show-current)
mine="refs/remotes/origin/$branch"
# The commits that the remote has now, as far as they are in the clone.
known() { printf '%s\n' "$heads" | cut -f1 | in_it "$tree" cat-file --batch-check='%(objectname)' | grep -v ' missing$' || true; }
only_here() { in_it "$tree" rev-list --count HEAD --not $(known); }

if [ -z "$branch" ]; then echo "its commits are on no branch"
elif cut -f2 <<<"$heads" | grep -qxF "refs/heads/$branch"; then
  in_it "$tree" fetch -q --no-tags --no-write-fetch-head origin "+refs/heads/$branch:$mine" 2>/dev/null || silent
  behind=$(in_it "$tree" rev-list --count "HEAD..$mine")
  [ "$behind" = 0 ] || echo "the remote's $branch has $behind commit(s) that this copy lacks"
  # The clone notes each place where it saw that branch: what was there and is not any more, someone took out.
  before=$(in_it "$tree" reflog show --format=%H "$mine" 2>/dev/null) || before=""
  taken=$(($(in_it "$tree" rev-list --count HEAD --not "$mine") - $(in_it "$tree" rev-list --count HEAD --not "$mine" $before)))
  [ "$taken" = 0 ] || echo "the remote's $branch had at least $taken commit(s) of this copy and no longer does: someone took them out"
elif in_it "$tree" show-ref -q --verify "$mine" || in_it "$tree" config "branch.$branch.merge" >/dev/null; then
  echo "the remote no longer has $branch"
else echo "the remote does not have $branch"; fi

left=$(only_here)
# They may be in a branch that this clone never fetched.
if [ "$left" != 0 ]; then
  printf '%s\n' "$heads" | cut -f2 | in_it "$tree" fetch -q --no-tags --no-write-fetch-head --refmap= --stdin origin 2>/dev/null || silent
  left=$(only_here)
fi
if [ "$left" = 0 ]; then echo "the remote has every commit of this copy"; else echo "$left commit(s) of this copy are in no branch of the remote"; fi
