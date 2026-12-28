---
name: map-repositories
description: Fill in or refresh REPOSITORIES.md, and find which of its lines are missing or older than the code. Use to add a repository, and before an answer that must cover all of them, such as every consumer of a topic.
---

# Map the repositories

## Find what is missing or old

```bash
.agents/skills/map-repositories/scripts/refresh.sh [<repository>...]
```

It fetches the clones and names each repository whose code changed after its line (`changed`), without a line (`not listed`), without a clone (`no clone`) or that it could not fetch (`not fetched`). It knows only the clones and the list: for a repository that nobody cloned, ask the platform that hosts them.

**Before an answer that must cover every repository**, run it, search the name in the list and in every clone at its reference branch, and say which ones you could not read. A name that the code builds from variables appears only in the list.

**To refresh the list**, read again only what it names: `git -C <clone> diff <seen> origin/HEAD` often shows that no connection changed, and then only `seen` does.

## A line

`- **<repository>**: <what it does, in one sentence> | publishes: … | consumes: … | stores: … | calls: … | runs: … | ref: <branch> | from: <URL> | seen: <commit> | notes: <file>`

The name is the one of the clone's folder. Read each clone at its reference branch, in parallel when there are many. Write the exact names of topics, subscriptions, tables, services and APIs, as the code or its configuration has them: searching for one must find both ends. Resolve a variable to its value, and write `<env>` where only the environment changes. `-` means that you looked and there is none; `?`, that you could not tell. Add nothing else: the code says the rest.

- `runs:` what the platform shows, not what the repository configures: for each environment, the kind of runtime, its project or cluster and the exact name of the service, and at the end the date, such as `prd Cloud Run pay-prd refunds-api; uat GKE pay-uat/refunds refunds-api; not found: dev; no access: qa (2026-01-31)`. `not found` means that you could list what runs there and it is not; `no access`, that you could not. If you saw only a part, say which, such as `no logs: qa`. `-` is for what does not run as a service, such as a library. Leave out the version and the state: they change on their own.
- `ref:` only when the reference is not the default branch of the remote.
- `seen:` the commit of the reference branch that you read. The line is as old as it.
- `notes:` only when there is a file of `notes/` about how the team works in that repository, or a specification of its own.
