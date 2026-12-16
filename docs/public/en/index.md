---
title: Introduction
description: What Onegit is, what it runs on and where to start.
group: Get started
order: 1
---

Onegit is a native Git client for people who work across many repositories and worktrees. One window lists every repository you keep, and each repository opens on one of its worktrees, with its changes, history and tools.

![Onegit showing a project's commit graph with a commit menu open](../images/screenshot.jpg)

## What makes it different

- **Many repositories in one sidebar.** Onegit scans a parent folder of your projects, and takes repositories you add, clone or create anywhere else.
- **Worktrees, not checkouts.** Opening another worktree switches the window to that folder; Onegit never runs `git checkout` to get there.
- **Nothing happens behind your back.** Onegit writes to a repository only when you ask it to, and it never polls or watches files. The one exception is a remote you mark to fetch when a worktree opens.

Onegit runs on macOS, Windows and Linux, in English and Simplified Chinese. It is free and open source under the MIT license.

## Where to start

1. [Install](install.md) Onegit.
2. [Get started](getting-started.md): fill the sidebar and learn the shortcuts.
3. Organize projects in [the sidebar](sidebar.md) and move between [worktrees](worktrees.md).
4. Review [changes and commit](changes.md), then explore [history](history.md).
5. Keep [branches, remotes and stashes](branches.md) in sync, and [resolve conflicts](conflicts.md) when they stop a merge.
6. Reach for the [repository tools](repository-tools.md): submodules, Git Flow, Git LFS, Pull Requests and statistics.
7. Connect your [terminal, editor and diff tools](external-tools.md), and tune [settings](settings.md).

Building a Git client of your own on NSGo? [Embed the Git view](embedding.md).
