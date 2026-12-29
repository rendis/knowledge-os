---
name: develop
description: Change code in one of the domain's repositories without leaving this folder. Use to implement, fix or continue code, to open its worktree and pull request, and to close the worktree without losing work.
---

# Develop

Each repository a case changes gets a Git worktree in `.work/<case>/<repo>/`, on its own branch. The user's clones are for reading: do not edit them.

## Open

A work item without a case gets one first. Then, for each repository it changes:

```bash
.agents/skills/develop/scripts/open.sh <case> <clone> <branch>
```

It creates the worktree on that branch, continuing it if it exists or is already open, links the clone's `.env` files that Git ignores, and connects the checks of [Railguard](https://github.com/rendis/agent-railguard) when this folder uses it. If it says that nothing checks the commits, or that a language has no checks, tell the user. Run it again to continue a case that was left open.

It also compares the branch with the remote. Before you change anything:

- **The remote has commits that this copy lacks:** bring them in with `git -C .work/<case>/<repo> merge --ff-only origin/<branch>`. When this copy also has its own, settle with the user how to join them.
- **Someone took commits out of the remote, or it no longer has the branch:** a push would publish them again. Ask the user which ones to keep.
- **Commits of this copy are in no branch of the remote:** they were left without a push, or taken out there. Name them to the user, unless you know that they are pending.

For a worktree opened another way, run `.railguard/bin/railguard connect`: it connects every one in `.work/`.

The linked `.env` files are the user's: do not print or edit them. If the case needs another value, replace the link with a file of its own.

To leave the work to another session or agent, open it in this folder and name the case and its worktree. One opened inside the worktree does not load this folder's skills.

## Work

1. Read the repository's own `AGENTS.md` or equivalent, those closer to the files you will change, and the skills it has for the task, usually in `.agents/skills/` or `.claude/skills/`: this session did not load them. They govern its code.
2. Name the target in every Git command: `git -C .work/<case>/<repo> …`. Code is committed there, notes and cases here.
3. For a change in behavior, even of one value, write the test first and see it fail: it is part of the request, also when the repository has no tests yet. Run the repository's own checks from its worktree, fix what they report, and never skip or loosen a hook.
4. Record in the case what the work teaches: a requirement that was wrong, a decision, a fact about the system, how each requirement was verified. Progress stays in the commits.
5. Before you name a branch or open a pull request, read the team's rules for it: the ones in the `Rules` table of `AGENTS.md`, and the note that the repository's line of `REPOSITORIES.md` names. If there are none, follow the repository's recent history.

In this folder, never run `git clean` with a double `-f`: it deletes `.work/` with its uncommitted code.

## Close

Look first, for every repository of the case:

```bash
W='.work/<case>/<repo>'
git -C "$W" branch --show-current                # empty: the commits are on no branch
git -C "$W" status --short --ignored             # uncommitted work; "!!" is ignored by Git
git -C "$W" ls-files -v | grep '^[a-zS]'         # files whose changes Git hides
.agents/skills/develop/scripts/compare.sh "$W"   # commits that no branch of the remote has now
```

Resolve with the user what these show and their request did not already settle; what you created only to run the checks is yours to delete. Removing the worktree deletes ignored and hidden files without a warning: a build folder can be rebuilt, a `.env` that is not a link cannot. It keeps the branch and its commits in the clone. If the remote could not be asked, or lacks commits, say so: they are only in this clone. After a merge that joins them into one, it lacks them although their change is there. Then:

```bash
[ ! -f .railguard/project.yaml ] || .railguard/bin/railguard connect --off "$W"
git -C '<clone>' worktree remove "$PWD/$W" ||
  [ ! -f .railguard/project.yaml ] || .railguard/bin/railguard connect "$W"   # it stays open: check its commits again
rmdir '.work/<case>'                           # only when no worktree is left in it
```

If it refuses, something is unsaved: never add `--force`. Leave the branch unless the user asks to delete it.
