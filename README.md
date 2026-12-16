<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <img src=".github/banner/en-light.webp" alt="Onegit: worktree-centered native Git client for multi-repo workflows" width="100%">
  </picture>
</p>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://nsgo.dev/onegit/"><img alt="Website" src="https://img.shields.io/badge/Website-nsgo.dev%2Fonegit-0969da"></a>
  <a href="https://nsgo.dev/onegit/docs/"><img alt="Docs" src="https://img.shields.io/badge/Docs-nsgo.dev%2Fonegit%2Fdocs-0969da"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="Blog" src="https://img.shields.io/badge/Blog-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub Sponsors" src="https://img.shields.io/badge/GitHub%20Sponsors-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  Onegit is a worktree-centered native Git client that gathers many repositories in one window. It pairs a unified multi-repository sidebar and in-place worktree switching with full Fork-aligned Git workflows.
</p>

<p align="center">
  <img src="docs/images/screenshot.jpg" alt="Onegit showing a project's commit graph with a commit menu open">
</p>

## Features

- **Unified multi-repo sidebar:** scan a parent directory or add, clone and initialize repositories, organize them into pinned or dragged groups with icons, see ahead/behind counts and jump with Quick Launch.
- **Worktree-centered workflow:** switch worktrees in place without `git checkout`, open the active worktree in your file manager, terminal or editor, and run external diff/merge tools or Custom Commands.
- **Changes & diffs:** review tree or flat file lists with inline, side-by-side or image swipe diffs, stage or discard lines, manage `.gitignore` and patches, and commit with templates and drafts.
- **History, refs & conflicts:** browse the commit graph with ref filtering, history search, reflog, blame, interactive rebase, Git Bisect and a 3-way conflict resolver.
- **Repository tools:** manage branches, tags, remotes, stashes, submodules, Git Flow, Git LFS, Pull Requests, Repository Statistics and an Activity Log.
- **Explicit writes & zero polling:** every Git write runs only on user action (except remotes set to auto-fetch when opening a worktree), with no background polling.

## Run

Onegit has no downloadable release yet. Versions are tagged, but no installers are published, so build it from source as described in [Development](#development). Git must be on `PATH` at runtime.

## Getting started

1. Open Settings with `⌘,` to pick a parent directory, or click `+` in the sidebar to add, clone or initialize a repository.
2. Wait for the background scan to populate the sidebar, or press `⌘P` for Quick Launch.
3. Select a project; to switch to another worktree in place, double-click a branch checked out there (marked with a folder in the graph).
4. Use `⌘1` for Current changes, `⌘2` for All commits, or the title bar for sync and the Repository Actions menu.

The [user guide](https://nsgo.dev/onegit/docs/) covers every feature, shortcut and setting.

## Development

Requirements: macOS, Go 1.27.5 or later, and Xcode. The [NSGo](https://github.com/nsgo-dev/nsgo) CLI is a Go tool dependency in [go.mod](go.mod), so no global install is needed.

Run from the repository root:

```sh
GOWORK=off go mod download
GOWORK=off go tool nsgo dev apps/onegit
```

`go tool nsgo dev apps/onegit` runs Onegit and reloads it after code changes.

Format, check, test and build:

```sh
gofmt -l .
GOWORK=off go tool nsgo check apps/onegit
GOWORK=off go tool nsgo test
GOWORK=off go test -race ./...
GOWORK=off go tool nsgo build apps/onegit
```

Tests are headless and never open windows or native dialogs. The directory, icon and save pickers, the look of each screen, packaging and the app icon need manual review.

`go tool nsgo build apps/onegit` makes every target [apps/onegit/nsgo.yaml](apps/onegit/nsgo.yaml) lists: macOS for Apple silicon and Intel, Windows and Linux for x64 and Arm64. Installers land in `apps/onegit/dist/releases`: disk images, Windows installers, Debian and Arch packages and AppImages.

Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code, and [AGENTS.md](AGENTS.md) for working rules. Release history lives on [GitHub Releases](https://github.com/nsgo-dev/nsgo-onegit/releases); unreleased change notes live in [changelog.d/](changelog.d/README.md).

## License

[MIT](LICENSE) © 2026 ONEO.
