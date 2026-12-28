#!/usr/bin/env bash
# Tests setup.sh and the script that opens a worktree, on throwaway repositories, with a stand-in for
# Railguard that records what it is asked. The questions are answered with keys in a real terminal.
set -uo pipefail
root=$(cd "$(dirname "$0")/.." && pwd -P)
box=$(cd "$(mktemp -d)" && pwd -P); trap 'rm -rf "$box"' EXIT
export HOME="$box" GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@x GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@x
export VERSION=0.4.0; failed=0
ok() { if eval "$2"; then echo "ok    $1"; else echo "FAIL  $1"; sed 's/^/      /' "$box/out"; failed=1; fi; }

mkdir "$box/bin"; cat >"$box/bin/railguard" <<'R'
#!/usr/bin/env bash
[ "$1" != --version ] || { echo "$VERSION"; exit; }
if [ "$1" = --cwd ]; then cd "$2" || exit 1; shift 2; fi
case "$*" in *cobol*) echo "Unknown language: cobol"; exit 2 ;; *--plan-only*) exit ;; esac
echo "$*" >>"$HOME/asked"
case "$1" in
  init) mkdir -p .railguard/bin; printf 'scope: repositories\nselections:\n  - ref: verification-profile:go-quality\n' >.railguard/project.yaml; cp "$0" .railguard/bin/railguard ;;
  remove) rm -r .railguard/project.yaml .railguard/bin ;;
  connect) [ ! -e "$HOME/broken" ] || { echo ".work/c/api: NOT connected, a lock."; exit 4; }; echo "${2:-all}: checked on pre-commit." ;;
esac
R
chmod +x "$box/bin/railguard"; export PATH="$box/bin:$PATH"
setup() { rm -f "$box/asked"; "$root/setup.sh" "$@" </dev/null >"$box/out" 2>&1; }
asked() { cat "$box/asked" 2>/dev/null; }
commit() { git -C "$1" add -A && git -C "$1" commit -qm "${2:-change}" >"$box/out" 2>&1; }
# type <keys> <command>: runs it in a terminal and sends one group of keys after each question
type_in() {
  rm -f "$box/asked"
  python3 -I - "$@" >"$box/out" 2>&1 <<'P'
import os, pty, select, sys, time
keys, command = sys.argv[1].split("|"), sys.argv[2:]
pid, terminal = pty.fork()
if pid == 0: os.execvp(command[0], command)
seen, end = b"", time.time() + 30
while time.time() < end:
    if not select.select([terminal], [], [], .1)[0]: continue
    try: data = os.read(terminal, 65536)
    except OSError: break
    if not data: break
    os.write(1, data); seen += data
    question = seen.rfind("◆".encode())
    if keys and question >= 0 and ("No ".encode() in seen[question:] or b"Folder" in seen[question:]):
        os.write(terminal, keys.pop(0).encode().decode("unicode_escape").encode()); seen = b""
if time.time() >= end: os.kill(pid, 9)
sys.exit(os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]))
P
}

