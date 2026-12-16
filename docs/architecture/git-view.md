# Git view

`gitview` (import path `github.com/nsgo-dev/nsgo-onegit/gitview`) is an embeddable NSGo component showing one Git worktree at a time. Onegit is one host; other NSGo apps, such as Heron, embed it too. The host owns the window, where the toolbar goes, persistence and navigation between repositories; `gitview` owns its toolbar, utility menu, refs pane, content views, dialogs and Git operations.

## Embedding contract

How an app embeds the view is in the public [Embed the Git view](../public/en/embedding.md) guide. Changes to `gitview` keep these rules, which that guide relies on:

- **Nothing reaches into the host.** The view never touches its host's state, storage, theme or window layout; everything crosses `Options` or exported methods, so `Options.Dispatch` and a worktree path are enough for a working view.
- **New host needs are optional hooks.** A nil hook hides its actions or falls back to NSGo's platform behavior, so existing hosts keep working.
- **The host owns persistence.** `State` and `OnState` carry every remembered choice; `RefsWidth` and `OnRefsWidth` let a host own the refs pane's width, such as to share it between windows. The view itself writes only its avatar cache and temporary files.
- **Every write is reported.** `OnWrite(op, path)` fires after each finished Git write, failed or not; `OpWorktree` means the repository's worktrees changed.
- **The view never polls.** The host calls `Reload` after changes it knows about, and `Close` drops pending results and temporary files.
- **Tests need no network.** The LFS runner and the hosting PR client factory are injectable, so tests run against temporary repositories without real CLIs.

## Repository host

`Options.Host` (package `gitview/host`) is the machine holding the repositories, which may differ from the one the embedding app runs on. Every `git`, `git-lfs`, `gh` and `glab` run and every worktree file access of the view and its subpackages goes through it, so an embedding app can show repositories on a server it reaches only over its own protocol. Nil is `host.Local`, this machine.

- **Shape:** every method takes a `context` the view cancels and plain data, so the interface maps onto an RPC; program output streams to writers so a long command can be followed and cancelled mid-run.
- **Paths:** paths are the host's, in its syntax, even when it runs another OS than the embedding app. The view builds them with `host.Join` and its siblings for the reported OS, never `path/filepath`.
- **Hooks get host paths:** `OpenWorktree`, `OpenFile`, `RevealFile`, editors and terminals receive them unchanged.
- **Environment:** the host owns the base environment and should leave out inherited `GIT_*` variables, as `host.Local` does unless given `Env`; the view only adds variables such as `GIT_TERMINAL_PROMPT=0` and its interactive rebase editors.
- **Scripts:** interactive rebase writes its sequence and message editor scripts to a host temporary directory, removed afterwards, and git runs them with `sh`, as Git for Windows does too.
- **What stays local:** the avatar cache, temporary copies of files from commits and stashes for `OpenFile`, editors and external diff/merge tools, clipboard and URL opening stay on the embedding app's machine behind their optional hooks.

`host.Local` keeps Onegit's behavior: a clean Git environment, programs found on `PATH` or where Homebrew installs them, and no console windows on Windows. The view's tests drive it through a fake Windows host that maps a virtual root onto a temporary repository.

## Layout and core interactions

The view splits into a refs pane and a content area showing current changes, the commit graph or a comparison. What each offers is in the [user guide](../public/en/index.md); these rules shape it:

- **Worktrees live on the graph.** The refs pane has no worktree list. The graph marks branches checked out in a worktree with a folder, and their menus, or those of commits another worktree has detached at, carry that worktree's actions.
- **Navigation never checks out.** Double-clicking a branch checked out in another worktree, or choosing Open Worktree, delegates to `OpenWorktree`. Double-clicking other refs or commits opens the checkout dialog, and a stash opens apply.
- **Stopped operations stay visible.** A stopped merge, rebase, cherry-pick, revert, squash or patch, or an active Git Bisect, shows a banner with its actions until it ends.
- **Edits wait for confirmation.** Interactive rebase reorders commits in a dialog before running; the conflict resolver and external merges write or stage only when the user confirms.

## Subsystem integration

Specialized features live in UI-free subpackages of `gitview` and plug into its dialogs and menus without leaking UI state back into them:

- `gitview/gitflow` executes Git Flow init and feature/release/hotfix workflows over `git` config and commands.
- `gitview/gitlfs` detects LFS locally without network access and drives tracked patterns, files and lock management.
- `gitview/hosting` parses remote URLs, generates issue tracker links and backs the Pull Requests view through `gh`/`glab` with web fallbacks.
- `gitview/gitstats` aggregates commit statistics and repository benchmarks off-engine.

## Concurrency and safety boundaries

- Components perform no I/O while building. All Git, LFS, hosting CLI and statistics work runs off-engine.
- Every read carries a generation counter so responses for an older path, worktree or reload are silently dropped on arrival.
- Write operations serialize one at a time per worktree and record command output and exit state in an in-memory bounded Activity Log supporting mid-run cancellation.
- Network and background Git commands run with `GIT_TERMINAL_PROMPT=0` so missing credentials fail immediately instead of hanging.
- Writes execute only from explicit user actions, except remotes configured to auto-fetch when opening a worktree.
- The view never polls, watches files or checks out branches on its own.
