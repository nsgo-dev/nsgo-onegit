---
title: Branches, remotes and stashes
description: Fetch, pull and push, work with branches and tags, manage remotes and stashes.
group: Using Onegit
order: 14
---

The refs pane on the left lists **Branches**, **Remote branches**, **Tags**, **Stashes** and **Submodules**. Right-click any of them, or its heading, for its actions.

## Fetch, pull and push

The four buttons in the title bar work on the current branch. Each opens a dialog, and its tooltip says what it would do, such as how many commits a pull brings in.

| Button | Options |
| --- | --- |
| **Fetch** | One remote or all remotes |
| **Pull** | Rebase instead of merge; stash local changes first and reapply them after |
| **Push** | The remote branch to push to, all tags, force push |
| **Stash** | A message; include untracked files |

A branch no remote has yet shows how many commits pushing would publish. A repository without remotes can be published to GitHub with **Create and Push**, which needs the [GitHub CLI](install.md#what-onegit-needs) signed in.

## Check out branches

Double-click a branch, tag or commit to check it out, or choose **Checkout…** from its menu. When the worktree has local changes, choose to keep them, stash and reapply them, or discard them.

Double-clicking a branch checked out in another worktree opens that [worktree](worktrees.md) instead.

## Merge and rebase

From a branch's menu:

- **Merge into '…'…** merges it into the current branch: fast-forward when possible, always with a merge commit, squashed, or staged without committing.
- **Rebase '…' on '…'…** rebases the current branch onto it. Onegit checks first whether the rebase will conflict, and can update branches stacked on the current one.
- **Interactively Rebase '…' onto '…'…** lets you rewrite commits on the way ([Rewrite commits](history.md#rewrite-commits)).
- **Fast-Forward to '…'** moves a branch that is only behind its upstream.

A merge or rebase that stops shows a banner with **Continue** and **Abort**; see [Conflicts](conflicts.md).

## Branches and tags

| Action | Where |
| --- | --- |
| **New Branch…** (`⌘⇧B`), **New Tag…** (`⌘⇧G`) | A branch's, tag's or commit's menu; a message makes an annotated tag |
| **Rename…**, **Delete…** | A branch's or tag's menu; deleting can also delete the remote branch or tag |
| **Push Tag** | A tag's menu |
| Push or delete several at once | **Push Multiple Branches…** and **Delete Multiple Branches…** in the **Branches** heading's menu, and the same for tags |
| **Select Stale Local Branches** | The **Branches** heading's menu: branches without commits for 90 days, except those checked out in a worktree |
| Sort by name or by latest commit, hide tags or stashes | The **Branches** and **Tags** headings' menus |

Deleting a branch with commits that are not in its upstream, or in the current branch, warns that they may be lost and asks you to confirm.

## Remotes

The **Remote branches** heading's menu has **Add New Remote…** and **Fetch All Remotes**. Each remote is a folder under it, and its menu has:

- **Fetch '…'** and **Prune '…'**, which removes remote branches that no longer exist;
- **Edit '…'…** to rename it or change its address, and **Delete '…'…**;
- **Fetch '…' Automatically**, to fetch it whenever one of the repository's [worktrees opens](worktrees.md#fetch-when-a-worktree-opens);
- copying its name or address, and opening it on its hosting site.

## Stashes

| To | Do |
| --- | --- |
| Save a stash | **Stash** in the title bar; or stash only staged changes, or only selected files, from the changes lists |
| Apply a stash | Double-click it, or **Apply Stash…**, optionally deleting it after; it stays if applying conflicts |
| Pop the latest | **Pop Latest Stash** in the **Stashes** heading's menu |
| Turn it into a branch | **Create Branch from Stash…** |
| Rename, delete or clear all | A stash's menu, or **Clear All Stashes…** in the heading's menu |

Select a stash to see its files and diffs. A file's menu there has **Apply File from Stash**.