# Create
d="$box/it's a domain"
ok "asks for the choice when there is no terminal" '! setup "$d" && [ ! -e "$d" ]'
ok "refuses a folder that is something else" 'mkdir "$box/other" && echo x >"$box/other/a" && ! setup "$box/other" --no-railguard && [ "$(ls -A "$box/other")" = a ]'
ok "refuses an old Railguard, says what to run and writes nothing" '! VERSION=0.3.1 setup "$d" --railguard -- go && grep -q "railguard self-update" "$box/out" && [ ! -e "$d" ]'
ok "refuses to integrate Railguard without saying what to check" '! setup "$d" --railguard && grep -q -- "--railguard -- go" "$box/out" && [ ! -e "$d" ]'
ok "refuses options that Railguard rejects and writes nothing" '! setup "$d" --railguard -- cobol && grep -q "Unknown language" "$box/out" && [ ! -e "$d" ]'
ok "creates a domain without Railguard" 'setup "$d" --no-railguard && [ ! -e "$d/.railguard" ] && [ -f "$d/.claude/skills/develop/SKILL.md" ]'
ok "prints no colors outside a terminal" '! grep -q "$(printf "\033")" "$box/out"'
ok "gives each person a file that Git ignores" '[ -f "$d/AGENTS.personal.md" ] && git -C "$d" check-ignore -q AGENTS.personal.md && grep -q "@AGENTS.personal.md" "$d/AGENTS.md"'
ok "leaves the place of the clones for later when nobody says it" 'grep -qx "Repositories cloned in: not set" "$d/AGENTS.personal.md" && grep -q "not set" "$box/out"'
ok "separates the list of repositories from where each person has them" '[ -f "$d/REPOSITORIES.md" ] && ! git -C "$d" check-ignore -q REPOSITORIES.md && grep -q REPOSITORIES.md "$d/AGENTS.md"'
mkdir -p "$box/my repos/one/.git" "$box/my repos/two/.git" "$box/my repos/group/three/.git"
ok "refuses a place that does not exist and writes nothing" '! setup "$box/n" --clones "$box/nope" --no-railguard && [ ! -e "$box/n" ]'
ok "keeps the format of the list where an update reaches it" 'grep -q "publishes: .*consumes: .*stores: .*calls: .*seen: " "$d/.claude/skills/map-repositories/SKILL.md" && grep -q map-repositories "$d/REPOSITORIES.md"'
ok "saves the place of the clones for this person only" 'setup "$box/n" --clones "$box/my repos" --no-railguard && grep -qx "Repositories cloned in: ~/my repos" "$box/n/AGENTS.personal.md" && grep -q "2 repositories there" "$box/out" && ! grep -rq "my repos" "$box/n/AGENTS.md" "$box/n/REPOSITORIES.md"'

ok "says that without Railguard nothing stops a secret" 'grep -q "nothing stops a commit that adds a secret" "$box/out"'

mkdir -p "$d/cases/private/x"; echo mine >"$d/cases/private/x/README.md"
ok "keeps a private case out of Git" '[ -z "$(git -C "$d" status --porcelain -- cases/private)" ]'

# Update
{ printf '# Pay\n\nOurs.\n\n'; sed 's/^Apply this to every.*/old text/; s/^# Domain.*/# Domain: mine/' "$d/AGENTS.md"; } >"$box/new"; cp "$box/new" "$d/AGENTS.md"
echo /mine/ >>"$d/.gitignore"; echo fact >"$d/notes/n.md"; echo old >"$d/.agents/skills/develop/gone.md"; echo "- in Spanish" >"$d/AGENTS.personal.md"
mkdir -p "$d/.agents/skills/own"; echo own >"$d/.agents/skills/own/SKILL.md"
ok "refuses while common files have uncommitted changes" '! setup "$d" && grep -q "old text" "$d/AGENTS.md" && grep -q AGENTS.md "$box/out"'
commit "$d"
ok "updates the block and only the block" 'setup "$d" && grep -q "^Apply this to every" "$d/AGENTS.md" && ! grep -q "old text" "$d/AGENTS.md" && grep -q "^Ours" "$d/AGENTS.md" && grep -q "^# Domain: mine" "$d/AGENTS.md"'
ok "says which files changed" 'grep -q "~ AGENTS.md" "$box/out" && grep -q -- "- .agents/skills/develop/gone.md" "$box/out"'
ok "leaves the domain's and the person's own files" '[ "$(cat "$d/notes/n.md" "$d/.agents/skills/own/SKILL.md" "$d/AGENTS.personal.md")" = "$(printf "fact\nown\n- in Spanish")" ] && grep -qx /mine/ "$d/.gitignore"'
ok "drops a common file the template no longer has" '[ ! -e "$d/.agents/skills/develop/gone.md" ]'
commit "$d"; echo "| api | Payments | url |" >>"$d/REPOSITORIES.md"
ok "keeps the list of repositories, and adds the place to an older personal file" 'setup "$d" --clones "~/my repos" && grep -q "^| api" "$d/REPOSITORIES.md" && [ "$(cat "$d/AGENTS.personal.md")" = "$(printf "%s\n" "- in Spanish" "" "Repositories cloned in: ~/my repos")" ]'
commit "$d"
ok "moves it, keeping one line" 'setup "$d" --clones "$box" && [ "$(grep -c "^Repositories cloned in:" "$d/AGENTS.personal.md")" = 1 ] && grep -q "^- in Spanish" "$d/AGENTS.personal.md"'
commit "$d"
ok "changes nothing when it is up to date" 'setup "$d" && grep -q "already up to date" "$box/out" && [ -z "$(git -C "$d" status --porcelain)" ] && [ ! -e "$d/.railguard" ]'

