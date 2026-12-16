---
title: Sidebar and groups
description: Organize repositories into pinned and custom groups, give them icons and see what needs syncing.
group: Using Onegit
order: 10
---

The sidebar lists every repository Onegit knows, in collapsible groups: **Pinned** first, then your own groups, then **Ungrouped Projects**.

## Read the sidebar

- **Ungrouped Projects** keeps the folder structure of your parent folder, plus repositories you added from elsewhere.
- **Pinned** and your own groups list repositories flat, sorted by name.
- `↑2 ↓5` beside a repository counts the commits its current branch is ahead of and behind its upstream, as of the last fetch.
- A repository whose folder is gone shows as missing until the next scan confirms it and drops it.

The counts refresh at startup, after a scan, when you switch repositories or worktrees, after Git actions in Onegit, and when you press **Refresh**. They never update on a timer. To bring in new remote commits, fetch.

## Pin and group repositories

| To | Do |
| --- | --- |
| Pin a repository | Choose **Pin** from its menu, or drag it onto **Pinned** |
| Create a group | Choose **New Group…** from a group heading's menu or from **+**, or **Move to Group → New Group…** from a repository's menu |
| Move a repository | Drag it onto a group, or choose **Move to Group** from its menu |
| Reorder groups | Drag a group heading; **Pinned** stays first |
| Rename or delete a group | Use the group heading's menu |

Pinning keeps a repository's group, so unpinning returns it there. Deleting a group moves its repositories back to **Ungrouped Projects**. Groups are kept for each parent folder.

## Fetch from the sidebar

- **Fetch** in a repository's menu fetches it without opening it.
- **Fetch All** in a group heading's menu fetches every repository in that group.
- **Refresh Status** in a repository's menu rereads its ahead and behind counts.

## Icons

A repository's menu sets its **Icon**: choose an image (PNG, JPEG, GIF, WebP, BMP or SVG) or an emoji, or reset it to the default tile. Onegit remembers the image's path, so keep the file where it is.

## Remove and restore

**Remove Project** hides a repository from the sidebar and Quick Launch; its files stay on disk. Choose **Undo** in the notice that follows, or later **Restore Removed Projects** from the **Ungrouped Projects** heading or Quick Launch.

## Open folders and repositories elsewhere

A repository's menu opens it in your file manager, terminal or editor, copies its path, opens its hosting page, and runs its [Custom Commands](external-tools.md#custom-commands). A folder's menu opens the folder, copies its path, and clones or initializes a repository inside it.

The sidebar can be resized by dragging its edge, and hidden with its toggle. The theme menu sits at its bottom.
