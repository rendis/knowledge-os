---
name: inspect-database
description: Read-only evidence from a database of the domain, any engine. Use when a question needs its live data, state or schema.
---

# Inspect a database

1. **Is it a live question?** The schema is often in the migrations of a repository. Data and current state are not.
2. **Choose the target** by environment and database from the live sources in `AGENTS.md`, and read the note that says how to reach it. If several fit, ask. If none does, ask how to connect; do not improvise a connection or use another target.
3. **Confirm where you are** before the first query: environment, instance, database, and an identity or session that cannot write.
4. **Query little**: named columns, indexed filters, aggregates and limits instead of rows. To say that something is absent or to give a total, cover every page and period.

Return the target, the time, the query, what it shows and what it does not. A current row does not say how it got there. Changing data is another task, with its own authorization.