echo K=1 >"$d/.agents/skills/develop/.env"; touch "$d/.agents/skills/develop/.DS_Store"
ok "refuses to delete a file that Git ignores in a common skill" '! setup "$d" && grep -q "develop/.env" "$box/out" && ! grep -q DS_Store "$box/out" && [ -f "$d/.agents/skills/develop/.env" ]'
rm "$d/.agents/skills/develop/.env"
for flag in skip-worktree assume-unchanged; do
  git -C "$d" update-index --$flag .agents/skills/develop/SKILL.md; echo mine >>"$d/.agents/skills/develop/SKILL.md"
  ok "refuses to delete a change that Git hides ($flag)" '! setup "$d" && grep -q "develop/SKILL.md" "$box/out" && grep -q "no-$flag" "$box/out" && grep -qx mine "$d/.agents/skills/develop/SKILL.md"'
  git -C "$d" update-index --no-$flag .agents/skills/develop/SKILL.md; git -C "$d" checkout -q -- .agents/skills/develop/SKILL.md
done
printf '!private/\n' >"$d/cases/.gitignore"
ok "refuses while another rule takes a private case out of the ignored" '! setup "$d" && grep -q "cases/.gitignore" "$box/out"'
printf '*\n!*/\n!*.md\n!.gitignore\n' >"$d/cases/.gitignore"; git -C "$d" add cases/.gitignore; git -C "$d" commit -qm rule
ok "also when that rule lets only some of its files through" '! setup "$d" && grep -q "cases/.gitignore" "$box/out"'
git -C "$d" rm -qf cases/.gitignore; git -C "$d" commit -qm "no rule"
git -C "$d" add -f AGENTS.personal.md cases/private; git -C "$d" commit -qm leak
ok "refuses while Git tracks what is personal or private" '! setup "$d" && grep -q "AGENTS.personal.md" "$box/out" && grep -q "cases/private/x/README.md" "$box/out" && grep -q "git rm --cached" "$box/out"'
git -C "$d" rm -rq --cached AGENTS.personal.md cases/private; git -C "$d" commit -qm unleak
ok "and goes on once they are out" 'setup "$d" && [ -f "$d/AGENTS.personal.md" ] && [ -f "$d/cases/private/x/README.md" ]'

# Railguard
ok "passes the options on and configures without asking" 'setup "$d" --railguard -- go --harness codex && [ "$(asked)" = "$(printf "init --repositories go --harness codex --yes\nconnect")" ] && grep -q "verification-profile:go-quality" "$box/out"'
mkdir "$d/.railguard/repositories"; echo x >"$d/.railguard/repositories/clone.yaml"; commit "$d"
ok "keeps what is configured and connects the open cases" 'setup "$d" && [ "$(asked)" = connect ] && [ -z "$(git -C "$d" status --porcelain)" ]'
touch "$box/broken"
ok "fails when an open case is left without checks, and says which" '! setup "$d" && grep -q "api: NOT connected" "$box/out" && grep -q "railguard connect" "$box/out"'
rm "$box/broken"

