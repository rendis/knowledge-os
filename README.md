# knowledge-os

A template for a folder where AI agents work with what a team knows about its systems and the code does not say: what production does, what was decided and why, the traps, the procedures and the flows between systems.

It is plain text and Git, with a script that creates and updates the folders.

```text
<domain>/
├── AGENTS.md              the framework's rules, then the ones of the domain
├── AGENTS.personal.md     how you like to work and where your clones are: only yours, ignored by Git
├── REPOSITORIES.md        the repositories of the domain and how they connect, the same for everyone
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

1. Fill in what is between `<` and `>`: the domain and its live sources in `AGENTS.md`, and its repositories in `REPOSITORIES.md`. Ask your agent to fill in that list from your clones: it reads them once, so that later it knows which ones to open.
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
| Which repositories the domain has, and what each does, publishes, consumes, stores and calls | `REPOSITORIES.md`: shared, one line each, and searched instead of read whole. The code decides when they disagree |
| In which folder you have them cloned | `AGENTS.personal.md`: each person has their own. The agent looks only there |
| How you, and only you, like to work | `AGENTS.personal.md`. Tell the agent "from now on…" and it offers to save it |
| A password, a token or a key | Nowhere here: see [Secrets](#secrets) |
| A fact, such as the unit of an amount | `notes/` |
| The team's rules for branches and pull requests | A note in `notes/`, named under the live sources of `AGENTS.md` so that every session knows it exists |
| How the team works in one repository, or a specification its code does not make clear | A file in `notes/`, named in that repository's line of `REPOSITORIES.md` |

Do not add a `CLAUDE.md`: Claude Code reads `AGENTS.md` by itself (2.1.277 or later), but not when there is a `CLAUDE.md`.

## Secrets

**Their values never go in this folder.** Keep them in the macOS keychain, a password manager, `~/.pgpass` or the platform's own secret manager, and write in a note only the command that reads them:

```bash
security add-generic-password -a "$USER" -s payments/API_KEY -w   # you store it: it asks for the value
security find-generic-password -s payments/API_KEY -w | sed 's/^/ApiKey: /' | curl -H @- <url>   # the agent uses it unseen
```

- **The variables of a repository** stay in the `.env` of your clone. `develop` links it in each worktree instead of copying it, so closing a case neither loses nor duplicates it.
- **A commit that adds a secret is stopped** when you integrate [Railguard](#check-the-code-with-railguard), in this folder and in `.work/`. It brings its own scanner, which reads the change on your machine and sends nothing. Without Railguard there is only the rule.
- **A false alarm** is accepted with the fingerprint that the report gives, on a line of `.betterleaksignore`, committed first.
- **It is a net, not a proof.** It recognizes the shape of a secret, so a password written in a sentence can pass. If one was committed, change it: deleting the line leaves it in the history.

## Check the code with Railguard

Instructions guide the agent; they do not guarantee anything. With [Railguard](https://github.com/rendis/agent-railguard) integrated, each commit and push from `.work/` runs deterministic checks, and one that fails stops it.

1. Say yes to the question of `setup.sh`, or use `--railguard`. If Railguard is missing, it offers to install it.
2. Choose the languages of your repositories, and then the checks, skills and agents. Where they go is already decided.
3. Commit `.railguard` with the rest of the domain. Whoever clones it runs `setup.sh` there once, because Git does not share hooks.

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
| "Who consumes this topic?" | It searches `REPOSITORIES.md`, opens only the repositories it names and confirms in their code |
| "Investigate ABC-123" | It opens a case, looks for similar ones and records each finding with its evidence |
| "Resume ABC-123" | It continues from the case's summary, also in another session or with another agent |
| "Fix it" | It opens the repository's worktree in `.work/`, under that repository's own rules |
| "Close the case" | It checks the summary, moves what others will need to `notes/` and closes the worktrees without losing work |

## Extend it

- **A skill of the domain**, such as reading the logs of its platform: add it in `.agents/skills/<name>/` and link it with `ln -s ../../.agents/skills/<name> .claude/skills/<name>`. It is worth adding when it teaches something the model cannot know.
- **An MCP server:** configure it in your agent and name it under the live sources of `AGENTS.md`.
- **A rule:** `AGENTS.md` is read in every session, so keep your part short. What is needed only sometimes belongs in a skill or a note.

Before you share a domain that existed before that check, scan its whole history: `betterleaks git . --redact`.

## The `kos` command

Up to `v0.22.50` this repository shipped a program. It was removed because, in blind comparisons on real cases, a folder like this one was as accurate and used fewer tokens. The last version is in the tag [`v0.22.50`](https://github.com/rendis/knowledge-os/tree/v0.22.50).

## License

[Apache 2.0](LICENSE)
