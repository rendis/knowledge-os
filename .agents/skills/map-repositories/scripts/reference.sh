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
name=$(basename "$clone")
fail() { echo "reference: $name: $2" >&2; exit "$1"; }
[ -e "$clone/.git" ] || fail 2 "$clone is not the root of a clone"

line=$(NAME="- **$name**" awk 'index($0, ENVIRON["NAME"]) == 1' "$domain/REPOSITORIES.md")
case "$line" in *$'\n'*) fail 3 "$(printf '%s\n' "$line" | wc -l | tr -d ' ') lines in REPOSITORIES.md. Leave one" ;; esac
ref=$(printf '%s\n' "$line" | sed -n 's/.*|[[:space:]]*ref[[:space:]]*:[[:space:]]*\([^[:space:]|]*\).*/=\1/p')
[ "$ref" != "=" ] || fail 3 "its ref: names no branch"
ref=${ref#=}

if ! error=$(git -C "$clone" fetch -q origin "${ref:+refs/heads/}${ref:-HEAD}" 2>&1); then
  disk=$(git -C "$clone" log -1 --format=%cs "refs/remotes/origin/${ref:-HEAD}" 2>/dev/null) || disk="an unknown date"
  fail 1 "could not fetch ${ref:-its default branch}: ${error%%$'\n'*}. What is on disk is from $disk"
fi
git -C "$clone" rev-parse --verify -q 'FETCH_HEAD^{commit}'