# The code of a case
clone="$box/clone"; git init -q --bare -b main "$box/remote"; git init -q -b main "$clone"; echo a >"$clone/a"; commit "$clone" start
git -C "$clone" remote add origin "$box/remote"; git -C "$clone" push -q origin main main:theirs; rm "$box/asked"
open() { "$d/.claude/skills/develop/scripts/open.sh" "$@" >"$box/out" 2>&1; }
ok "opens a new branch in .work and connects it" 'open c "$clone" fix && [ "$(git -C "$d/.work/c/clone" branch --show-current)" = fix ] && [ "$(asked)" = "connect $d/.work/c/clone" ]'
ok "protects the domain from a Git command between worktrees" '! git -C "$d/.work/c" status >/dev/null 2>&1'
ok "refuses to open it twice" '! open c "$clone" other'
git -C "$clone" worktree remove "$d/.work/c/clone"
# What Git ignores in the clone does not come with a worktree
printf '.env\n.env.*\nnode_modules/\n' >"$clone/.gitignore"; mkdir -p "$clone/api" "$clone/node_modules/x"; echo b >"$clone/api/b"; commit "$clone" ignore; git -C "$clone" push -q origin main
echo K=hunter2 >"$clone/.env"; echo L=1 >"$clone/api/.env.local"; echo M=1 >"$clone/node_modules/x/.env"
ok "links the clone's .env files, without showing them" 'open v "$clone" env && [ "$(readlink "$d/.work/v/clone/.env")" = "$clone/.env" ] && [ -L "$d/.work/v/clone/api/.env.local" ] && [ ! -e "$d/.work/v/clone/node_modules" ] && [ -z "$(git -C "$d/.work/v/clone" status --porcelain)" ] && ! grep -q hunter2 "$box/out"'
ok "and closing the worktree leaves them in the clone" 'git -C "$clone" worktree remove "$d/.work/v/clone" && grep -q hunter2 "$clone/.env" && [ -f "$clone/api/.env.local" ]'
ok "does not link one that the branch would commit" 'open w "$clone" theirs && [ ! -L "$d/.work/w/clone/.env" ]'
ok "continues a branch of the clone, and one of the remote" 'git -C "$clone" worktree remove "$d/.work/w/clone" && open c "$clone" fix && open e "$clone" theirs && [ "$(git -C "$d/.work/e/clone" rev-parse --abbrev-ref "theirs@{upstream}")" = origin/theirs ]'
# A clone keeps the default branch it was made with, also after a fetch
git -C "$box/remote" branch develop main; git -C "$clone" remote set-head origin theirs 2>/dev/null
ok "starts a new branch where the remote's default branch is now" 'open h "$clone" new && [ "$(git -C "$d/.work/h/clone" rev-parse HEAD)" = "$(git -C "$box/remote" rev-parse main)" ]'
git -C "$clone" switch -qc poc; echo p >"$clone/p"; commit "$clone" poc; git -C "$clone" push -q origin poc; git -C "$clone" switch -q main
echo "- **clone**: Pays. | publishes: - | ref: poc | from: x | seen: 0" >>"$d/REPOSITORIES.md"
ok "or at the branch that its line names" 'open i "$clone" newer && [ -f "$d/.work/i/clone/p" ]'
git -C "$box/remote" branch -q later poc; git -C "$clone" fetch -q; git -C "$box/remote" branch -qD later poc
ok "refuses a branch that the remote no longer has" '! open j "$clone" late && grep -q poc "$box/out" && [ ! -e "$d/.work/j/clone" ]'
sed -i.bak 's/ref: poc/ref: theirs/' "$d/REPOSITORIES.md"
ok "and does not continue one that only the clone remembers" 'open j "$clone" later && [ ! -e "$d/.work/j/clone/p" ]'
one="$box/one"; git clone -q --single-branch "$box/remote" "$one"
ok "continues a branch that a clone of a single one does not fetch" 'open "a case" "$one" theirs && [ "$(git -C "$d/.work/a case/one" rev-parse HEAD)" = "$(git -C "$box/remote" rev-parse theirs)" ] && [ "$(git -C "$one" config branch.theirs.merge)" = refs/heads/theirs ]'
close=$(sed -n '/^W=/,/^```/p' "$d/.agents/skills/develop/SKILL.md" | grep "^git -C" | grep -v "ls-files\|clone")
ok "the steps to close work with spaces in the path" '[ -n "$close" ] && (cd "$d" && W=".work/a case/one" && eval "$close")'
close=$(sed -n '/project.yaml .*--off/,/^```/p' "$d/.agents/skills/develop/SKILL.md" | grep -v '^```' | sed "s#<clone>#$one#; s#<case>#a case#")
echo x >"$d/.work/a case/one/unsaved"; (cd "$d" && W=".work/a case/one" && eval "$close") >"$box/out" 2>&1
ok "a close that Git refuses leaves the commits checked" '[ -f "$d/.work/a case/one/unsaved" ] && [ "$(asked | tail -1)" = "connect .work/a case/one" ]'
rm "$d/.work/a case/one/unsaved"; (cd "$d" && W=".work/a case/one" && eval "$close") >"$box/out" 2>&1
ok "and one that it accepts removes the worktree" '[ ! -e "$d/.work/a case" ] && [ "$(asked | tail -1)" = "connect --off .work/a case/one" ]'
git clone -q -b theirs "$box/remote" "$box/hers"; echo h >"$box/hers/h"; commit "$box/hers" hers; git -C "$box/hers" push -q origin theirs
ok "says that a branch lacks what another person pushed, and leaves it as it is" 'open k "$one" theirs && grep -q "1 commit.*lacks" "$box/out" && [ ! -e "$d/.work/k/one/h" ] && git -C "$d/.work/k/one" merge -q --ff-only origin/theirs && [ -e "$d/.work/k/one/h" ]'
git -C "$one" worktree remove "$d/.work/k/one"
ok "and nothing when it lacks nothing" 'open k "$one" theirs && ! grep -q lacks "$box/out"'
git -C "$one" worktree remove "$d/.work/k/one"; git -C "$one" remote set-url origin "$box/away"
ok "opens it without the remote, and says that it could not ask" 'open k "$one" theirs && grep -q "could not ask" "$box/out"'
ok "refuses a case outside its folder" '! open ../x "$clone" b && ! open a/b "$clone" b'

