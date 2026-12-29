# knowledge-os

A template for a folder where AI agents work with what a team knows about its systems and the code does not say: what production does, what was decided and why, the traps, the procedures and the flows between systems.

It is plain text and Git, with a script that creates and updates the folders.

[See the tour](https://rendis.github.io/knowledge-os/)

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

**It is simple on purpose.** There is no program to install and no commands to learn: they are text files in Git, and you ask your agent in your own words.

## The skills it brings

You never call them by name: you ask, and the agent opens the one it needs.

| Skill | You ask | What the agent does |
|---|---|---|
| [`develop`](.agents/skills/develop/SKILL.md) | "Fix it" | Opens the repository in its own branch inside the folder, without touching your clones. When it closes it, it first checks that no work is lost |
| [`inspect-database`](.agents/skills/inspect-database/SKILL.md) | "Was this order paid?" | Looks at the live data of any database, only reading |
| [`map-repositories`](.agents/skills/map-repositories/SKILL.md) | "Who consumes this topic?" | Keeps the list of repositories and their connections, and finds which lines are missing or old |

Investigating needs no skill: how to do it and how to write it down is in `AGENTS.md`, which the agent always reads. [Add your own](#where-each-thing-goes) for what only your domain needs.

## The team's file and yours

`AGENTS.md` holds the rules everyone shares. `AGENTS.personal.md` is only yours: the agent reads it at the start of each session, and Git ignores it, so nobody else sees it and each person works in their own way.

```text
Repositories cloned in: ~/repos
Answer in Spanish, short, with the result first.
Ask me before you open a pull request.
```

You do not have to edit it. Tell the agent "from now on…", and it offers to save it there.

## Create or update a domain

### Ask your agent

Paste this into your agent. It asks you a few questions, creates the folder and fills it in from your clones.

```text
Create a knowledge-os folder for one of my team's domains: https://github.com/rendis/knowledge-os

1. Read its README. Then ask me where the folder goes, what the domain covers, in which folder I keep my clones and which of them belong to it, where its live data is (tracker, logs, databases), in which language we write the cases, and whether to check the code with Railguard, for which languages and agents.
2. Create it with my answers: `curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- <folder> --clones <clones>`, followed by `--no-railguard` or by `--railguard -- <languages> --harness <agents>`.
3. Open the new folder and follow its AGENTS.md. Fill in the domain and its live sources with what I tell you, and REPOSITORIES.md from the clones of this domain. If you do not know something, ask me or leave it marked: do not invent it.
4. Show me what you created and what is missing. Do not commit until I say so.
```

To update one later: "Update this domain with knowledge-os' `setup.sh`, and show me what changed". If you have a vault of the earlier `kos` program, use the prompts in [the migration guide](docs/migration.md).

### Or do it yourself

The same command creates a folder and updates it:

```bash
curl -fsSL https://raw.githubusercontent.com/rendis/knowledge-os/main/setup.sh | bash -s -- ~/domains/payments
```

It asks in which folder you keep your clones and whether to check the code with [Railguard](#check-the-code-with-railguard), and says what it created and what is left:

1. Fill in what is between `<` and `>`: the domain and its live sources in `AGENTS.md`, and its repositories in `REPOSITORIES.md`. Ask your agent to fill in that list from your clones, so that later it knows which ones to open.
2. Commit, and open Claude Code, Codex or another agent that reads `AGENTS.md` there.

**An update** replaces only the common files: the framework block of `AGENTS.md`, `cases/_template.md` and the skills `develop`, `inspect-database` and `map-repositories`. It stops if one of them has changes you have not committed or files that Git ignores, and if Git tracks your personal file or a private case. It commits nothing: review it with `git diff`.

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
| Which commit of each repository was read, and its branch when it is not the default one | `repositories.conf`: shared, in the format of Git's configuration, and written with `git config` |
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
- **A commit that adds a secret is stopped** when you integrate [Railguard](#check-the-code-with-railguard) and keep its `secret-guard`, in this folder and in `.work/`. It brings its own scanner, which reads the change on your machine and sends nothing. Without Railguard there is only the rule.
- **A false alarm** is accepted with the fingerprint that the report gives, on a line of `.betterleaksignore`, committed first.
- **It is a net, not a proof.** It recognizes the shape of a secret, so a password written in a sentence can pass. If one was committed, change it: deleting the line leaves it in the history.

## Check the code with Railguard

Instructions guide the agent; they do not guarantee anything. With [Railguard](https://github.com/rendis/agent-railguard) integrated, each commit and push from `.work/` runs deterministic checks, and one that fails stops it.

1. Say yes to the question of `setup.sh`, or use `--railguard`. If Railguard is missing, it offers to install it.
2. Choose the languages of your repositories, and then the checks, skills and agents. Where they go is already decided.
3. Commit `.railguard` with the rest of the domain. Whoever clones it runs `setup.sh` there once, because Git does not share hooks.

You connect nothing by hand: the cases already open are connected then, and the `develop` skill connects each worktree it opens. To change what is checked, run `railguard` in the domain. `--no-railguard` takes it out.

- **What it checks:** only the repository of the commit, only its change, and only the languages it has. A push also runs the slower checks you selected, such as coverage. Older failures elsewhere in the repository do not block.
- **Where the rules are:** in `.railguard/project.yaml` of the domain. `.railguard/repositories/<repository folder>.yaml` changes for one repository only what it names, such as its coverage, and inherits the rest. Nothing is written to the files of the repositories.
- **Keep your clones outside the domain.** Railguard checks every repository below it, so `setup.sh` stops and names a clone that is there and not in `.work/`.
- **A repository with its own Railguard** uses its own rules, coverage included. Nothing has to be repeated here.
- **It blocks every commit in `.work/`** while those rules have changes that are not committed or, when the domain has a remote, are not in its main branch.
- **It needs** Railguard 0.4.0 and Git 2.54, or later. `railguard update` in the domain updates it.

## Use it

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

## Extend it

An update never touches what you add. Only the names of the template's skills (`develop`, `inspect-database` and `map-repositories`) are taken: it replaces a skill of yours with one of them, and Git keeps the old one.

| You have | It goes in | The agent loads it |
|---|---|---|
| A rule on a subject that the `Rules` table of `AGENTS.md` already covers | The file that its row names. The table does not change | When the task matches the row |
| A rule on a new subject, such as a flow or an operation | A note with its steps, or a skill if it has scripts, and one row that names it | The row always, the steps when the task matches |
| Something about one repository | A note named in its line of `REPOSITORIES.md` | When it works with that repository |
| A tool, such as an MCP server | Your agent's configuration, and its name under the live sources of `AGENTS.md` | When a rule or a question needs it |
| A way of working that is only yours | `AGENTS.personal.md` | Always, only for you |

The table holds one row for each subject, never the steps, and at most 15 rows, so it does not grow with every rule:

```markdown
| When | Do |
|---|---|
| Creating or changing a story in the tracker | Follow `notes/Operations/Stories.md` |
| Changing the refunds flow (`refunds-api`, `refunds-worker`, topic `refund-created`) | Follow `notes/Flows/Refunds.md` before editing |
```

If the company now asks for a call to an MCP server before every story, that goes in `Stories.md`. Tell the agent the rule, and it saves it where it belongs.

A row guides the agent; it does not force it. If breaking the rule must be impossible, also enforce it where it happens: in the tracker, in CI or in a hook. A skill goes in `.agents/skills/<name>/`, linked with `ln -s ../../.agents/skills/<name> .claude/skills/<name>`, and is worth adding when it teaches something the model cannot know.

Before you share a domain that existed before that check, scan its whole history: `betterleaks git . --redact`.

## The `kos` command

Up to `v0.22.50` this repository shipped a program. It was removed because, in our own comparisons, it did not make the answers better than a folder of plain text, which costs less to maintain. If you have a vault of that program, [migrate it](docs/migration.md). The last version is in the tag [`v0.22.50`](https://github.com/rendis/knowledge-os/tree/v0.22.50).

## License

[Apache 2.0](LICENSE)
