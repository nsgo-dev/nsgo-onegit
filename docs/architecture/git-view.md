# Git view

`gitview` (import path `github.com/nsgo-dev/nsgo-onegit/gitview`) is an embeddable NSGo component showing one Git worktree at a time. Onegit is one host; other NSGo apps, such as Heron, embed it too. The host owns the window, where the toolbar goes, persistence and navigation between repositories; `gitview` owns its toolbar, utility menu, refs pane, content views, dialogs and Git operations.

## Embedding contract

The view never reaches into its host's state, storage, theme or window layout. Everything it needs crosses `Options` or the methods below, so a host needs only `Options.Dispatch` and a worktree path to show a working view.

- **Lifecycle:** `New(Options)` creates a view showing nothing. `Bind` attaches it to a long-lived engine scope that outlives every place it shows, such as the window's; `Node` builds the view once and fills the space it is given. `SetPath` shows a worktree (empty clears it), `Reload` rereads after changes the host knows about, since the view never polls, and `Close` drops pending results and temporary files when the host discards it.
- **Toolbar:** `ToolbarCompact` (Fetch, Pull, Push, Stash) and `ToolbarUtilities` (Activity indicator and Repository Actions menu) are separate nodes the host places, typically in its title bar. Its `compact` callback collapses the labels to icons for narrow windows. `DialogInset` keeps dialogs below that bar.
- **Persistence:** `State` restores remembered layout and choices and `OnState` hands back each change; the host decides where to store it (`State` has YAML and JSON tags). `Options.RefsWidth` and `OnRefsWidth` instead let the host own the refs pane's width, such as to share it live between windows. The view itself writes only its avatar cache in `AvatarDir` and temporary files.
- **Writes:** `OnWrite(op, path)` reports every finished Git write, failed or not, so the host can refresh what it shows around the view; `OpWorktree` means the repository's worktrees changed.
- **Look and language:** colors come from the host's NSGo theme (`ui.ColorsOf`, light or dark), and strings from `Options.Language` (a `zh` tag picks Chinese, anything else English), changeable later with `SetLanguage`.
- **Optional hooks:** file and URL openers, editors and terminals, `OpenWorktree`, `OpenRepository`, patch pickers, external diff/merge tools, Custom Commands and `Toaster` are optional. A nil hook hides its actions or falls back to NSGo's platform behavior.
- **Test seams:** the LFS runner and hosting PR client factory are injectable so tests run against temporary repositories without network calls or real CLIs.

## Repository host

`Options.Host` (package `gitview/host`) is the machine holding the repositories, which may differ from the one the embedding app runs on. Every `git`, `git-lfs`, `gh` and `glab` run and every worktree file access of the view and its subpackages goes through it, so an embedding app can show repositories on a server it reaches only over its own protocol. Nil is `host.Local`, this machine.

- **Shape:** every method takes a `context` the view cancels and plain data, so the interface maps onto an RPC; program output streams to writers so a long command can be followed and cancelled mid-run.
- **Paths:** paths are the host's, in its syntax, even when it runs another OS than the embedding app. The view builds them with `host.Join`, `host.Dir` and their siblings for the reported OS, never `path/filepath`, and hands them unchanged to `OpenWorktree`, `OpenFile`, `RevealFile`, editors and terminals.
- **Environment:** the host owns the base environment and should leave out inherited `GIT_*` variables, as `host.Local` does unless given `Env`; the view only adds variables such as `GIT_TERMINAL_PROMPT=0` and its interactive rebase editors.
- **Scripts:** interactive rebase writes its sequence and message editor scripts to a host temporary directory, removed afterwards, and git runs them with `sh`, as Git for Windows does too.
- **What stays local:** the avatar cache, temporary copies of files from commits and stashes for `OpenFile`, editors and external diff/merge tools, clipboard and URL opening stay on the embedding app's machine behind their optional hooks.

`host.Local` keeps Onegit's behavior: a clean Git environment, programs found on `PATH` or where Homebrew installs them, and no console windows on Windows. The view's tests drive it through a fake Windows host that maps a virtual root onto a temporary repository.

## Layout and core interactions

The view splits into a refs pane on the left and a content area on the right, paired with two title-bar pieces exported to the host: `ToolbarCompact` (Fetch, Pull, Push, Stash with narrow-window icon collapse) and `ToolbarUtilities` (contextual Activity indicator plus the unified Repository Actions menu).

- **Refs pane:** groups Current changes, All commits, optional Pull Requests and Git LFS entries, Pinned refs, Branches, Remotes, Tags, Stashes and Submodules. Branch and tag headings control sorting, hiding and graph filtering.
- **Worktrees:** the refs pane has no worktree list; the graph marks branches checked out in a worktree with a folder instead. A branch checked out in another worktree, or a commit another worktree has detached at, carries that worktree's actions (open, lock, remove, copy path) in its menu; the Branches heading adds and prunes worktrees.
- **Navigation rule:** double-clicking a branch checked out in another worktree, or choosing Open Worktree, delegates to `OpenWorktree` rather than running `git checkout`. Double-clicking other refs or commits opens checkout; double-clicking a stash opens apply.
- **Changes and diffs:** splits unstaged and staged files with tree/flat lists, inline/split/swipe diffs, line/hunk staging and discard, `.gitignore` rules, patch checks and per-worktree commit drafts.
- **History and inspection:** renders the revision graph or reflog via `base/commitgraph` with avatars, bisect pills, Quick Find, history search, ref filtering, file history/blame, compare views and clickable issue links.
- **Operations and conflicts:** stopped merges, rebases, cherry-picks, reverts, squashes and Git Bisect show a top banner with continue/abort actions. Interactive rebase reorders commits before running; conflicts open a 3-way resolver or external merge tool.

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
- Writes execute only from explicit user actions, except remotes configured to auto-fetch when opening a worktree. Conflict resolution and external merges save or stage changes only on explicit confirmation.
- The view never polls, watches files or checks out branches on its own.
