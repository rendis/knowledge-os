# knowledge-os

A template for a folder where AI agents work with what a team knows about its systems and the code does not say: what production does, what was decided and why, the traps, the procedures and the flows between systems.

It is plain text and Git, with a script that creates and updates the folders.

```text
<domain>/
├── AGENTS.md              the framework's rules, then the ones of the domain
├── AGENTS.personal.md     how you like to work and where your clones are: only yours, ignored by Git
├── REPOSITORIES.md        the repositories of the domain, the same for everyone
├── notes/                 what is known: facts with their date and source
├── cases/                 one folder per investigation, from cases/_template.md
├── .agents/skills/        develop, inspect-database and the domain's own
├── .claude/skills/        links to those skills, for Claude Code
├── .railguard/            the rules for the code, if you integrate Railguard
└── .work/                 code of open cases, ignored by this repository
```

Keep one folder per domain. Domains that do not share systems should not share a folder: each stays small and specialized.

## Create or update a domain

The same command does both:

```bash
curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- ~/domains/payments
```

It asks in which folder you keep your clones and whether to check the code with [Railguard](#check-the-code-with-railguard), and says what it created and what is left:

1. Fill in what is between `<` and `>`: the domain and its live sources in `AGENTS.md`, and its repositories in `REPOSITORIES.md`. Your agent can write that list from your clones.
2. Commit, and open Claude Code, Codex or another agent that reads `AGENTS.md` there.

**An update** replaces only the common files: the framework block of `AGENTS.md`, `cases/_template.md` and the skills `develop` and `inspect-database`. It stops if one of them has changes you have not committed, and commits nothing: review it with `git diff`.

**An agent, or a script,** answers with options instead of keys. After `--` go the ones of `railguard init --repositories`:

```bash
setup.sh ~/domains/payments --no-railguard
setup.sh ~/domains/payments --clones ~/repos --railguard -- go typescript --harness claude-code codex
```

Here `setup.sh` stands for a clone of this repository, or for `curl … | bash -s --`. An option that Railguard rejects stops it before anything is written.

## Where each thing goes

| What | Where |
|---|---|
| The framework's rules | The marked block of `AGENTS.md`. Do not edit it: an update replaces it |
| The live sources and rules that every session needs | The rest of `AGENTS.md` |
| Which repositories the domain has, what each is for and its URL | `REPOSITORIES.md`: shared, and read only when it is needed |
| In which folder you have them cloned | `AGENTS.personal.md`: each person has their own. The agent looks only there |
| How you, and only you, like to work | `AGENTS.personal.md`. Tell the agent "from now on…" and it offers to save it |
| A fact, such as the unit of an amount | `notes/` |

Do not add a `CLAUDE.md`: Claude Code reads `AGENTS.md` by itself (2.1.277 or later), but not when there is a `CLAUDE.md`.

## Check the code with Railguard

Instructions guide the agent; they do not guarantee anything. With [Railguard](https://github.com/rendis/agent-railguard) integrated, each commit and push from `.work/` runs deterministic checks, and one that fails stops it.

1. Say yes to the question of `setup.sh`, or use `--railguard`. If Railguard is missing, it offers to install it.
2. Choose the languages of your repositories, and then the checks, skills and agents. Where they go is already decided.
3. Commit `.railguard` with the rest of the domain.

You connect nothing by hand: the cases already open are connected then, and the `develop` skill connects each worktree it opens. To change what is checked, run `railguard` in the domain. `--no-railguard` takes it out.

- **What it checks:** only the repository of the commit, only its change, and only the languages it has. A push also runs the slower checks you selected, such as coverage. Older failures elsewhere in the repository do not block.
- **Where the rules are:** in `.railguard/project.yaml` of the domain. `.railguard/repositories/<repository folder>.yaml` changes for one repository only what it names, such as its coverage, and inherits the rest. Nothing is written to the repositories or to your clones' hooks.
- **A repository with its own Railguard** uses its own rules, coverage included. Nothing has to be repeated here.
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
- **A rule:** `AGENTS.md` is read in every session, so keep your part short. What is needed only sometimes belongs in a skill or a note.

Before sharing a domain, scan it for credentials with a tool such as [gitleaks](https://github.com/gitleaks/gitleaks).

## The `kos` command

Up to `v0.22.50` this repository shipped a program. It was removed because, in blind comparisons on real cases, a folder like this one was as accurate and used fewer tokens. The last version is in the tag [`v0.22.50`](https://github.com/rendis/knowledge-os/tree/v0.22.50).

## License

[Apache 2.0](LICENSE)
