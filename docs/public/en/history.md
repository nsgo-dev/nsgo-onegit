---
title: History, blame and bisect
description: Browse the commit graph, search history, compare commits, blame files, rewrite commits and find regressions with bisect.
group: Using Onegit
order: 13
---

**All commits** (`⌘2`) shows the repository's commit graph with every branch, tag and stash. Expand the docked bottom details panel from its header row or with `⌘⇧D` to inspect the selected commit's message, files and diffs.

## Find commits

| To | Do |
| --- | --- |
| Find a commit in the list | Press `⌘F` and type; step through matches with the arrows |
| Search all history | Press `⌘⇧F`, then search messages, authors, changed paths or changed content, optionally across all refs |
| Show only some branches or tags | Check **Filter Commits by This Ref** in each one's menu; **Clear** removes the filters |
| Jump to `HEAD` | Press `⌘0` |
| See lost commits | Choose **Show Lost Commits (Reflog)** from the **All commits** entry's menu |

Click a branch, tag or stash in the refs pane to jump to its commit. **Filter branches and tags** at the top of the refs pane narrows the pane itself.

## Read the graph

- Avatars come from the author's GitHub account or Gravatar; without one, initials show.
- A folder marks a branch checked out in a [worktree](worktrees.md).
- Issue numbers in messages, such as `#123`, link to the hosting site. Set your own rules in [Repository Settings](repository-tools.md#repository-settings).
- **Collapse merged commits** folds the commits a merge brought in.
- **Pin Reference** keeps a branch or tag in the **Pinned** list at the top of the refs pane.

## Compare

- Select two commits and choose **Compare Selected Commits…**.
- Choose **Compare to Local Changes** from a commit's menu to compare it with the worktree.

## File history and blame

Choose **File History…** or **Blame…** from a file's menu, in changes or in a commit, and **Folder History…** from a folder's. Blame shows who last changed each line and in which commit. **Reset File to** returns a file to its state at, or before, a commit.

## Act on commits

A commit's menu holds the actions for it:

| Action | What it does |
| --- | --- |
| **Checkout Commit…** | Checks out the commit on a detached `HEAD` |
| **New Branch…** (`⌘⇧B`), **New Tag…** (`⌘⇧G`) | Creates a branch or tag at the commit |
| **Cherry-pick Commit…**, **Revert Commit…** | Applies or undoes the commit on the current branch |
| **Reset '…' to Here…** | Moves the current branch here: soft, mixed or hard |
| **Merge into '…'…**, **Rebase '…' onto Here…** | Merges or rebases the current branch with this commit |
| **Save as Patch…** | Writes the commit to a `.patch` file |
| **Copy** | Copies the hash, short hash, message, full info or the commit's web address |

Select several commits to cherry-pick, revert, squash or save them as patches together.

## Rewrite commits

For commits on the current branch:

- **Reword…**, **Edit…**, **Squash into Parent…**, **Fixup into Parent…** and **Drop…** rewrite one commit.
- **Edit Commit Message…** changes the latest commit's message without touching staged files.
- **Interactively Rebase '…' to Here…** opens a list of the commits to rebase. Pick, reword, edit, squash, fixup or drop each one, and move commits up or down, before it runs.

Onegit stops at conflicts like Git does; see [Conflicts](conflicts.md).

## Bisect

Bisect finds the commit that introduced a bug by testing commits between a good one and a bad one.

1. Select a commit that has the bug and choose **Start Bisect…** from the **Repository Actions** menu. Onegit marks it bad.
2. Mark a commit without the bug as good from its **Bisect** submenu.
3. Git checks out a commit halfway between. Test it, then press **Good**, **Bad** or **Skip** in the banner.
4. Repeat until Git names the first bad commit, then press **Reset** to return to where you started.

Marked commits carry good and bad labels in the graph while bisect runs.
