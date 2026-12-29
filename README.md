# [![knowledge-os — Ask your agent. Keep what it learns.](docs/assets/knowledge-os.webp)](https://rendis.github.io/knowledge-os/)

A plain-text folder where your agents work with what your team knows and the code does not
say: what production does, what was decided and why, the traps, the procedures and how your
systems connect.

Any agent that reads `AGENTS.md` can use it, such as Claude Code or Codex. There is no program
to install and no commands to learn: you ask in your own words.

**[Get started](#get-started)** · [Take the tour](https://rendis.github.io/knowledge-os/#workflow) · [Guía en español](https://rendis.github.io/knowledge-os/?lang=es) · [Documentation](#documentation) · [Apache 2.0](LICENSE)

## Why not just the agent?

An agent already reads code and investigates very well. What it cannot know is what your team learned and never put in the code. The folder keeps that, and nothing else.

> [!TIP]
> **If you work in one repository and its code says it all, you do not need it.**

| | The agent alone | With the folder |
|---|---|---|
| **What production does, what was decided and why** | Does not know: the code does not say it | Reads it, with its date and source |
| **What an investigation finds** | Is lost when the session ends | Stays for you and for your team |
| **Which systems connect** | Searches every repository, each time | Finds it in a list and opens only those |
| **How the code works** | Reads the code | Reads the code too: here it adds nothing |

In ten questions that the code does not answer, the agent alone gave 6 correct facts out of 72, and 69 with the folder. It is a small test, in one real domain, graded blind.

## From a question to a fix

> Some refunds are paid twice.

Is it the queue, the code or the data? The agent starts from what the team already knows,
proves each step and leaves the answer for whoever comes next.

[![Follow the boat from creating the folder through the map, a question, an investigation, the fix and what is kept](docs/assets/workflow.svg)](https://rendis.github.io/knowledge-os/#workflow)

| Stop | What happens in the payments domain |
| --- | --- |
| [01 Create](https://rendis.github.io/knowledge-os/#workflow) | One command creates the folder: rules, notes, cases and skills. |
| [02 Map](https://rendis.github.io/knowledge-os/#map) | The agent reads your clones and writes one line per repository. |
| [03 Ask](https://rendis.github.io/knowledge-os/#ask) | "Who consumes `refund-created`?" **One consumer**, confirmed in today's code. |
| [04 Investigate](https://rendis.github.io/knowledge-os/#investigate) | "Investigate ABC-123". 14 refunds have two rows: **demonstrated**, with its evidence. |
| [05 Fix](https://rendis.github.io/knowledge-os/#fix) | "Fix it". The code opens on its own branch, and your clones are not touched. |
| [06 Keep](https://rendis.github.io/knowledge-os/#keep) | "Close the case". What others will need moves to a note, with its date and source. |

Tomorrow, you or someone else can say "resume ABC-123", with any agent. This is what they find:

```text
# ABC-123: some refunds are paid twice

Status: open
Summary: the worker pays again when a message is redelivered. Next: make the payment idempotent.

- E-001 (2026-01-31, payouts): 14 refunds have two rows with the same refund_id.
- F-001 [demonstrated] refunds-worker inserts without checking the refund_id. Rests on E-001.
```

[Take the interactive tour](https://rendis.github.io/knowledge-os/#workflow)

## Get started

### Ask your agent

Paste this into your agent. It asks you a few questions, creates the folder and fills it in from your clones.

```text
Create a knowledge-os folder for one of my team's domains: https://github.com/rendis/knowledge-os

1. Read its README. Then ask me where the folder goes, what the domain covers, in which folder I keep my clones and which of them belong to it, where its live data is (tracker, logs, databases), in which language we write the cases, and whether to check the code with Railguard, for which languages and agents.
2. Create it with my answers: `curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- <folder> --clones <clones>`, followed by `--no-railguard` or by `--railguard -- <languages> --harness <agents>`.
3. Open the new folder and follow its AGENTS.md. Fill in the domain and its live sources with what I tell you, and REPOSITORIES.md from the clones of this domain. If you do not know something, ask me or leave it marked: do not invent it.
4. Show me what you created and what is missing. Do not commit until I say so.
```

### Or do it yourself

The same command creates a folder and updates it:

```bash
curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- ~/domains/payments
```

It asks in which folder you keep your clones and whether to check the code with [Railguard](#check-the-code-with-railguard), and says what it created and what is left:

1. Fill in what is between `<` and `>`: the domain and its live sources in `AGENTS.md`, and its repositories in `REPOSITORIES.md`. Ask your agent to fill in that list from your clones, so that later it knows which ones to open.
2. Commit, and open Claude Code, Codex or another agent that reads `AGENTS.md` there.

### Without questions, with options

**An agent, or a script,** answers with options instead of keys. After `--` go the ones of `railguard init --repositories`:

```bash
setup.sh ~/domains/payments --no-railguard
setup.sh ~/domains/payments --clones ~/repos --railguard -- go typescript --harness claude-code codex
```

Here `setup.sh` stands for a clone of this repository, or for `curl … | bash -s --`. An option that Railguard rejects stops it before anything is written.

### Update a domain

Tell your agent "update this domain with knowledge-os' `setup.sh`, and show me what changed", or run the same command again.

**An update** replaces only the common files: the framework block of `AGENTS.md`, `cases/_template.md` and the skills `develop`, `inspect-database` and `map-repositories`. It stops if one of them has changes you have not committed or files that Git ignores, and if Git tracks your personal file or a private case. It commits nothing: review it with `git diff`.

## What you can ask

| Say | What happens |
|---|---|
| "Why did yesterday's load fail?" | It answers from the notes, the cases, the code and the live sources, and says what is demonstrated and what is inferred |
| "Who consumes this topic?" | It searches `REPOSITORIES.md` and confirms in the code. To name them all, it first checks which repositories nobody read or changed since, searches every clone too, and says what it could not look at |
| "Refresh the list of repositories" | It reads again only the ones whose code changed after they were read |
| "Where is this service deployed?" | It answers from its line in `REPOSITORIES.md`, with the date, and asks the platform when the line is old or you want the current version |
| "Investigate ABC-123" | It opens a case, looks for similar ones and records each finding with its evidence |
| "Resume ABC-123" | It continues from the case's summary, also in another session or with another agent |
| "Fix it" | It opens the repository's worktree in `.work/`, under that repository's own rules |
| "Close the case" | It checks the summary, moves what others will need to `notes/` and closes the worktrees without losing work |

## The skills it brings

You never call them by name: you ask, and the agent opens the one it needs.

| Skill | You ask | What the agent does |
|---|---|---|
| [`develop`](.agents/skills/develop/SKILL.md) | "Fix it" | Opens the repository in its own branch inside the folder, without touching your clones. When it closes it, it first checks that no work is lost |
| [`inspect-database`](.agents/skills/inspect-database/SKILL.md) | "Was this order paid?" | Looks at the live data of any database, only reading |
| [`map-repositories`](.agents/skills/map-repositories/SKILL.md) | "Who consumes this topic?" | Keeps the list of repositories and their connections, and finds which lines are missing or old |

Investigating needs no skill: how to do it and how to write it down is in `AGENTS.md`, which the agent always reads. [Add your own](docs/domain.md#extend-it) for what only your domain needs.

## What is in the folder

```text
<domain>/
├── AGENTS.md              the framework's rules, then the ones of the domain
├── AGENTS.personal.md     how you like to work and where your clones are: only yours, ignored by Git
├── REPOSITORIES.md        the repositories of the domain and how they connect, the same for everyone
├── repositories.conf      which commit of each one was read: the agent keeps it
├── notes/                 what is known: facts with their date and source
├── cases/                 one folder per investigation, from cases/_template.md; Git ignores cases/private/
├── .agents/skills/        develop, inspect-database, map-repositories and the domain's own
├── .claude/skills/        links to those skills, for Claude Code
├── .railguard/            the rules for the code, if you integrate Railguard
└── .work/                 code of open cases, ignored by this repository
```

Keep one folder per domain. Domains that do not share systems should not share a folder: each stays small and specialized. When a question reaches another one, the agent reads it in its folder, which each person names in `AGENTS.personal.md` (`Other domains: orders in ~/domains/orders`).

### The team's file and yours

`AGENTS.md` holds the rules everyone shares. `AGENTS.personal.md` is only yours: the agent reads it at the start of each session, and Git ignores it, so nobody else sees it and each person works in their own way.

```text
Repositories cloned in: ~/repos
Answer in Spanish, short, with the result first.
Ask me before you open a pull request.
```

You do not have to edit it. Tell the agent "from now on…", and it offers to save it there.

## Check the code with Railguard

Instructions guide the agent; they do not guarantee anything. With [Railguard](https://github.com/rendis/agent-railguard)
integrated, each commit and push from `.work/` runs deterministic checks, and one that fails stops it.

Say yes to the question of `setup.sh`, or use `--railguard`, and choose the languages, checks and
skills. You connect nothing by hand, and a repository with its own Railguard keeps its own rules.
[How it works in a domain](docs/railguard.md).

## Documentation

- [Where each thing goes and how to extend a domain](docs/domain.md)
- [Secrets](docs/secrets.md) · [Railguard in a domain](docs/railguard.md)
- [Migrate a vault of the earlier `kos` program](docs/migration.md), whose last version is [`v0.22.50`](https://github.com/rendis/knowledge-os/tree/v0.22.50)

The [website](docs/guide/) is static. Open `docs/guide/index.html` to preview it locally.
Run `bash tests/setup.test.sh` after a change to `setup.sh` or to the skills.
