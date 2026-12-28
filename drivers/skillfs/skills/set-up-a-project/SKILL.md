---
name: set-up-a-project
description: Use in your chat with the owner when they want a new project, a new repository or folder to work in, GitHub for a project, or a change to what a project works in, such as "start a project for my recipes site" or "add my notes folder to Shop". Covers projects_read, project_add and project_change, plus the folder, git and GitHub steps you do with your shell.
---

# Set up a project

Do every step yourself. The owner may not know git: do not ask them to run commands, and say what you did in everyday words. `projects_read` lists what exists. `project_add` and `project_change` work only in a turn that started with the owner's own message, or after they answer your `owner_ask`.

## Make the folder

- Choose the kind and say which you chose. A plain folder is for documents and notes: finished work is in the folder itself. A git repository is for software: each goal works on its own branch, so the owner's files stay as they are until the work is taken in. Ask only when you cannot tell what the project is for.
- Call `projects_read` first. If the project exists, use it. Put a new folder beside the others; when one project is a parent folder, such as Development, make it inside, because a project may be inside another project's folder. With no project yet, use `Projects` in the owner's home folder. Avoid Desktop, Documents and Downloads, where macOS asks for permission.
- If the path holds files, do not write over them. Never run `git init` in the home folder or in a folder that holds other projects.

A repository needs a first commit, or it has no branch to work from. With files already there, write a `.gitignore` for secrets and installed packages before you add them.

```sh
mkdir -p "/path/to/my-project" && cd "/path/to/my-project" && git init -b main
printf '# My project\n' > README.md && git add README.md
git -c user.name="$(git config user.name || echo Owner)" -c user.email="$(git config user.email || echo owner@localhost)" commit -m "Start the project"
```

## Add it to the app

Call `project_add` with the `path` and a `name` the owner would use. Tell them the name and where the folder is. For work in it, call `goal_suggest` with that name in `project`, not the name of the parent folder's project.

`project_change` can `add` a repository or folder by `path`, `remove` one by its `root`, or move one to another `branch`. Nothing on disk is deleted. The first one stays, and a project cannot be renamed or removed yet; say so if they ask. Do not move or rename a project's folder on disk, because the app would no longer find it.

## GitHub, only when they want it

A repository works without GitHub. To finish a goal there, the owner chooses Commit locally and the work stays on the goal's branch. When they ask you to take it in, check that the folder has no uncommitted changes, then merge that branch into `main`.

For GitHub, run `gh auth status`. If they are not signed in, ask them to run `gh auth login` in Terminal, because only they can sign in. Then run `gh repo create my-project --private --source "/path/to/my-project" --remote origin --push`. Make it public only when they ask for that in so many words.
