# Check the code with Railguard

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
- **It needs** Railguard 0.4.0 and Git 2.54, or later. `railguard update --yes` in the domain updates it.
