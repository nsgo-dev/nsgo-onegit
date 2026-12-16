---
title: Repository tools
description: Submodules, Git Flow, Git LFS, Pull Requests, statistics, the Activity Log and per-repository settings.
group: Tools and settings
order: 20
---

The **Repository Actions** menu at the right of the title bar opens the tools that work on the whole repository: **Git Flow…**, **Git LFS…**, **Pull Requests…**, **Repository Statistics…**, bisect, the **Activity Log…** and **Repository Settings…**.

The refs pane also lists **Pull Requests** when the repository has a remote on a known hosting site, and **Git LFS** when it uses Git LFS.

## Submodules

Submodules are listed under **Submodules** in the refs pane.

- The heading's menu adds a submodule from a URL and an optional path, and initializes, updates or syncs all of them.
- A submodule's menu initializes, updates, syncs its URL or removes it, and opens its folder elsewhere.
- **Open Submodule** shows it as its own repository, adding it to the sidebar when needed.

## Git Flow

Git Flow is built in; it does not need the `git-flow` extension.

1. Choose **Initialize Git Flow…** and set the production and development branches, the feature, release and hotfix prefixes and the version tag prefix.
2. Choose **Git Flow…** to start or finish a feature, release or hotfix.

Finishing can delete the branch, always create a merge commit, rebase onto the development branch first, merge the production branch back, and tag a release with a message.

## Git LFS

**Git LFS…** needs `git-lfs` installed. It has three tabs:

| Tab | What it does |
| --- | --- |
| **Patterns** | Track and untrack file patterns |
| **Files** | Lists LFS files, showing which are only pointers and which are downloaded |
| **Locks** | Lists locks; unlock, or force-unlock someone else's |

Its buttons pull, fetch and prune LFS objects. A file's menu has **LFS: Lock File** and **LFS: Unlock File**.

## Pull Requests

**Pull Requests…** lists the repository's open pull requests with draft, review and check states. Check one out, open it in the browser, or create one from the current branch with a title, base branch, description and draft option.

| Hosting | Works with |
| --- | --- |
| GitHub | The GitHub CLI, `gh`, signed in |
| GitLab | The GitLab CLI, `glab`; they are called merge requests |
| Bitbucket, Azure DevOps, or no CLI installed | The hosting site in your browser |

The menu is available when the repository has a remote on one of these hosts.

## Repository Statistics

**Repository Statistics…** counts commits across all branches: totals, contributors and date span, the top contributors, and commits by weekday, hour of day and month for the last 12 months. Its **Benchmark** tab times common Git commands on the repository.

## Activity Log

Every Git command Onegit runs for you lands in the **Activity Log**, with its output and result. A running command can be cancelled there. An indicator beside the **Repository Actions** menu shows while a command runs, or when the last one failed.

The log keeps the latest 100 commands and is cleared when Onegit quits.

## Repository Settings

**Repository Settings…** sets:

- the repository's Git identity, `user.name` and `user.email`, written to its local Git config, or left empty to use your global identity;
- the repository's issue tracker rules, each a pattern and a link, such as `JIRA-(\d+)` to `https://jira.example.com/browse/JIRA-$1`; defaults follow the hosting site, and **Reset to Defaults** restores them;
- the defaults of the merge and rebase dialogs in every repository: the merge type, stashing local changes, and updating stacked branches.
