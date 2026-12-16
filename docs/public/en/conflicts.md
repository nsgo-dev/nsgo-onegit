---
title: Conflicts
description: Finish or abort a merge, rebase, cherry-pick or revert that stopped at conflicts.
group: Using Onegit
order: 15
---

When a merge, rebase, cherry-pick, revert, squash or patch stops, a banner above the worktree names the operation and counts the conflicts left. **Continue** carries on once none remain; **Abort** returns to where you started, after asking.

## Resolve a file

Conflicted files are listed with the changes. A conflicted file's **Resolve Conflict** menu offers:

| Action | What it does |
| --- | --- |
| **Resolve Conflicts…** | Opens the 3-way resolver |
| **Use Ours** / **Use Theirs** | Takes one side for the whole file and stages it |
| **Mark as Resolved** | Stages the file as it is, after you fixed it in an editor |
| **Open in External Merge Tool** | Opens your [merge tool](external-tools.md#diff-and-merge-tools) |

## Use the resolver

The resolver shows each conflict with both sides and the result below.

1. For each conflict, choose **Use Ours**, **Use Theirs** or **Use Both**, or take one side everywhere with **All Ours** or **All Theirs**.
2. Check the result.
3. Press **Save & Stage** to write the file and mark it resolved.

Nothing is written until you press **Save & Stage**. When every conflict is resolved, press **Continue** in the banner.

## External merge tools

When you resolve in an external merge tool, Onegit gives it the base, your side and their side, and the tool saves its result into the file itself. Onegit rereads the worktree after the tool closes. Mark the file resolved, or stage it, when you are done.
