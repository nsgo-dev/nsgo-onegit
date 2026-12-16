---
title: Changes and commits
description: Review a worktree's changes, stage files or lines, and commit.
group: Using Onegit
order: 12
---

**Current changes** (`⌘1`) shows what changed in the worktree: unstaged files on top, staged files below, the selected file's diff beside them and the commit message at the bottom.

## Stage and unstage

- Double-click a file, or press `⌘S` / `⌘⇧S`, to stage or unstage the selected files.
- Select lines in a diff and choose **Stage Selected Lines** or **Unstage Selected Lines** from its menu to stage part of a file.
- **Stage All Changes** and **Unstage All Changes** sit in each list's menu, and in the **Current changes** entry's menu in the refs pane.

## Read diffs

The diff's menu changes how it reads:

| Option | Choices |
| --- | --- |
| Layout | **Inline Diff** or **Side-by-Side Diff** |
| Context | 3, 6 or 12 lines around each change, or the full file |
| Whitespace | **Ignore Whitespace** hides whitespace-only changes |
| Wrapping | **Wrap lines** |

`⌘↑` and `⌘↓` jump between changes. Images compare before and after side by side, or with a draggable **Swipe** curtain. **Flat File List** shows paths instead of a folder tree. Onegit remembers these choices.

## Discard changes

Discarding cannot be undone, so Onegit asks first.

- **Discard Changes…** (`⌘⇧D`) returns the selected files to their staged version.
- **Discard All Changes…** does so for every unstaged file.
- **Discard This Change** and **Discard These Lines**, in a diff's menu, discard part of a file.

## Commit

1. Write the message. The counter beside it warns when the first line passes 50 characters, and more strongly past 72.
2. Press **Commit** (`⌘↵`), or **Commit & Push** (`⌘⇧↵`) to push right after.

- **Amend last commit** rewrites the latest commit with the staged changes, starting from its message.
- **Recent Commit Messages** fills in a message you used before.
- A repository's `commit.template` fills an empty message.
- The message you are typing is kept for each worktree, even across restarts.

## More file actions

A changed file's menu also offers:

| Action | What it does |
| --- | --- |
| **Stash {n} Files…** | Saves only the selected files to a new stash |
| **Ignore** | Adds the file, its extension, its folder or a custom pattern to `.gitignore`, or opens **Edit .gitignore** |
| **Stop Tracking…** | Removes files from Git's index while keeping them on disk |
| **Delete {n} Files…** | Deletes untracked files |
| **File History…**, **Blame…** | Opens the file's [history or blame](history.md#file-history-and-blame) |
| **Open in External Diff Tool** | Compares in your [diff tool](external-tools.md#diff-and-merge-tools) |
| Open, reveal and copy | Opens the file or its folder, shows it in the file manager, or copies its relative or full path |

## Patches

- **Save Unstaged Changes as Patch…** and **Save Staged Changes as Patch…** write a `.patch` file; commits and stashes can be saved the same way from their menus.
- **Apply Patch…** applies a patch from a file or from text you paste. Onegit checks first whether it applies cleanly, and can apply with a 3-way merge.
