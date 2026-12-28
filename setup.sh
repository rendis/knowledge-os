#!/usr/bin/env bash
# Creates a domain, or updates the one that is already there. The same command does both:
#
#   curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- <folder>
#   ./setup.sh <folder>                   the same, from a clone of the template
#
# In a terminal it asks what is missing. Without one, or to skip the questions:
#
#   --clones <folder>                     where you keep your clones of the domain's repositories
#   --railguard                           check the code with Railguard, and ask what to check
#   --railguard -- <options>              the same without asking: `railguard init --repositories` gets the options
#                                         for example: --railguard -- go typescript --harness claude-code codex
#   --no-railguard                        leave Railguard out, and remove it if it was there
#
# An update replaces only the common files: the marked block of AGENTS.md, cases/_template.md and the
# skills of the template. Notes, cases and the rest of the domain are never touched. Nothing is committed.
set -euo pipefail

usage() {
  cat <<'U'
Creates a domain, or updates the one that is already there.

  setup.sh [<folder>]                       asks what is missing
  setup.sh <folder> --clones <folder>       where you keep your clones: saved in AGENTS.personal.md
  setup.sh <folder> --no-railguard          without Railguard; removes it if it was there
  setup.sh <folder> --railguard             with Railguard, and asks what to check
  setup.sh <folder> --railguard -- <options>
                                            the same without asking. The options are the ones of
                                            `railguard init --repositories`, for example:
                                            --railguard -- go typescript --harness claude-code codex
U
}

# --- What it looks like

