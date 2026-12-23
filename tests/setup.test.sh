#!/usr/bin/env bash
# Tests setup.sh on throwaway repositories, with a stand-in for Railguard that records what it is asked.
set -uo pipefail
root=$(cd "$(dirname "$0")/.." && pwd -P)
box=$(cd "$(mktemp -d)" && pwd -P); trap 'rm -rf "$box"' EXIT
export HOME="$box" GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@x GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@x
export VERSION=0.4.0; failed=0
ok() { if eval "$2"; then echo "ok    $1"; else echo "FAIL  $1"; failed=1; fi; }

mkdir "$box/bin"; cat >"$box/bin/railguard" <<'R'
#!/usr/bin/env bash
[ "$1" != --version ] || { echo "$VERSION"; exit; }
cd "$2" || exit 1; shift 2
echo "$*" >>"$HOME/asked"
[ "$1" != remove ] || rm -r .railguard/project.yaml
R
chmod +x "$box/bin/railguard"; export PATH="$box/bin:$PATH"
setup() { "$root/setup.sh" "$@" </dev/null >"$box/out" 2>&1; }
commit() { git -C "$1" add -A && git -C "$1" commit -qm "${2:-change}" >"$box/out" 2>&1; }

# Create
d="$box/it's a domain"
ok "asks for the choice when there is no terminal" '! setup "$d" && [ ! -e "$d" ]'
ok "refuses a folder that is something else" 'mkdir "$box/other" && echo x >"$box/other/a" && ! setup "$box/other" --railguard && [ "$(ls -A "$box/other")" = a ]'
ok "refuses an old Railguard and writes nothing" '! VERSION=0.3.1 setup "$d" --railguard && [ ! -e "$d" ]'
ok "creates a domain without Railguard" 'setup "$d" --no-railguard && [ ! -e "$d/.railguard" ] && [ -f "$d/.claude/skills/develop/SKILL.md" ]'
commit "$d"

# Update
printf '# Pay\n\nOurs.\n\n' >"$box/head"; sed '1,/^This folder/d' "$d/AGENTS.md" | sed 's/^Repositories, .*/Repositories: mine/; s/^Apply this to every.*/old text/' >"$box/rest"
cat "$box/head" "$box/rest" >"$d/AGENTS.md"; echo /mine/ >>"$d/.gitignore"; echo fact >"$d/notes/n.md"; echo old >"$d/.agents/skills/develop/gone.md"
mkdir -p "$d/.agents/skills/own"; echo own >"$d/.agents/skills/own/SKILL.md"
ok "refuses while common files have uncommitted changes" '! setup "$d" && grep -q "old text" "$d/AGENTS.md" && grep -q AGENTS.md "$box/out"'
commit "$d"
ok "updates the block and only the block" 'setup "$d" && grep -q "^Apply this to every" "$d/AGENTS.md" && ! grep -q "old text" "$d/AGENTS.md" && grep -q "^Ours" "$d/AGENTS.md" && grep -q "Repositories: mine" "$d/AGENTS.md"'
ok "leaves the domain's own files" '[ "$(cat "$d/notes/n.md" "$d/.agents/skills/own/SKILL.md")" = "$(printf "fact\nown")" ] && grep -qx /mine/ "$d/.gitignore"'
ok "drops a common file the template no longer has" '[ ! -e "$d/.agents/skills/develop/gone.md" ]'
commit "$d"
ok "changes nothing when it is up to date" 'setup "$d" && [ -z "$(git -C "$d" status --porcelain)" ] && [ ! -e "$d/.railguard" ]'

# Railguard, with a case already open
clone="$box/clone"; git init -q -b main "$clone"; echo a >"$clone/a"; commit "$clone" start
git init -q --bare "$d/.work/.git"; w="$d/.work/c/clone"; git -C "$clone" worktree add -q -b fix "$w"
ok "without a terminal, says how to configure Railguard" 'setup "$d" --railguard && grep -q "does not check anything yet" "$box/out" && [ ! -e "$box/asked" ]'
mkdir -p "$d/.railguard/repositories"; echo "scope: repositories" >"$d/.railguard/project.yaml"; echo x >"$d/.railguard/repositories/clone.yaml"
commit "$d"
ok "keeps what is configured and connects the open cases" 'setup "$d" && [ "$(cat "$box/asked")" = "connect $w" ] && [ -z "$(git -C "$d" status --porcelain)" ]'
rm "$box/asked"
ok "takes Railguard out, first of the open cases" 'setup "$d" --no-railguard && [ "$(cat "$box/asked")" = "$(printf "connect --off %s\nremove --all --yes" "$w")" ] && [ ! -e "$d/.railguard" ]'
exit $failed
