# Where each thing goes in a domain

| What | Where |
|---|---|
| The framework's rules | The marked block of `AGENTS.md`. Do not edit it: an update replaces it |
| The live sources and rules that every session needs | The rest of `AGENTS.md` |
| Which repositories the domain has, and what each does, publishes, consumes, stores and calls | `REPOSITORIES.md`: shared, one line each, and searched instead of read whole. The code decides when they disagree |
| Which commit of each repository was read, and its branch when it is not the default one | `repositories.conf`: shared, in the format of Git's configuration, and written with `git config` |
| In which folder you have them cloned | `AGENTS.personal.md`: each person has their own. The agent looks only there |
| How you, and only you, like to work | `AGENTS.personal.md`. Tell the agent "from now on…" and it offers to save it |
| A password, a token or a key | Nowhere here: see [Secrets](secrets.md) |
| A fact, such as the unit of an amount | `notes/` |
| The team's rules for branches and pull requests | A note in `notes/`, named under the live sources of `AGENTS.md` so that every session knows it exists |
| How the team works in one repository, or a specification its code does not make clear | A file in `notes/`, named in that repository's line of `REPOSITORIES.md` |

Do not add a `CLAUDE.md`: Claude Code reads `AGENTS.md` by itself (2.1.277 or later), but not when there is a `CLAUDE.md`.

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
