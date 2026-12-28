---
name: map-repositories
description: Fill in or refresh REPOSITORIES.md, and find which repositories nobody read or changed since. Use to add a repository, and before an answer that must cover all of them, such as every consumer of a topic.
---

# Map the repositories

## Find what is missing or old

```bash
.agents/skills/map-repositories/scripts/refresh.sh [<repository>...]
```

It asks the remote of each clone and names each repository whose code changed after it was read (`changed`), that nobody read (`not read`), without a line (`not listed`), without a clone (`no clone`), that it could not fetch (`not fetched`) or with two values where one goes (`bad record`): correct that one first. It knows only the list and the clones directly in the user's folder: for one inside another folder (`not looked at`) or that nobody cloned, look there or ask the platform that hosts them. A line about a repository that did not change can still be wrong: the code decides.

**Before an answer that must cover every repository**, run it, search the name in the list and in every clone, at the commit that `scripts/reference.sh <clone>` prints, and say which ones you could not read. A name that the code builds from variables appears only in the list.

**To refresh the list**, read again only what it names: `git -C <clone> diff <seen> <commit>` often shows that no connection changed, and then only the record does.

## A line

`- **<repository>**: <what it does, in one sentence> | publishes: … | consumes: … | stores: … | calls: … | runs: … | from: <URL> | notes: <file>`

The name is the one of the clone's folder. Read each clone at the commit that `reference.sh` prints, in parallel when there are many. Write the exact names of topics, subscriptions, tables, services and APIs, as the code or its configuration has them: searching for one must find both ends. Resolve a variable to its value, and write `<env>` where only the environment changes. `-` means that you looked and there is none; `?`, that you could not tell. Add nothing else: the code says the rest.

- `runs:` what the platform shows, not what the repository configures: for each environment, the kind of runtime, its project or cluster and the exact name of the service, and at the end the date, such as `prd Cloud Run pay-prd refunds-api; uat GKE pay-uat/refunds refunds-api; not found: dev; no access: qa (2026-01-31)`. `not found` means that you could list what runs there and it is not; `no access`, that you could not. If you saw only a part, say which, such as `no logs: qa`. `-` is for what does not run as a service, such as a library. Leave out the version and the state: they change on their own.
- `notes:` only when there is a file of `notes/` about how the team works in that repository, or a specification of its own.

## What was read

The scripts read `repositories.conf`, never the text of the list. Write it only with Git, one repository at a time, in the domain:

```bash
git config -f repositories.conf 'repository.<repository>.seen' <commit>   # after you write its line: the commit you read
git config -f repositories.conf 'repository.<repository>.ref' <branch>    # only when the reference is not the default branch of the remote
git config -f repositories.conf --remove-section 'repository.<repository>'   # when it leaves the list
```
