# knowledge-os — distribution

This checkout is the **installable template**, not a cell knowledge vault. Do not map systems, write `10/`–`70/` notes, or treat `kernel/AGENTS.md` as this repo's router.

Consumer vaults are created with `kos init --vault <vault>`. Work here is the CLI, packaging, kernel payload, adapters, and evals.

## Before changing anything

1. Read `README.md` (commands and layout) and `MANAGED_PATHS` (what a kernel update overwrites in a cell).
2. Decide the layer: CLI, kernel payload, adapter, or eval. Edit only that layer.
3. Verify: `make test` after CLI changes; `make release` then `make test-installer` after kernel or CLI changes (the installation tests drive the fresh release). After editing the evidence contract in `kernel/AGENTS.md` or `kernel/90-Meta/specialists/`, run `python3 -B scripts/render_specialists.py`. `make test-platform` (Docker) after touching the platform providers or `tools/platformcheck`. A change to skill behavior is measured with real agents through `evals/benchmark`.
4. A versioned fix bumps `VERSION` and `kernel/VERSION` together; `make release` reads `kernel/VERSION`.

## Layers

- **CLI** — `cmd/kos`, `internal/`, `tools/`, `payload.go`. The `kos` every developer installs once per machine with `scripts/install-kos.sh`; it embeds the kernel. `kos init` / `adopt` / `doctor` (`internal/cell`) write and check a cell's identity; `kos kernel update` installs and updates the kernel, removes the files the lock recorded that the distribution no longer ships and never overwrites a cell's `instance.yaml`, `00-Home.md`, or notes under `10/`–`70/`. Cells receive no Python and no binaries.
- **Kernel payload** — `kernel/`. Copied into every cell. `kernel/AGENTS.md` is the **cell** router (evidence contract, navigation, skills). Keep it thin; keep product names out.
- **Adapters** — `adapters/`. Opt-in at init, or later by listing them in the cell's `instance.yaml` and running `kos kernel update --vault <vault>`. Ship engines and generic samples, not another team's recipes.
- **Evals** — `evals/`. Never copied into a cell; see `evals/README.md`.

Design decisions are recorded in `docs/adr/`.

`instance.schema.yaml` is the contract `kos init` writes into a cell as `instance.yaml`.

## Guardrails

- Cell identity and knowledge live only in the cell's vault, never in this tree; cell-specific benchmark questions and fixtures stay outside the repository. The product-leak test in `evals/bootstrap` blocks the development cells' names by hash.
- English for agent docs and skills in this repo. The notes' locale is chosen per cell at init.
- `kos kernel update` refuses kernel files that changed locally (the lock records installed hashes; `git diff` shows the change) until `--force`; cell-specific logic lives in cell-owned files, never in managed ones.
- `make publish` pushes `main`, moves the version tag and creates the GitHub release: run it only when asked. `kos update` replaces the machine's kos binary; it never touches a cell.
- `AGENTS.md` is the only instruction file for this repo and installed cells; never add a `CLAUDE.md`. Claude Code reads `AGENTS.md` natively but skips it when a `CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` is on the path, so `kos doctor` reports one in a cell and a cell-owned one is preserved, not edited. Handoff segments still reach a development repository's own `CLAUDE.md`, because that repository is not ours.
- Handoff sources move from `.investigations/` to `investigations/` when published; status and refresh must resolve that move within the bound vault and preserve task identity, execution metadata and deltas.
- Investigation writes use case directories for isolation and keep the vault checkout and branch unchanged, including published cases; publication authority and evidence gates remain separate.
- Git change gates parse NUL-delimited porcelain without trimming status columns; preserve rename endpoints and reject unrelated staged content before a scoped publication transition.
- PR sync gates read the committed candidate and published base; checkpoints select files from the named draft, never the live index.
- PR drafts are lite: `run.json` `opened` lists the materialized paths (always the acknowledgements file, or the case directory). `sync commit` refuses an unopened path, because a missing draft file means deletion; `sync open` never overwrites a file already in the draft.
- `sync start` and `sync pull` retire a lite run only when its candidate is in the fetched base (or every changed path matches the remote tip) and every draft file, and every candidate file under `opened`, matches the candidate byte for byte.
- Retiring a run deletes its `sync/<name>` branch on origin only with `--force-with-lease` at the published candidate; a remote branch that moved is kept and reported, and a remote failure never fails the command.
- `investigation check` warns, never errs, about a published case's finding marked for the vault that is neither absorbed nor superseded.
- A full draft from kos before 0.22.42 (no `opened`) is never removed automatically; it is reported for a manual check.
- `sync start`, `sync open` and `sync commit` refuse a path, or a directory on it, that differs only in letter case from a different candidate entry: a case-insensitive disk would merge them while Git keeps two notes.
- `sync pull` fast-forwards past uncommitted paths, knowledge or kernel, only when each one the fast-forward touches already equals the incoming state (clean-filtered bytes, or a deletion the remote also made). An up-to-date pull ignores local work.
- Discovery keys config entry judgments by a fingerprint of key and value (`entryID`), never the raw value; `loadStore` rekeys raw keys from older stores and `discover run` saves the result.
- PR snapshots preserve the kernel's `.claude/skills` symlink and require links to resolve inside the snapshot.
- PR snapshots use `filepath.FromSlash` on targets passed to `os.Root.Symlink` so Windows can follow the links.
- `kos secret` (`internal/secret`) keeps values only in the OS credential store through go-keyring; the index file holds names only, tests replace `backend` with a fake and never touch the real store, and there is no file fallback.
- The vault registry (`internal/vaults`) never remembers a PR sync draft (`<git dir>/kos-sync/<name>/draft`): it carries the vault's lock and instance but is not a vault; `kos vaults` reports old entries as `sync-draft` and `kernel update --all` skips them.
- Handoff reconcile marks record the worktree HEAD, which may belong to another task on the branch: a commit counts as imported when the mark reaches it (`merge-base --is-ancestor`), never by matching the task's own commits.
