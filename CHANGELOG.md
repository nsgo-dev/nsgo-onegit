# Changelog

Release notes for published versions live on [GitHub Releases](https://github.com/nsgo-dev/nsgo-onegit/releases). Unreleased changes are collected in [changelog.d/](changelog.d/README.md).

## [0.2.0] - 2026-12-16

Onegit 0.2.0 lets apps embedding the Git view show repositories on other machines.

### Added

- Run the embedded Git view's commands and worktree file access on an injectable host, so apps can show repositories on other machines. (#4, #7 by @oneo-me)

### Changed

- Breaking: Replace the Git view's `Options.Git` with `Options.Host` and the subpackages' exec runners with host runners. (#4, #7 by @oneo-me)

## [0.1.0] - 2026-12-16

Onegit 0.1.0 is the first release of a worktree-centered native Git client for working across many repositories, whose Git view other NSGo apps can embed.

- Browse and organize Git repositories in one window with background scanning, add/clone/init, groups, icons, tracking counts and Quick Launch.
- Switch repository worktrees in place without checkout and open them in a file manager, terminal, editor or Custom Command.
- Review changes with tree or flat lists, inline, split, swipe or external diffs, partial staging, patches and commit drafts.
- Explore the commit graph with ref filtering, history search, reflog, file history, blame, compare views and issue links.
- Run fetch, pull, push, merge, interactive rebase, stash, reset, cherry-pick, revert and Git Bisect from dialogs and menus.
- Resolve merge conflicts in an interactive 3-way resolver or a configured external merge tool.
- Manage submodules, Git Flow, Git LFS, Pull Requests, Repository Statistics, Repository Settings and a cancellable Activity Log.
- Embed the Git view in other NSGo apps from the `github.com/nsgo-dev/nsgo-onegit/gitview` package. (#3, #5 by @oneo-me)
- Package native Onegit installers for macOS, Windows and Linux.