# The list against the code
reference() { "$d/.claude/skills/map-repositories/scripts/reference.sh" "$@"; }
refresh() { "$d/.claude/skills/map-repositories/scripts/refresh.sh" "$@" >"$box/out" 2>&1; }
m="$box/map"; mkdir "$m"
for name in same moved renamed other lost gone; do
  git init -q --bare -b main "$box/up-$name"; git clone -q "$box/up-$name" "$m/$name" 2>/dev/null
  echo 1 >"$m/$name/f"; commit "$m/$name"; git -C "$m/$name" push -q origin HEAD:main HEAD:old; git -C "$m/$name" remote set-head origin main
done
list() { for name in same moved renamed lost gone absent; do echo "- **$name**: x | from: x | seen: $(git -C "$m/$name" rev-parse --short origin/main 2>/dev/null || echo 0)"; done; }
echo "- in Spanish" >"$d/AGENTS.personal.md"
ok "asks for the place of the clones when it is not set" '! refresh && grep -q "AGENTS.personal.md" "$box/out"'
echo "Repositories cloned in: ~/map" >>"$d/AGENTS.personal.md"; list >"$d/REPOSITORIES.md"
for name in moved renamed; do git clone -q "$box/up-$name" "$box/w-$name"; echo 2 >"$box/w-$name/f"; commit "$box/w-$name"; git -C "$box/w-$name" push -q origin main; done
git -C "$m/renamed" remote set-head origin old; git -C "$m/same" remote set-head origin old; rm -rf "$box/up-lost"
sed -i.bak "s/\(\*\*gone.*seen: \).*/\1abcdef0/" "$d/REPOSITORIES.md"
before=$(git -C "$m/moved" rev-parse HEAD)
ok "says which lines are older than the code" 'refresh && grep -qE "^changed +moved: from " "$box/out" && grep -qE "^changed +renamed: from " "$box/out" && grep -qE "^changed +gone:" "$box/out"'
ok "and which repositories have no line, no clone or no answer" 'grep -qE "^not listed +other" "$box/out" && grep -qE "^no clone +absent" "$box/out" && grep -qE "^not fetched +lost:" "$box/out" && ! grep -q same "$box/out" && grep -q "^1 of 7 " "$box/out"'
ok "looks only at the ones it is given, and changes no branch" 'refresh same && ! grep -q moved "$box/out" && [ "$(git -C "$m/moved" rev-parse HEAD)" = "$before" ] && [ "$(git -C "$m/renamed" show "$(reference "$m/renamed"):f")" = 2 ]'
ok "says what it looked at" 'refresh && grep -q "clones directly in ~/map" "$box/out"'
git clone -q "$box/up-moved" "$box/w-back"; git -C "$box/w-back" revert --no-edit HEAD >/dev/null; git -C "$box/w-back" push -q origin main
ok "does not call current a line of before a change that was undone" 'refresh moved && grep -qE "^changed +moved:" "$box/out"'
git -C "$m/moved" config diff.orderFile /nope
ok "does not take an error of Git for a line that is up to date" 'refresh && grep -qE "^changed +moved:" "$box/out"'
git clone -q --single-branch "$box/up-same" "$m/narrow"; s=$(git -C "$m/narrow" rev-parse HEAD); echo "- **narrow**: x |ref : old | seen: $s" >>"$d/REPOSITORIES.md"
ok "reads the branch that a line names, also in a clone that does not fetch it" 'refresh narrow && ! grep -q "narrow" "$box/out"'
git clone -q "$box/up-same" "$box/w-same"; git -C "$box/w-same" switch -q old; echo 9 >"$box/w-same/f"; commit "$box/w-same"; git -C "$box/w-same" push -q origin old
ok "and notices when that branch moves" 'refresh narrow && grep -qE "^changed +narrow:" "$box/out"'
git -C "$box/up-same" branch -qD old
ok "and when it is gone" 'refresh narrow && grep -qE "^not fetched +narrow:.*old" "$box/out" && ! reference "$m/narrow" 2>/dev/null'
git -C "$box/w-same" push -q origin old; new=$(git -C "$box/w-same" rev-parse HEAD); cp "$d/REPOSITORIES.md" "$box/list"
for line in "* **narrow**: x | ref: old | seen: 0" "**narrow**: x | Ref: \`old\` | seen: 0" "+ narrow: x | REF: old | seen: 0"; do
  echo "$line" >"$d/REPOSITORIES.md"
  ok "reads the branch however the line is written: ${line%%:*}" '[ "$(reference "$m/narrow")" = "$new" ]'
