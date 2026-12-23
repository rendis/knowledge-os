#!/usr/bin/env bash
# Creates a domain from this template, or updates the one that is already there.
#
#   ./setup.sh <folder>                   asks whether to integrate Railguard
#   ./setup.sh <folder> --railguard       integrates it
#   ./setup.sh <folder> --no-railguard    leaves it out, and removes it if it was there
#
# An update replaces only the common files: the marked block of AGENTS.md, cases/_template.md and the
# skills of the template. Notes, cases and the rest of the domain are never touched. Nothing is committed.
set -euo pipefail

usage() { sed -n '2,9s/^# \{0,1\}//p' "$0"; }
say() { printf '%s\n' "$*"; }
fail() { printf 'setup: %s\n' "$*" >&2; exit 1; }

folder="" choice=""
for arg in "$@"; do
  case "$arg" in
    --railguard) choice=yes ;;
    --no-railguard) choice=no ;;
    -h | --help) usage; exit 0 ;;
    -*) usage >&2; exit 2 ;;
    *) [ -z "$folder" ] || { usage >&2; exit 2; }; folder=$arg ;;
  esac
done
[ -n "$folder" ] || { usage >&2; exit 2; }

template=$(cd "$(dirname "$0")" && pwd -P)
start='<!-- knowledge-os:start'
end='<!-- knowledge-os:end -->'
skills=$(cd "$template/.agents/skills" && ls)
railguard_minimum="0.4.0"

# --- What is there, and what can be done. Nothing is written until all of this passes.

update=""
if [ -e "$folder" ] && [ -n "$(ls -A "$folder" 2>/dev/null)" ]; then
  folder=$(cd "$folder" && pwd -P)
  [ "$folder" != "$template" ] || fail "choose another folder: this one is the template"
  [ -f "$folder/AGENTS.md" ] && [ "$(grep -c "^$start" "$folder/AGENTS.md")" = 1 ] && [ "$(grep -cxF -- "$end" "$folder/AGENTS.md")" = 1 ] ||
    fail "$folder is not empty and its AGENTS.md does not have the knowledge-os block, so it is not a domain of this template"
  [ "$(git -C "$folder" rev-parse --show-toplevel 2>/dev/null)" = "$folder" ] || fail "$folder is not the root of a Git repository"
  common=(AGENTS.md .gitignore cases/_template.md .railguard)
  for skill in $skills; do common+=(".agents/skills/$skill" ".claude/skills/$skill"); done
  [ -z "$(git -C "$folder" status --porcelain --untracked-files=all -- "${common[@]}")" ] ||
    fail "commit or discard your changes to the common files first, so that Git can show and undo what the update does:
$(git -C "$folder" status --short --untracked-files=all -- "${common[@]}")"
  update=1
fi

has=""; [ ! -d "$folder/.railguard" ] || has=1
if [ -z "$choice" ]; then
  if [ -t 0 ]; then
    if [ -n "$has" ]; then question="Keep Railguard in this domain? [Y/n] "; else question="Integrate Railguard, so that commits to the code of a case are checked? [y/N] "; fi
    read -r -p "$question" answer
    case "$answer" in [yYsS]*) choice=yes ;; [nN]*) choice=no ;; *) if [ -n "$has" ]; then choice=yes; else choice=no; fi ;; esac
  elif [ -n "$has" ]; then choice=yes
  elif [ -n "$update" ]; then choice=no
  else fail "say --railguard or --no-railguard"; fi
fi

