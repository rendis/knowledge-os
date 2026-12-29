# Secrets

**Their values never go in this folder.** Keep them in the macOS keychain, a password manager, `~/.pgpass` or the platform's own secret manager, and write in a note only the command that reads them:

```bash
security add-generic-password -a "$USER" -s payments/API_KEY -w   # you store it: it asks for the value
security find-generic-password -s payments/API_KEY -w | sed 's/^/ApiKey: /' | curl -H @- <url>   # the agent uses it unseen
```

- **The variables of a repository** stay in the `.env` of your clone. `develop` links it in each worktree instead of copying it, so closing a case neither loses nor duplicates it.
- **A commit that adds a secret is stopped** when you integrate [Railguard](railguard.md) and keep its `secret-guard`, in this folder and in `.work/`. It brings its own scanner, which reads the change on your machine and sends nothing. Without Railguard there is only the rule.
- **A false alarm** is accepted with the fingerprint that the report gives, on a line of `.betterleaksignore`, committed first.
- **It is a net, not a proof.** It recognizes the shape of a secret, so a password written in a sentence can pass. If one was committed, change it: deleting the line leaves it in the history.

Before you share a domain that existed before this check, scan its whole history: `betterleaks git . --redact`.