done
for line in "- **narrow**: x | ref: old | ref: main | seen: 0" "$(printf -- "- **narrow**: x\n  | ref: old | seen: 0")"; do
  echo "$line" >"$d/REPOSITORIES.md"
  ok "refuses a line that it cannot tell how to read" '! reference "$m/narrow" >"$box/out" 2>&1'
done
{ sed 's/ref : old/ref: main/' "$box/list"; echo "- **main-of-same**: x | seen: 0"; } >"$d/REPOSITORIES.md"; git clone -q "$box/up-same" "$m/main-of-same"
other=$(git -C "$box/up-same" rev-parse main); ln -s "$m/main-of-same" "$box/old-of-same"; mkdir "$box/two"; ln -s "$m/main-of-same" "$box/two/narrow"; sed -i.bak 's/ref: main/ref: old/' "$d/REPOSITORIES.md"
for i in 1 2 3 4 5 6 7 8 9 10; do
  { [ "$(reference "$box/two/narrow")" = "$new" ] || echo wrong; } & { [ "$(reference "$m/main-of-same")" = "$other" ] || echo wrong; } &
done >"$box/out" 2>&1; wait
ok "gives each of two readers of one clone its own branch" '[ ! -s "$box/out" ]'
rm -rf "$m/main-of-same"; cp "$box/list" "$d/REPOSITORIES.md"
echo "- **same**: again | ref: main | seen: 0" >>"$d/REPOSITORIES.md"; echo "| bare | seen: 0" >>"$d/REPOSITORIES.md"
ok "takes neither of two lines for a repository, nor one it cannot read" 'refresh && grep -qE "^bad line +same: 2 lines" "$box/out" && grep -qE "^bad line +[|] bare" "$box/out" && ! reference "$m/same" 2>/dev/null'
ok "nor the default branch of one that may have that line" '! reference "$m/other" 2>/dev/null && refresh && ! grep -q "main-of-same" "$box/out"'
sed -i.bak '/bare/d' "$d/REPOSITORIES.md"; mkdir "$m/group"; git clone -q "$box/up-other" "$m/group/deep"; git clone -q "$box/up-other" "$box/elsewhere"; ln -s "$box/elsewhere" "$m/linked"
ok "names the clones it did not look at, and follows a link to one" 'refresh && grep -qE "^not looked at +group/deep" "$box/out" && grep -qE "^not listed +linked" "$box/out"'

