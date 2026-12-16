---
title: Worktrees
description: Switch between a repository's worktrees in place, and add, lock or remove them.
group: Using Onegit
order: 11
---

A Git worktree is a second folder checked out from the same repository, each on its own branch. Onegit treats the worktree as the thing you work in: changes, the current branch and commits in progress belong to one worktree, and the window shows one worktree at a time.

## Switch worktrees

In the commit graph, a folder beside a branch marks a branch checked out in a worktree. Double-click a branch checked out in another worktree, or choose **Open '…' Worktree** from its menu, and the window switches to that worktree.

- Switching only changes which folder Onegit shows. It never runs `git checkout` or `git switch`, and no worktree's files change.
- Onegit lists every worktree Git reports, including those outside your parent folder.
- Each repository remembers the worktree you used last.

A commit that another worktree has checked out on a detached `HEAD` carries the same actions in its menu.

## Add a worktree

1. Choose **Checkout as Worktree…** from a local or remote branch's menu, or **Add Worktree…** from the **Branches** heading's menu.
2. Choose the new worktree's folder.
3. Press **Create Worktree**.

Your current worktree stays as it is.

## Manage worktrees

The menu of a branch or commit checked out in another worktree has a **Worktree '…'** submenu:

| Action | What it does |
| --- | --- |
| **Lock Worktree** / **Unlock Worktree** | Stops or allows Git pruning, moving or removing it, such as for a worktree on a removable drive |
| **Remove Worktree…** | Deletes the worktree's folder and its record; uncommitted changes need **Force remove** |
| **Copy Worktree Path** | Copies its folder's path |
| **Open Folder**, **Open in Terminal**, **Open in External Editor** | Opens its folder in your file manager or configured apps |

**Prune Worktrees** in the **Branches** heading's menu clears records of worktrees whose folders are gone. Deleting a branch checked out in another worktree offers to delete that worktree too.

## Fetch when a worktree opens

A remote's menu has **Fetch '…' Automatically**. With it on, Onegit fetches that remote each time you open one of the repository's worktrees. This is the only Git command Onegit runs without you pressing something.
