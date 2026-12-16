---
title: Get started
description: Fill the sidebar with your repositories, open one and learn the shortcuts.
group: Get started
order: 3
---

Point Onegit at the folder holding your projects, pick a repository in the sidebar, and its worktree opens on the right.

## Choose a parent folder

1. Press `⌘,` (`Ctrl+,` on Windows and Linux) to open Settings.
2. Under **General → Projects**, choose the **Project parent directory**.
3. Close Settings. Onegit scans the folder in the background and lists every repository it finds, keeping the folder structure.

Onegit scans once at startup and when you change the folder. To pick up repositories added later, press **Refresh** in the sidebar header. Repositories inside another repository, such as submodules, are not listed separately.

## Add, clone or create repositories

A parent folder is optional. The **+** button in the sidebar header adds repositories from anywhere:

| Action | What it does |
| --- | --- |
| **Add Existing Repository…** | Adds a repository folder you pick |
| **Clone Repository…** | Clones a remote URL into a folder you choose, with an optional folder name |
| **Initialize Repository…** | Runs `git init` in a folder, with an optional `.gitignore` template |

A folder's menu in the sidebar also offers **Clone Here…** and **Initialize Here…**.

## Open a repository

Select a repository in the sidebar. Onegit opens the worktree you used last, or the repository's main worktree the first time. It shows **Current changes** when the worktree has uncommitted changes, and **All commits** otherwise.

The title bar holds the repository's name, the Fetch, Pull, Push and Stash buttons, buttons to open the worktree in other apps, and the **Repository Actions** menu.

## Quick Launch

Press `⌘P` (`Ctrl+P`) or click **Search…** to open Quick Launch. Type to find:

- any repository in the sidebar by name or path, even in a collapsed group;
- Add, Clone, Initialize, Refresh and Restore Removed Projects;
- your [Custom Commands](external-tools.md#custom-commands) for the current repository;
- the theme, language and parent folder settings.

## Shortcuts

`⌘` is Command on macOS; on Windows and Linux, use `Ctrl` instead. Menus show each action's shortcut beside it.

| Shortcut | Action |
| --- | --- |
| `⌘,` | Open Settings |
| `⌘P` | Open Quick Launch |
| `⌘1` | Show Current changes; again to focus the commit message |
| `⌘2` | Show All commits; again to jump to `HEAD` |
| `⌘0` | Jump to `HEAD` in the commit graph |
| `⌘F` | Find in the commit list |
| `⌘⇧F` | Search history |
| `⌘⇧D` | Expand or collapse the commit details panel |
| `⌘C` / `⌘⇧C` | Copy the selected commits' hashes / full commit info |
| `⌘⇧B` / `⌘⇧G` | New branch / new tag at the selected commit, or at `HEAD` |
| `⌘S` / `⌘⇧S` | Stage / unstage the selected files |
| `⌘⇧D` in a file list | Discard the selected files' changes |
| `⌘↵` / `⌘⇧↵` | Commit / commit and push |
| `⌘↑` / `⌘↓` | Previous / next change in a diff |
| `Esc` | Collapse the commit details panel or close the find bar |