style() { # colors only in a terminal that wants them
  b="" d="" c="" g="" y="" r="" x=""
  if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-dumb}" != dumb ]; then
    b=$'\033[1m' d=$'\033[2m' c=$'\033[36m' g=$'\033[32m' y=$'\033[33m' r=$'\033[31m' x=$'\033[0m'
  fi
}
open_frame() { printf '%s┌%s  %s%s%s\n' "$d" "$x" "$b" "$1" "$x"; }
section() { printf '%s│%s\n%s◇%s  %s%s%s%s\n' "$d" "$x" "$g" "$x" "$b" "$1" "$x" "${2:+  $2}"; }
line() { printf '%s│%s  %s\n' "$d" "$x" "$*"; }
entry() { # <mark> <name> <what it is>
  local color=$d; case "$1" in +) color=$g ;; '~') color=$y ;; -) color=$r ;; esac
  printf '%s│%s  %s%s%s %-22s%s%s%s\n' "$d" "$x" "$color" "$1" "$x" "$2" "$d" "$3" "$x"
}
close_frame() { printf '%s│%s\n%s└%s  %s\n' "$d" "$x" "$d" "$x" "$1"; }
fail() { printf '%s■  setup:%s %s\n' "$r" "$x" "$*" >&2; exit 1; }
short() { case "$1" in "$HOME"/*) printf '~%s' "${1#"$HOME"}" ;; *) printf '%s' "$1" ;; esac; }

# ask <question> <yes|no: the default>: arrows or y/n, then Enter. Leaves yes or no in $answer.
ask() {
  local key rest
  answer=$2
  printf '%s│%s\n%s◆%s  %s\n' "$d" "$x" "$c" "$x" "$1"
  while :; do
    if [ "$answer" = yes ]; then printf '\r%s│%s  %s●%s Yes  %s○ No%s ' "$c" "$x" "$g" "$x" "$d" "$x"
    else printf '\r%s│%s  %s○ Yes%s  %s●%s No ' "$c" "$x" "$d" "$x" "$g" "$x"; fi
    IFS= read -rsn1 key <&3 || { echo; fail "cancelled"; }
    case "$key" in
      "") break ;;
      [yYsS]) answer=yes ;;
      [nN]) answer=no ;;
      $'\033') read -rsn2 -t 1 rest <&3 || rest=""
        case "$rest" in "[C" | "[D" | "[A" | "[B") if [ "$answer" = yes ]; then answer=no; else answer=yes; fi ;; esac ;;
    esac
  done
  echo
}

# --- Where this person keeps the clones. The list of repositories is everyone's; this is only theirs.

expanded() { case "$1" in "~") printf '%s' "$HOME" ;; "~/"*) printf '%s' "$HOME/${1#\~/}" ;; *) printf '%s' "$1" ;; esac; }
known_clones() { sed -n 's/^Repositories cloned in: *//p' "$folder/AGENTS.personal.md" 2>/dev/null | grep -vx 'not set'; }
ask_clones() {
  local reply
  while :; do
    printf '%s│%s\n%s◆%s  Folder where you have its repositories cloned  %sEnter to leave it for later%s\n%s│%s  ' "$d" "$x" "$c" "$x" "$d" "$x" "$c" "$x"
    read -r reply <&3 || { echo; fail "cancelled"; }
    [ -n "$reply" ] || return 0
    clones=$(expanded "$reply")
    [ ! -d "$clones" ] || return 0
    line "$y$reply is not a folder$x"; clones=""
  done
}
save_clones() {
  local file="$folder/AGENTS.personal.md" new
  new=$(mktemp)
  LINE="Repositories cloned in: $(short "$clones")" awk '
    /^Repositories cloned in:/ { if (!done) print ENVIRON["LINE"]; done = 1; next } { print }
    END { if (!done) print "\n" ENVIRON["LINE"] }' "$file" >"$new"
  cat "$new" >"$file"; rm -f "$new"
}

# --- Railguard

railguard_minimum=0.4.0
railguard_install="curl -fsSL https://raw.githubusercontent.com/rendis/agent-railguard/main/install.sh | bash"
older() { [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -t. -k1,1n -k2,2n -k3,3n | head -1)" = "$1" ]; }
configured() { grep -qx 'scope: repositories' "$folder/.railguard/project.yaml" 2>/dev/null; }
# Railguard checks every repository below the domain. The ones outside .work/ are somebody's own clones.
clones_inside() {
  local found
  find "$folder" \( -path "$folder/.git" -o -path "$folder/.work" -o -name node_modules \) -prune -o -name .git -print -prune 2>/dev/null | while IFS= read -r found; do
    found=${found%/.git}
    [ -n "$(git -C "$found" rev-parse --show-superproject-working-tree 2>/dev/null)" ] || printf '%s\n' "${found#"$folder"/}"
  done
}
# Railguard reports every step: that only matters when one fails.
quietly() { local log; log=$(mktemp); "$@" >"$log" 2>&1 || { grep -v "^[›✓]" "$log" >&2; rm -f "$log"; return 1; }; rm -f "$log"; }

need_railguard() {
  local version problem="" fix=$railguard_install
  version=$(git version | sed -E 's/[^0-9]*([0-9]+(\.[0-9]+)+).*/\1/')
  ! older "$version" 2.54.0 || fail "Railguard needs Git 2.54 or later to check one worktree only, and this is $version"
  if ! command -v railguard >/dev/null; then problem="Railguard is not installed"
  else
    version=$(railguard --version | sed 's/-.*//')
    if older "$version" "$railguard_minimum"; then problem="Railguard $version is too old: it takes $railguard_minimum or later"; fix="railguard self-update"; fi
  fi
  [ -n "$problem" ] || return 0
  [ -n "$interactive" ] || fail "$problem. Run: $fix"
  ask "$problem. Run this now?  $d$fix$x" yes
  [ "$answer" = yes ] || fail "$problem. Nothing was written"
  bash -c "$fix" </dev/null || fail "it could not be installed. Nothing was written"
  PATH="${RAILGUARD_INSTALL_DIR:-$HOME/.local/bin}:$PATH"; hash -r
  command -v railguard >/dev/null && ! older "$(railguard --version | sed 's/-.*//')" "$railguard_minimum" ||
    fail "Railguard $railguard_minimum is still not available. Nothing was written"
}

# --- The whole run is a function, so that a download cut short runs nothing.

main() {
  local arg skill question start end skills template update has new given name hidden shared inside record unchecked=""
  style
  folder="" clones="" choice="" given="" options=()
  while [ $# -gt 0 ]; do
    arg=$1; shift
    case "$arg" in
      --clones) [ $# -gt 0 ] || { usage >&2; exit 2; }; clones=$(expanded "$1"); shift
        [ -d "$clones" ] || fail "--clones: $clones is not a folder" ;;
      --railguard) choice=yes ;;
      --no-railguard) choice=no ;;
      --) given=1; options=("$@"); break ;;
      -h | --help) usage; exit 0 ;;
      -*) usage >&2; exit 2 ;;
      *) [ -z "$folder" ] || { usage >&2; exit 2; }; folder=$arg ;;
    esac
  done
  [ -z "$given" ] || { [ "$choice" = yes ] && [ ${#options[@]} -gt 0 ]; } || { usage >&2; exit 2; }

  # Piped into bash, the input is this script: the answers come from the terminal.
  interactive=""
  if [ -t 1 ]; then
    if [ -t 0 ]; then exec 3<&0; interactive=1
    elif { exec 3</dev/tty; } 2>/dev/null; then interactive=1; fi
  fi
  [ -n "$folder" ] || [ -n "$interactive" ] || { usage >&2; exit 2; }

  open_frame "knowledge-os"
  if [ -z "$folder" ]; then
    printf '%s│%s\n%s◆%s  Folder of the domain, new or existing\n%s│%s  ' "$d" "$x" "$c" "$x" "$c" "$x"
    read -r folder <&3; [ -n "$folder" ] || fail "no folder was given"
    folder=$(expanded "$folder")
  fi

  template=""
  if [ -f "${BASH_SOURCE[0]:-}" ]; then template=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P); fi
  if [ -z "$template" ] || [ ! -f "$template/cases/_template.md" ]; then
    download=$(mktemp -d); trap 'rm -rf "$download"' EXIT
    git clone -q --depth 1 "${KNOWLEDGE_OS_REPO:-https://github.com/rendis/knowledge-os}" "$download/template" || fail "the template could not be downloaded"
    template="$download/template"
  fi
  start='<!-- knowledge-os:start'
  end='<!-- knowledge-os:end -->'
  skills=$(cd "$template/.agents/skills" && ls)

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
    # Git would neither show nor undo these two.
    hidden=$(for skill in $skills; do git -C "$folder" ls-files --others --ignored --exclude-standard -- ".agents/skills/$skill"; done | grep -v '\(^\|/\)\.DS_Store$') || true
    [ -z "$hidden" ] || fail "the update would delete these files, which Git ignores. Move them out of the common skills first:
$hidden"
    hidden=$(git -C "$folder" ls-files -v -- "${common[@]}" | grep '^[a-zS] ') || true
    [ -z "$hidden" ] || fail "Git hides the changes to these common files, and the update would delete them. Show them with git update-index --no-skip-worktree --no-assume-unchanged <file>, and save what is yours:
$hidden"
    shared=$(git -C "$folder" ls-files -- AGENTS.personal.md cases/private)
    [ -z "$shared" ] || fail "Git tracks files that are only yours, so whoever has this folder sees them. Take them out with git rm --cached, and commit. The history keeps them:
$shared"
    update=1
  fi
  section "Domain" "$(short "$folder")  $d$(if [ -n "$update" ]; then echo "update"; else echo "new"; fi)$x"

  if [ -z "$clones" ] && [ -n "$interactive" ] && [ -z "$(known_clones)" ]; then ask_clones; fi
  [ -z "$clones" ] || clones=$(cd "$clones" && pwd -P)

  has=""; [ ! -f "$folder/.railguard/project.yaml" ] || has=1
  if [ -z "$choice" ]; then
    if [ -n "$interactive" ]; then
      if [ -n "$has" ]; then ask "Keep checking the code with Railguard?" yes
      else ask "Check the code with Railguard?  ${d}It stops a commit that fails them$x" no; fi
      choice=$answer
    elif [ -n "$has" ]; then choice=yes
    elif [ -n "$update" ]; then choice=no
    else fail "say --railguard or --no-railguard"; fi
  fi
  if [ "$choice" = yes ]; then
    need_railguard
    inside=$([ ! -d "$folder" ] || clones_inside)
    [ -z "$inside" ] || fail "Railguard would also check the commits of these clones, because they are inside the domain. Move them out of it, or use --no-railguard:
$inside"
    if [ -n "$given" ]; then
      # A wrong option must not leave a domain halfway.
      trial=$(mktemp -d); git init -q "$trial"
      quietly railguard --cwd "$trial" init --repositories "${options[@]}" --plan-only || { rm -rf "$trial"; fail "Railguard does not accept those options. Nothing was written"; }
      rm -rf "$trial"
    elif ! configured && [ -z "$interactive" ]; then
      fail "without a terminal, say what to check: --railguard -- go typescript --harness claude-code codex"
    fi
  elif [ -n "$has" ]; then command -v railguard >/dev/null || fail "removing Railguard needs its command: $railguard_install"; fi

  # --- The common files

  if [ -z "$update" ]; then
    mkdir -p "$folder"; folder=$(cd "$folder" && pwd -P)
    git init -q -b main "$folder"
  fi
  touch "$folder/.gitignore"
  [ -z "$(tail -c1 "$folder/.gitignore")" ] || echo >>"$folder/.gitignore"
  while IFS= read -r name; do
    [ -z "$name" ] || grep -qxF -- "$name" "$folder/.gitignore" || printf '%s\n' "$name" >>"$folder/.gitignore"
  done <"$template/.gitignore"
  for name in AGENTS.personal.md cases/private/ .work/; do
    git -C "$folder" check-ignore -q "$name" || fail "Git would share $name, which is only yours, because of a rule that starts with !. Take it out:
$(cd "$folder" && grep -Hn '^!' .gitignore cases/.gitignore 2>/dev/null)"
  done
  if [ -z "$update" ]; then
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
  personal=""
  if [ ! -e "$folder/AGENTS.personal.md" ]; then personal=1; cp "$template/.agents/personal.md" "$folder/AGENTS.personal.md"; fi
  [ -z "$clones" ] || save_clones
  list="" record=""
  if [ ! -e "$folder/REPOSITORIES.md" ]; then list=1; cp "$template/.agents/repositories.md" "$folder/REPOSITORIES.md"; fi
  if [ ! -e "$folder/repositories.conf" ]; then record=1; cp "$template/.agents/repositories.conf" "$folder/repositories.conf"; fi

  if [ -z "$update" ]; then
    section "Created"
    entry + AGENTS.md "the framework's rules, then the ones of your domain"
    entry + AGENTS.personal.md "how you like to work; Git ignores it"
    entry + REPOSITORIES.md "the repositories of the domain, for everyone"
    entry + repositories.conf "which commit of each one was read; your agent keeps it"
    entry + notes/ "what is known and the code does not say"
    entry + cases/ "one folder per investigation"
    entry + .agents/skills/ "$(printf '%s' "$skills" | tr '\n' ' ' | sed 's/ $//; s/ /, /g')"
  else
    section "Common files"
    changes=$(git -C "$folder" status --porcelain --untracked-files=all -- "${common[@]}")
    [ -n "$changes$personal$list$record" ] || line "${d}already up to date$x"
    [ -z "$changes" ] || while IFS= read -r name; do
      case "$name" in '??'*) entry + "${name#???}" "" ;; ' D'*) entry - "${name#???}" "" ;; *) entry '~' "${name#???}" "" ;; esac
    done <<<"$changes"
    [ -z "$personal" ] || entry + AGENTS.personal.md "how you like to work; Git ignores it"
    [ -z "$list" ] || entry + REPOSITORIES.md "the repositories of the domain, for everyone"
    [ -z "$record" ] || entry + repositories.conf "which commit of each one was read; your agent keeps it"
    line "${d}Your notes, cases, skills and rules were not touched$x"
  fi

  section "Your clones" "$d$(known_clones || echo "not set: the agent will ask you")$x"
  if [ -n "$clones" ]; then line "saved in AGENTS.personal.md"; fi

  # --- Railguard: it asks what to check; this script only says that the code is in the repositories below.

  if [ "$choice" = yes ]; then
    if [ -n "$given" ]; then
      quietly railguard --cwd "$folder" init --repositories "${options[@]}" --yes || fail "Railguard could not be configured. The domain is in place; Git shows what changed"
    elif ! configured; then
      close_frame "Railguard asks what to check"
      echo; railguard --cwd "$folder" init --repositories <&3 || true; echo
      open_frame "knowledge-os"
    fi
    if configured; then
      section "Railguard" "${d}checks the commits here and in .work/ with what .railguard/project.yaml names$x"
      while IFS= read -r name; do entry "·" "$name" ""; done < <(sed -n 's/^ *- ref: *//p' "$folder/.railguard/project.yaml")
      # Applying a configuration connects the open cases; one that was already there does it here.
      connections=$(railguard --cwd "$folder" connect 2>&1) || unchecked=1
      case "$connections" in "No repository"*) line "${d}The agent connects each repository it opens: you do not have to$x" ;; *) while IFS= read -r name; do line "$name"; done <<<"$connections" ;; esac
    else
      section "Railguard" "${y}not configured: it checks nothing yet$x"
      line "To do it later, run in that folder: railguard init --repositories"
    fi
  elif [ -n "$has" ]; then
    quietly railguard --cwd "$folder" remove --all --yes || fail "Railguard could not be removed. Git shows what changed"
    # Only what Git can give back.
    git -C "$folder" ls-files -z -- .railguard/repositories | (cd "$folder" && xargs -0 rm -f --)
    find "$folder/.railguard" -depth -type d -empty -delete 2>/dev/null || true
    section "Railguard" "${y}removed: no commit is checked$x"
    [ ! -d "$folder/.railguard" ] || line "left there, because Git ignores it: $(cd "$folder" && find .railguard -type f | tr '\n' ' ')"
  else
    section "Railguard" "${y}left out: no commit is checked$x"
  fi

  # --- What is left to the user

  pending=1
  [ -z "$update$list$record" ] || [ -n "$list$record" ] || [ -n "$(git -C "$folder" status --porcelain --untracked-files=all -- "${common[@]}")" ] || pending=""
  if [ -n "$pending" ]; then
    section "Next steps"
    if [ -n "$update" ]; then line "1. Review the update with ${b}git diff$x, and commit it"
    else
      line "1. In ${b}AGENTS.md$x, fill in what is between < and >: the domain and its live sources"
      line "2. In ${b}REPOSITORIES.md$x, list its repositories. Ask your agent to do it from your clones"
      line "3. Commit"
      line "4. Open your agent in the folder and say, for example: ${b}investigate ABC-123$x"
    fi
    if [ "$choice" = yes ] && configured && [ -n "$(git -C "$folder" status --porcelain -- .railguard)" ]; then
      line "${y}Until .railguard is committed and, with a remote, in its main branch, commits in .work/ are blocked$x"
    fi
  fi
  close_frame "$(if [ -n "$update" ]; then echo "Updated"; else echo "Created"; fi) $(short "$folder")"
  [ -z "$unchecked" ] || fail "the domain is in place, but Railguard does not check the code that says NOT connected. Fix it, then run there: railguard connect"
}

main "$@"
