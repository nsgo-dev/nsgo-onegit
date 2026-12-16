---
title: Settings and data
description: Language, theme and the project folder, and where Onegit keeps its data.
group: Tools and settings
order: 22
---

Open Settings with `⌘,` (`Ctrl+,` on Windows and Linux), or the gear at the bottom of the sidebar. Changes apply at once and are saved automatically. The search field at the top finds any setting.

## Settings

| Category | Settings |
| --- | --- |
| **General** | **Language**: System, English or Simplified Chinese; the **Project parent directory** to scan |
| **Tools** | The terminal and editor to open worktrees in, and the external diff and merge tools ([External tools](external-tools.md)) |
| **Appearance** | **Theme**: Light, Dark or System; also in the theme menu at the bottom of the sidebar |
| **Custom Commands** | Your [Custom Commands](external-tools.md#custom-commands) |

Settings for one repository, such as its Git identity and issue links, are in [Repository Settings](repository-tools.md#repository-settings).

## Where data lives

Onegit keeps its files in `.onegit` in your home folder: `~/.onegit` on macOS and Linux, `%USERPROFILE%\.onegit` on Windows.

| File | Holds |
| --- | --- |
| `config.yaml` | Your settings |
| `state.yaml` | The sidebar, its groups and icons, added and removed repositories, the window's size, the last repository and worktree, layout choices, pinned refs, commit message drafts, issue tracker rules and auto-fetch remotes |
| `custom_commands.yaml` | Your Custom Commands |
| `avatars/` | Cached pictures of commit authors |

- Files are written whole, so a crash never leaves one half-written.
- Ahead and behind counts, the Activity Log and everything read from Git stay in memory and are read again on the next start.
- To start over, quit Onegit and delete the folder. Your repositories are untouched.

## What Onegit sends over the network

Onegit itself only downloads authors' avatars, from GitHub and Gravatar. Everything else is Git and the tools you use: fetches, pulls and pushes to your remotes, and the GitHub or GitLab CLI for Pull Requests.
