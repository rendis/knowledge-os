# knowledge-os

A template for a folder where AI agents work with what a team knows about its systems and the code does not say: what production does, what was decided and why, the traps, the procedures and the flows between systems.

It is plain text and Git, with a script that creates and updates the folders.

```text
<domain>/
├── AGENTS.md              how the agent works here, and where the sources are
├── notes/                 what is known: facts with their date and source
├── cases/                 one folder per investigation, from cases/_template.md
├── .agents/skills/        develop, inspect-database and the domain's own
├── .claude/skills/        links to those skills, for Claude Code
├── .railguard/            the rules for the code, if you integrate Railguard
└── .work/                 code of open cases, ignored by this repository
```

Keep one folder per domain. Domains that do not share systems should not share a folder: each stays small and specialized.

## Create a domain

```bash
git clone https://github.com/rendis/knowledge-os
./knowledge-os/setup.sh ~/domains/payments
```

It asks whether to integrate [Railguard](#check-the-code-with-railguard). Then, in the new folder:

1. In `AGENTS.md`, replace what is between `<` and `>`: the domain, its repositories and where they are cloned, and its live sources.
2. Commit, and open Claude Code, Codex or another agent that reads `AGENTS.md` there.

Do not add a `CLAUDE.md`: Claude Code reads `AGENTS.md` by itself (2.1.277 or later), but not when there is a `CLAUDE.md`.

## Update a domain

```bash
git -C knowledge-os pull
./knowledge-os/setup.sh ~/domains/payments
```

It replaces only the common files: the marked block of `AGENTS.md`, `cases/_template.md` and the skills `develop` and `inspect-database`. Write what is yours outside them, for example below the block or in a skill of the domain. It stops if a common file has changes you have not committed, and commits nothing: review the update with `git diff`.

## Check the code with Railguard

Instructions guide the agent; they do not guarantee anything. With [Railguard](https://github.com/rendis/agent-railguard) integrated, each commit and push from `.work/` runs deterministic checks, and one that fails stops it.

1. Say yes to the question of `setup.sh`, or use `--railguard`. It opens Railguard's wizard.
2. Choose **Configure the repositories below this folder**, the languages they use, and then the checks, skills and agents.
3. Commit `.railguard` with the rest of the domain.

From then on the agent connects each worktree it opens. To change what is checked, run `railguard` in the domain. `--no-railguard` takes it out. Open cases follow both.

- **What it checks:** only the repository of the commit, only its change, and only the languages it has. Older failures elsewhere in the repository do not block.
- **Where the rules are:** in `.railguard/project.yaml` of the domain. `.railguard/repositories/<repository folder>.yaml` replaces them for one repository. Nothing is written to the repositories or to your clones' hooks.
- **A repository with its own Railguard** uses its own rules.
- **It blocks every commit in `.work/`** while those rules have changes that are not committed or, when the domain has a remote, are not in its main branch.
- **It needs** Railguard 0.4.0 and Git 2.54, or later. `railguard update` in the domain updates it.

## Use it

| Say | What happens |
|---|---|
| "Why did yesterday's load fail?" | It answers from the notes, the cases, the code and the live sources, and says what is demonstrated and what is inferred |
| "Investigate ABC-123" | It opens a case, looks for similar ones and records each finding with its evidence |
| "Resume ABC-123" | It continues from the case's summary, also in another session or with another agent |
| "Fix it" | It opens the repository's worktree in `.work/`, under that repository's own rules |
| "Close the case" | It checks the summary, moves what others will need to `notes/` and closes the worktrees without losing work |

## Extend it

- **A skill of the domain**, such as reading the logs of its platform: add it in `.agents/skills/<name>/` and link it with `ln -s ../../.agents/skills/<name> .claude/skills/<name>`. It is worth adding when it teaches something the model cannot know.
- **An MCP server:** configure it in your agent and name it under the live sources of `AGENTS.md`.
- **A rule:** `AGENTS.md` is read in every session, so keep it under 800 words. What is needed only sometimes belongs in a skill or a note.

Before sharing a domain, scan it for credentials with a tool such as [gitleaks](https://github.com/gitleaks/gitleaks).

## The `kos` command

Up to `v0.22.50` this repository shipped a program. It was removed because, in blind comparisons on real cases, a folder like this one was as accurate and used fewer tokens. The last version is in the tag [`v0.22.50`](https://github.com/rendis/knowledge-os/tree/v0.22.50).

## License

[Apache 2.0](LICENSE)
