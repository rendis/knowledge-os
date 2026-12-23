# knowledge-os

A template for a folder where AI agents work with what a team knows about its systems and the code does not say: what production does, what was decided and why, the traps, the procedures and the flows between systems.

It is plain text and Git. There is nothing to install.

```text
<domain>/
├── AGENTS.md              how the agent works here, and where the sources are
├── notes/                 what is known: facts with their date and source
├── cases/                 one folder per investigation, from cases/_template.md
├── .agents/skills/        develop, inspect-database and the domain's own
├── .claude/skills/        links to those skills, for Claude Code
└── .work/                 code of open cases, ignored by this repository
```

Keep one folder per domain. Domains that do not share systems should not share a folder: each stays small and specialized.

## Create a domain

1. Copy the template without its history. On GitHub, **Use this template** or:

   ```bash
   git clone --depth 1 https://github.com/rendis/knowledge-os <domain>
   cd <domain> && rm -rf .git README.md LICENSE && git init -b main
   ```

2. In `AGENTS.md`, replace what is between `<` and `>`: the domain, its repositories and where they are cloned, and its live sources.
3. Open Claude Code, Codex or another agent that reads `AGENTS.md` in that folder.

Do not add a `CLAUDE.md`: Claude Code reads `AGENTS.md` by itself (2.1.277 or later), but not when there is a `CLAUDE.md`.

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

Instructions guide the agent; they do not guarantee anything. For deterministic checks on the code, use [Railguard](https://github.com/rendis/agent-railguard) in each repository. Before sharing a domain, scan it for credentials with a tool such as [gitleaks](https://github.com/gitleaks/gitleaks).

## The `kos` command

Up to `v0.22.50` this repository shipped a program. It was removed because, in blind comparisons on real cases, a folder like this one was as accurate and used fewer tokens. The last version is in the tag [`v0.22.50`](https://github.com/rendis/knowledge-os/tree/v0.22.50).

## License

[Apache 2.0](LICENSE)
