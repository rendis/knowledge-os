# Migrate from the `kos` command

Up to `v0.22.50` this repository shipped a program, and its vaults had `20-Repos/`, `investigations/` and `90-Meta/`. Now a domain is a folder of plain text, with nothing to install. `setup.sh` does not convert an old vault: it refuses to write in one. An agent does it, with one of these prompts:

| You have | Use |
|---|---|
| An old vault that nobody migrated | [Migrate the vault](#migrate-the-vault) |
| A copy of a vault that your team already migrated | [Update your copy](#update-your-copy) |

Replace what is between `<` and `>`. The agent answers in your language, and keeps the notes in theirs.

## Migrate the vault

One person does it, once for the team. Before you start, ask everyone to share the cases and branches they have pending. The new domain is created next to the old vault, which is only read.

```text
Migrate a vault of the previous KOS (the `kos` program, with `20-Repos/`, `investigations/` and `90-Meta/`) to the new KOS, which is a folder of plain text with Git: https://github.com/rendis/knowledge-os

Old vault: <path>
My clones of the repositories: <path>

Rules:
- Do not change or delete anything in the old vault: only read it. If it is behind its `main`, tell me before you start.
- Do not commit, push or open a pull request until I ask.
- If something of the team does not fit these steps, do not drop it: tell me.
- Do not make anything up: mark what you cannot confirm, and tell me.
- Keep the language of the notes.

1. Read the README of KOS. Create the new domain next to the old one, in `<old vault>-new`:
   curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- <old vault>-new --clones <my clones> --no-railguard
   Then read the whole `AGENTS.md` it created: those are the rules of the new format.
2. Move the content:
   - `instance.yaml` and what is the team's own in `AGENTS.md` and `90-Meta/` → the parts `Domain`, `Sources` and `Rules` of `AGENTS.md`. Leave out what came with the program.
   - `20-Repos/` → one line per repository in `REPOSITORIES.md`, with the skill `map-repositories`, confirmed in the code and not copied from the note. What the code does not say (production, decisions, traps) goes to `notes/`, linked in that line.
   - `25-Topics/` → the connections, in the line of each repository. To `notes/`, only what the code does not say.
   - `10-Sistemas/`, `15-Arquitectura/`, `30-Flujos/`, `40-Integraciones/`, `50-Glosario/`, `60-Operacion/` and `70-Aprendizajes/` → `notes/`, without losing dates, sources or links.
   - `investigations/<case>/` → `cases/<case>/`, with the same name: `investigation.md` becomes `README.md`, with `Status`, `Goal` and `Summary` at the top. Keep every record with its number, date, source and certainty, and copy `artifacts/` and `handoffs/` as they are.
   - `.investigations/<case>/` and `.investigations-private/<case>/` → `cases/private/<case>/`. They are private: none may end in a file that Git tracks.
   - `AGENTS.personal.md` → my new one, keeping its line about the clones.
   - The team's own skills in `.agents/skills/` → the same folder, with their link in `.claude/skills/`. Leave out the ones that came with `kos`: to tell them apart, compare with the tag of its version (`VERSION` says it) in the KOS repository.
   - A secret `kos-secret:X/Y` → the note gives the command that reads it from the keychain. Ask me to store it again; never show or write its value.
   - `.operations/` and the worktrees of the previous handoff (with a `.handoff/` folder) stay where they are: only list them.
   - Remove every instruction that needs the `kos` command.
3. Check it and show me the result:
   - Each note, case, record and attachment of the old vault has its place in the new one, or is in a list of what you left out and why.
   - No link is broken, and `git status` shows nothing private and no secret.
   - A subagent without context answers well, only from the new domain, three questions whose answer is in the old one.
4. Tell me what is left for me. If I ask you to publish it, use a new branch of the vault's repository that replaces the previous content, never `main` directly.
```

To check the code with [Railguard](../README.md#check-the-code-with-railguard), run `setup.sh` again on the new domain with `--railguard`.

## Update your copy

Each person does it once, after the migration is in `main` and they have pulled it.

```text
This vault moved to the new KOS: it no longer uses the `kos` program, it is a folder of plain text with Git. Bring my local copy up to date.

My clones of the repositories are in: <path>

Rules: delete nothing of mine, do not commit or push, and do not show secrets.

1. Check that I am on `main`, with the change already pulled. If I have uncommitted changes or commits that I did not push, stop and tell me.
2. Read `AGENTS.md` and `README.md`. In `AGENTS.personal.md`, which is only mine, keep what I have, remove what needs `kos` and add the line `Repositories cloned in: <path>`.
3. If there is a `.railguard/`, connect its checks on this computer:
   curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- . --clones <path> --railguard
   It needs Railguard 0.4.0 and Git 2.54, or later: if one is missing, tell me which command installs it and wait for my answer. If it changes a file that Git tracks, do not commit it: tell me.
4. Copy my unshared cases from `.investigations/<case>/` to `cases/private/<case>/`: `investigation.md` becomes `README.md` with `Status`, `Goal` and `Summary` at the top, as in `cases/_template.md`, with all its records and attachments. What is in `.investigations-private/<case>/` goes to that same folder. Keep the name of the folder and the numbers of the records, and leave the originals where they are. `.operations/` does not move.
5. If I have open work with the previous handoff (worktrees with a `.handoff/` folder), do not move it: list each one with its branch and what is not pushed. I finish it there; new work is opened in `.work/`.
6. Check that no private case appears in `git status` and that no record or attachment is missing, and tell me what is left for me.
```
