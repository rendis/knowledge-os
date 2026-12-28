#!/usr/bin/env bash
# Asks the remote of a clone for the branch to read, and prints its commit.
#
#   reference.sh <clone>
#
# The branch is the default one of the remote, or the one that `ref:` names in the repository's line of
# REPOSITORIES.md. What the clone remembers of the remote is never used: it may be old, or gone there.
# No file or branch of the clone changes. Exits 3 when the list does not say one thing.
set -euo pipefail
[ $# = 1 ] || { sed -n '2,4s/^# \{0,1\}//p' "$0" >&2; exit 2; }
domain=$(git -C "$(cd -P "$(dirname "$0")" && pwd)" rev-parse --show-toplevel)
clone=$(cd "$1" && pwd)
ref=""
name=$(basename "$clone")
fail() { echo "reference: $name: $2" >&2; exit "$1"; }
[ -e "$clone/.git" ] || fail 2 "$clone is not the root of a clone"

. "$(dirname "$0")/list.sh"
line=$(entry "$name") || fail 3 "$line"
branch=HEAD
if grep -qiE '\|[[:space:]]*ref[[:space:]]*:' <<<"$line"; then
  ref=$(field ref "$line") || fail 3 "its line needs one branch in ref:"
  branch="refs/heads/$ref"
fi

# Nothing here goes through FETCH_HEAD, which whoever uses the clone at the same time overwrites.
ask() {
  answer=$(git -C "$clone" ls-remote origin "$branch" 2>&1) || return 1
  commit=$(BRANCH="$branch" awk '$2 == ENVIRON["BRANCH"] { print $1 }' <<<"$answer")
  [ -n "$commit" ] || { answer="the remote does not have it"; return 1; }
  git -C "$clone" cat-file -e "$commit^{commit}" 2>/dev/null ||
    answer=$(git -C "$clone" fetch -q --no-tags --no-write-fetch-head --refmap= origin "$branch" 2>&1)
}
if ! ask; then
  disk=$(git -C "$clone" log -1 --format=%cs "refs/remotes/origin/${ref:-HEAD}" 2>/dev/null) || disk="an unknown date"
  fail 1 "could not fetch ${ref:-its default branch}: ${answer%%$'\n'*}. What is on disk is from $disk"
fi
git -C "$clone" rev-parse --verify -q "$commit^{commit}" || fail 1 "$commit is not in the clone"
