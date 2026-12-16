# Repository page

The repository page displays the selected project. Rather than adding a second strip, Onegit embeds controls in the window's title bar: project name on the left, the Git sync pill in the middle, and launchers plus view utilities on the right. The [Git view](git-view.md) fills the content area below. Onegit owns title-bar layout, external integrations and active worktree selection; the view owns its toolbar, utilities and everything below.

## Worktrees

Onegit reads every worktree Git reports for the repository, including worktrees outside the parent directory. The Git view marks branches checked out in a worktree with a folder in the commit graph rather than listing worktrees.

Double-clicking a branch checked out in another worktree, or choosing Open Worktree from its menu, switches the view to that path in place without running `git checkout`. Adding or deleting a worktree rereads the list while keeping the current selection when still valid. Switching projects or worktrees, or closing the window, discards in-flight reads.

## Title bar actions

The center section hosts the view's segmented sync pill (`Fetch`, `Pull`, `Push`, `Stash` with ahead/behind badges), which collapses to compact icon-only segments below the narrow-window threshold while keeping tooltips. Left truncates first so center and right controls never clip.

The right section combines Onegit's launchers with the view's utilities:

- Launchers open the active worktree in the file manager, terminal, editor, hosting page (when detected) or enabled repository-scoped Custom Commands. Startup detects installed tools off-engine; Settings chooses or hides the terminal and editor.
- View utilities show a contextual Activity indicator whenever a Git command is running or the latest command failed, next to the unified Repository Actions menu (Activity Log, Repository Tools and Repository Settings).
- Launcher failures surface as toasts.

## External diff and merge tools

Settings → Tools configures optional external diff and 3-way merge tools via `apps/onegit/internal/exttools`:

- Startup detects installed diff and merge tools off-engine alongside a custom command template option, saving selections in `config.yaml`.
- Wired into `gitview` diff and merge hooks, Onegit stages isolated temporary files off-engine, launches the tool, cleans up temporary files on exit, and reloads the view and sidebar tracking count after a merge completes. Missing configuration shows a guidance toast.

## Custom commands

Custom commands persist atomically in `~/.onegit/custom_commands.yaml` via `apps/onegit/internal/customcmd` and are managed in Settings → Custom Commands, including starter templates and off-engine Fork JSON import.

- Repository-scoped commands run from the title bar menu or Quick Launch; target-scoped commands (commit, ref, branch, tag, stash, file) inject into `gitview` context menus with full target context.
- Commands declaring dynamic inputs open a prompt dialog before running; shell commands with output capture stream stdout and stderr into a modal dialog with exit status and cancellation. Running commands cancel on window close.

## Host hooks and view coordination

- **`OpenRepository`** lets `gitview` actions such as Open Submodule switch directly to another repository, selecting an existing sidebar entry or validating and adding it to manual projects off-engine.
- **`OpenURL`**, **`OpenFile`**, **`RevealFile`**, **`OpenInEditor`** and **`OpenInTerminal`** route platform and external tool actions through Onegit so tests can inject stubs without touching the OS.
- View updates invalidate the title bar (such as hosting and activity state). Completed writes trigger `OnWrite`, which reloads worktrees on worktree operations and refreshes the active project's sidebar tracking count.
- Persisted `gitview.State` saves inside `state.yaml` via `OnState`; commit author avatars cache in `~/.onegit/avatars/`.

## Selection defaults

Onegit remembers the last selected project and the last worktree per project in `state.yaml`. When a saved choice is missing or invalid, Onegit falls back to the first available project in sidebar order (ignoring collapse) and the first worktree Git lists.

The view opens on Current changes when the worktree is dirty, otherwise All commits. When no project can be selected, the content area stays blank.