# Railguard reports every step: that only matters when one fails.
quietly() { local log; log=$(mktemp); "$@" >"$log" 2>&1 || { cat "$log" >&2; rm -f "$log"; fail "\`$1\` failed. The common files are in place; Git shows what changed."; }; rm -f "$log"; }
older() { [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -t. -k1,1n -k2,2n -k3,3n | head -1)" = "$1" ]; }
if [ "$choice" = yes ] || [ -n "$has" ]; then
  command -v railguard >/dev/null || fail "Railguard is not installed: https://github.com/rendis/agent-railguard"
fi
if [ "$choice" = yes ]; then
  version=$(railguard --version | sed 's/-.*//')
  ! older "$version" "$railguard_minimum" || fail "Railguard $version cannot check several repositories from one folder: it needs $railguard_minimum or later"
  version=$(git version | sed -E 's/[^0-9]*([0-9]+(\.[0-9]+)+).*/\1/')
  ! older "$version" 2.54.0 || fail "Git $version cannot run the checks in one worktree only: it needs 2.54 or later"
fi

# --- The common files

if [ -z "$update" ]; then
  mkdir -p "$folder"; folder=$(cd "$folder" && pwd -P)
  git init -q -b main "$folder"
  mkdir -p "$folder/notes"; : >"$folder/notes/.gitkeep"
  cp "$template/AGENTS.md" "$folder/AGENTS.md"
else
  new=$(mktemp)
  # Everything outside the block is the domain's and stays as it is.
  awk -v start="$start" -v end="$end" '
    FNR == NR { if (index($0, start) == 1) on = 1; if (on) block = block $0 "\n"; if ($0 == end) on = 0; next }
    index($0, start) == 1 { printf "%s", block; skip = 1 }
    !skip { print }
    $0 == end { skip = 0 }' "$template/AGENTS.md" "$folder/AGENTS.md" >"$new"
  cat "$new" >"$folder/AGENTS.md"; rm -f "$new"
fi
mkdir -p "$folder/cases" "$folder/.agents/skills" "$folder/.claude/skills"
cp "$template/cases/_template.md" "$folder/cases/_template.md"
for skill in $skills; do
  rm -rf "${folder:?}/.agents/skills/$skill"
  cp -R "$template/.agents/skills/$skill" "$folder/.agents/skills/$skill"
  ln -sfn "../../.agents/skills/$skill" "$folder/.claude/skills/$skill"
done
touch "$folder/.gitignore"
[ -z "$(tail -c1 "$folder/.gitignore")" ] || echo >>"$folder/.gitignore"
while IFS= read -r line; do
  [ -z "$line" ] || grep -qxF -- "$line" "$folder/.gitignore" || printf '%s\n' "$line" >>"$folder/.gitignore"
done <"$template/.gitignore"

# --- Railguard: it asks what to check; this script only says that the code is in the repositories below.

connect() { # [--off]: the cases that are open follow the choice
  for work in "$folder"/.work/*/*/; do
    [ ! -e "$work/.git" ] || railguard --cwd "$folder" connect "$@" "${work%/}" || true
  done
}
configured() { grep -qx 'scope: repositories' "$folder/.railguard/project.yaml" 2>/dev/null; }
if [ "$choice" = yes ]; then
  if ! configured && [ -t 0 ] && [ -t 1 ]; then railguard --cwd "$folder" init --repositories || true; fi
  if configured; then connect; fi
elif [ -n "$has" ]; then
  connect --off
  quietly railguard --cwd "$folder" remove --all --yes
  rm -rf "$folder/.railguard/repositories"
  rmdir "$folder/.railguard" 2>/dev/null || true
fi

say ""
if [ -n "$update" ]; then say "Updated $folder. Review it with \`git diff\` and commit it."
else say "Created $folder. In its AGENTS.md, fill in what is between < and >, then commit."; fi
if [ "$choice" = yes ] && configured; then
  say "Railguard checks the code of the cases once .railguard is committed here and, if this folder has a"
  say "remote, is in its main branch. Until then it blocks every commit there."
elif [ "$choice" = yes ]; then
  say "Railguard does not check anything yet. In that folder, run: railguard init --repositories"
  say "Without a terminal, name everything: railguard init --repositories go typescript --harness codex claude-code gemini --yes"
fi
