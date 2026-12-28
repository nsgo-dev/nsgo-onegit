---
title: Install
description: Build Onegit from source and the tools it uses at runtime.
group: Get started
order: 2
---

Onegit has no downloadable release yet. Versions are tagged in the repository, but no installers are published, so you build it from source.

## Build from source

On a Mac with [Go](https://go.dev/dl/) 1.27.5 or later and Xcode, clone the repository and build:

```sh
git clone https://github.com/nsgo-dev/nsgo-onegit.git
cd nsgo-onegit
GOWORK=off go tool nsgo build -sign - apps/onegit
```

`-sign -` signs the macOS app ad hoc; without it the app stays unsigned. The build writes installers for macOS (Apple silicon and Intel), Windows and Linux (x64 and Arm64) into `apps/onegit/dist/releases`:

| System | Installer |
| --- | --- |
| macOS | `.dmg` disk image |
| Windows | `-setup.exe` installer |
| Linux | `.deb` and Arch packages, and an `.AppImage` |

The [NSGo](https://nsgo.dev/docs/) command line comes with the repository as a Go tool, so there is nothing else to install.

## What Onegit needs

| Tool | Needed for |
| --- | --- |
| [Git](https://git-scm.com/) | Everything. Onegit runs `git` from your `PATH`, then from `/opt/homebrew/bin` and `/usr/local/bin`, so an app opened from the Finder still finds Homebrew's Git |
| [GitHub CLI](https://cli.github.com/) (`gh`), signed in | Listing and creating GitHub Pull Requests, and publishing a repository without remotes to GitHub |
| [GitLab CLI](https://gitlab.com/gitlab-org/cli) (`glab`) | Listing and creating GitLab Merge Requests |
| [Git LFS](https://git-lfs.com/) (`git-lfs`) | The Git LFS tool |

Without a hosting CLI, Pull Request actions open the hosting site in your browser instead.

## Update

Pull the repository and build again. Your settings and projects live outside the app, so they carry over ([where data lives](settings.md#where-data-lives)).
