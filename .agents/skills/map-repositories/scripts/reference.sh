#!/usr/bin/env bash
# Asks the remote of a clone for the branch to read, and prints its commit.
#
#   reference.sh <clone>     without one, only checks repositories.conf
#
# The branch is the default one of the remote, or the `ref` of the repository in repositories.conf. What the
# clone remembers of the remote is never used: it may be old, or gone there. No file or branch of the clone
# changes. Exits 3 when repositories.conf does not say one thing.
set -euo pipefail
[ $# -le 1 ] || { sed -n '2,4s/^# \{0,1\}//p' "$0" >&2; exit 2; }
domain=$(git -C "$(cd -P "$(dirname "$0")" && pwd)" rev-parse --show-toplevel)
conf="$domain/repositories.conf"
name=""
fail() { echo "reference: ${name:+$name: }$2" >&2; exit "$1"; }
# Git reads the file: whatever it does not understand, or this does not know, stops here.
keys=$(git config --file "$conf" --name-only --list 2>&1) || fail 3 "${keys##*$'\n'}"
unknown=$(grep -vE '^(repository\..+\.(ref|seen))?$' <<<"$keys") && fail 3 "repositories.conf has a name that means nothing: ${unknown%%$'\n'*}"
[ $# = 1 ] || exit 0

clone=$(cd "$1" && pwd)
name=$(basename "$clone")
[ -e "$clone/.git" ] || fail 2 "$clone is not the root of a clone"
branch=HEAD note=""
if ref=$(git config --file "$conf" --get-all "repository.$name.ref"); then
  [ -n "$ref" ] && [ "${ref/$'\n'/}" = "$ref" ] || fail 3 "repositories.conf needs one branch in its ref"
  branch="refs/heads/$ref"
elif ! grep -qxF "repository.$name.seen" <<<"$keys"; then
  note="reference: $name is not in repositories.conf: this is the default branch of its remote"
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
[ -z "$note" ] || echo "$note" >&2
git -C "$clone" rev-parse --verify -q "$commit^{commit}" || fail 1 "$commit is not in the clone"
