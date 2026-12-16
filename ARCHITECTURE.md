# Onegit architecture

Onegit is a single Go module, `github.com/nsgo-dev/nsgo-onegit`, at the repository root built on [NSGo](https://github.com/nsgo-dev/nsgo). The app lives in `apps/onegit`; its Git view is a public package other NSGo apps embed. Onegit combines a multi-repository sidebar, a worktree-centered repository page and settings with persisted state. All Git access runs through `git` on `PATH`; optional hosting CLIs (`gh`, `glab`) power repository creation and Pull/Merge Requests, with web fallbacks for other hosts.

## Code map

| Path | Responsibility |
| --- | --- |
| `apps/onegit/main.go` | NSGo startup and main window options |
| `apps/onegit/settings*.go` | Settings dialog, `config.yaml` preferences, external tools, theme, language and app menu |
| `apps/onegit/customcmd_ui.go` | Custom Commands settings, Fork JSON import, input prompt and output dialogs |
| `apps/onegit/localization.go` | UI strings keyed by Chinese text, with English translations |
| `apps/onegit/commands.go` | Quick Launch (`⌘P`) command palette data and actions |
| `apps/onegit/projects*.go`, `groups.go`, `state.go` | Scanning, manual add/clone/init, sidebar tree, tracking counts, groups, icons, removal and state |
| `apps/onegit/worktrees*.go` | Worktree listing and active worktree selection |
| `apps/onegit/repository_ui.go`, `launchers_ui.go` | Window root, repository page, title bar, launchers and view integration hooks |
| `apps/onegit/internal/launchers/` | File managers, terminals and editors: catalog, detection and opening a directory |
| `apps/onegit/internal/customcmd/` | Custom Commands model, persistence, Fork JSON importer, expansion and runner |
| `apps/onegit/internal/exttools/` | External diff/merge tool catalog, detection, arg templates and temp-file staging |
| `apps/onegit/assets/`, `apps/onegit/nsgo.yaml` | App icons, metadata and packaging targets (`apps/onegit/dist/`) |
| `gitview/` | Embeddable Git view: sync toolbar, refs pane, changes, commit graph, conflict resolver, tools and Git CLI |
| `gitview/host/` | The repository host interface, its local implementation and target-OS path functions |
| `gitview/gitflow/` | Pure-Go Git Flow engine over the `git` CLI |
| `gitview/gitlfs/` | Git LFS detection, tracked patterns, file status, locks and sync |
| `gitview/gitstats/` | Streaming `git log` repository statistics and benchmark runner |
| `gitview/hosting/` | Remote URL parsing, PR/MR CLI client with web fallback and issue link rules |
| `docs/public/` | User guides in English and Chinese, published at [nsgo.dev/onegit/docs](https://nsgo.dev/onegit/docs/) from `main` |

## Boundaries

- NSGo's `ui` and `base/commitgraph` provide the window shell, components, dialogs and revision graph under the Warm Dusk theme; Onegit owns application state, persistence and background work.
- Components hold Onegit state in plain Go values plus a change counter (`invalidate`) and read it in bindings or keyed regions, so active text inputs keep their state across updates.
- Menus are native platform popup menus, built from current state when opened.
- The worktree is the unit of context. Branch and working tree state belong to a worktree, never to the repository as a whole.
- Selecting a worktree changes what Onegit reads; it never runs `git checkout` or `git switch`.
- Git write commands run only on explicit user actions. The sole exception is fetching a remote the user marked for auto-fetch when opening a worktree.
- Status and sidebar tracking counts refresh on load, scan, switch, write or manual refresh; Onegit never polls or watches files.
- Git and CLI calls run off the engine goroutine with a clean Git environment. Results return through `Scope.Post` and drop if the active project or worktree changed meanwhile.
- The sidebar merges the scanned parent directory tree with manually added repositories, excluding removed projects, without inferring links to worktrees outside the parent directory.
- Confirmed missing paths leave the cache on the next scan without touching disk; permission errors, Git errors and missing parent directories keep cached entries.
- Projects switch via the sidebar, Quick Launch or Open Submodule; worktrees switch from the view's branches and commits checked out in them.
- Empty states stay blank with no welcome or placeholder text; errors are always shown.

## Core flows

**Startup.** Onegit restores cached and manually added projects, scans the parent directory in the background, and queries visible repositories' ahead/behind counts in a bounded worker pool. Scan results merge by path while preserving expansion changes. See [Project discovery](docs/architecture/project-discovery.md).

**Opening a project.** Selecting a repository lists all of its worktrees, including those outside the parent directory, then loads changes, commits, refs, submodules, Git Flow/LFS status and hosting metadata for the selected worktree. See [Repository page](docs/architecture/repository-page.md).

**User Git actions.** The Git view serializes write actions per worktree off-engine, streams output into the in-memory Activity Log with cancellation, surfaces failures as toasts, and reloads the worktree and sidebar tracking count on completion. See [Git view](docs/architecture/git-view.md).

## Data and state

Persistent files live in `~/.onegit/` (also NSGo's data directory): `config.yaml` for preferences, `state.yaml` for UI and view state, and `custom_commands.yaml` for Custom Commands.

- All three files write atomically: temporary file in the same directory, sync, then rename into place.
- In-memory values update only after a successful write; load and save errors surface in the UI.
- At startup, an earlier `~/.oneo/onegit` directory moves to `~/.onegit` if the new path does not exist, and a missing `config.yaml` imports once from legacy `Onegit/settings.json` (leaving the legacy file intact).
- Commit author avatars download from GitHub or Gravatar and cache in `~/.onegit/avatars/`.
- Sidebar ahead/behind counts, hosting metadata cache, Activity Log entries, worktree lists and Git data stay in memory and are never persisted.

## Verification

Tests run headlessly against temporary Git repositories with `nsgotest` and injected CLIs, launchers and pickers, never touching `~/.onegit/` or opening native windows. They cover the app's persistence, sidebar, Quick Launch, tools and worktree switching, and the Git view.

Manual review is still required for native file, directory, icon and save pickers, visual layout across screens, packaging and the app icon on each platform.

## Subjects

| Document | When to read |
| --- | --- |
| [Project discovery](docs/architecture/project-discovery.md) | Changing scanning, manual repositories, tracking counts, sidebar groups, icons or Quick Launch |
| [Repository page](docs/architecture/repository-page.md) | Changing worktree switching, the title bar, launchers, external tools or Custom Commands |
| [Git view](docs/architecture/git-view.md) | Changing `gitview`, its embedding contract or its repository host |