ok "takes Railguard out" 'setup "$d" --no-railguard && [ "$(asked)" = "remove --all --yes" ] && [ ! -e "$d/.railguard" ]'

# In a terminal
ok "a plain Enter leaves Railguard out" 'type_in "\r|\r" "$root/setup.sh" "$box/t1" && [ ! -e "$box/t1/.railguard" ] && [ -z "$(asked)" ]'
ok "an arrow and Enter opens Railguard's own questions" 'type_in "\r|\x1b[D\r" "$root/setup.sh" "$box/t2" && [ "$(asked)" = "$(printf "init --repositories\nconnect")" ]'
ok "asks for the folder" 'type_in "~/t3\r|\r|n\r" "$root/setup.sh" && [ -f "$box/t3/AGENTS.md" ]'
ok "asks where the clones are, and again when it is not a folder" 'type_in "nope\r|~/my repos\r|n\r" "$root/setup.sh" "$box/t4" && grep -qx "Repositories cloned in: ~/my repos" "$box/t4/AGENTS.personal.md"'
ok "does not ask again what it knows" 'commit "$box/t4" && type_in "\r" "$root/setup.sh" "$box/t4" && ! grep -q "have its repositories cloned" "$box/out"'
rm -rf "$box/published"; git init -q "$box/published"; (cd "$root" && git ls-files -co --exclude-standard -z | xargs -0 tar -cf - ) | tar -xf - -C "$box/published"; commit "$box/published"
export KNOWLEDGE_OS_REPO="file://$box/published" SCRIPT="$root/setup.sh"
ok "installs from the published script, without a clone" '(cd "$box" && cat "$SCRIPT" | bash -s -- "$box/p1" --no-railguard) >"$box/out" 2>&1 && [ -f "$box/p1/cases/_template.md" ]'
ok "and still asks in a terminal" 'type_in "\r|y\r" bash -c "cat \"\$SCRIPT\" | bash -s -- ~/p2" && [ "$(asked)" = "$(printf "init --repositories\nconnect")" ]'
ok "a script cut short does nothing" 'head -c 9000 "$SCRIPT" | bash -s -- "$box/p3" --no-railguard >"$box/out" 2>&1; [ ! -e "$box/p3" ]'
exit $failed
