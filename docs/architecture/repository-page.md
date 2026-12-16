# Repository page

The repository page displays the selected project. Rather than adding a second strip, Onegit embeds controls in the window's title bar: project name on the left, the Git view's sync pill in the middle, and launchers plus the view's utilities on the right. The [Git view](git-view.md) fills the content area below. Onegit owns title-bar layout, external integrations and active worktree selection; the view owns its toolbar, utilities and everything below.

## Worktrees

Onegit reads every worktree Git reports for the repository, including worktrees outside the parent directory, and lets the Git view mark them in the commit graph rather than listing them.

- Opening another worktree from the view switches the page to that path in place; Onegit never runs `git checkout` to get there.
- Adding or deleting a worktree rereads the list while keeping the current selection when still valid.
- Switching projects or worktrees, or closing the window, discards in-flight reads.

## Title bar

Left truncates first so the sync pill and right-hand controls never clip; below a narrow-window threshold the pill collapses to icons while keeping its tooltips.

- Launchers open the active worktree in the file manager, terminal, editor, hosting page (when detected) or repository-scoped Custom Commands. Installed tools are detected off-engine at startup; Settings chooses or hides the terminal and editor.
- The view's utilities add the Activity indicator and the Repository Actions menu.
- Launcher failures surface as toasts.

## External diff and merge tools

`apps/onegit/internal/exttools` holds Fork-aligned presets plus a custom command template, selected in Settings → Tools and saved in `config.yaml`.

- Onegit stages isolated temporary files off-engine for the view's diff and merge hooks and removes them when the tool exits.
- A merge tool writes straight into the conflicted worktree file; Onegit then reloads the view and the sidebar tracking count.
- Missing configuration shows a toast pointing to Settings instead of failing silently.

## Custom commands

`apps/onegit/internal/customcmd` owns the model, persistence in `custom_commands.yaml`, the Fork JSON importer, placeholder expansion and the runner.

- Repository-scoped commands run from the title bar, sidebar menus, the Repository Actions menu and Quick Launch; target-scoped commands reach the view's context menus through its `CustomCommands` hook with the target's context.
- Expansion quotes values for the chosen shell or encodes them for URLs, so repository data cannot inject commands.
- The runner strips inherited `GIT_*` and `ONEGIT_*` variables before adding fresh `ONEGIT_*` ones; running commands cancel on window close.

## Host hooks and view coordination

- **`OpenRepository`** lets view actions such as Open Submodule select an existing sidebar entry, or validate and add the path to manual projects off-engine.
- **`OpenURL`**, **`OpenFile`**, **`RevealFile`**, **`OpenInEditor`** and **`OpenInTerminal`** route platform and tool actions through Onegit so tests can inject stubs without touching the OS.
- View updates invalidate the title bar. `OnWrite` reloads worktrees after worktree operations and refreshes the active project's sidebar tracking count.
- `gitview.State` persists inside `state.yaml` via `OnState`; author avatars cache in `~/.onegit/avatars/`.

## Selection defaults

Onegit remembers the last selected project and the last worktree per project. When a saved choice is missing or invalid, it falls back to the first available project in sidebar order (ignoring collapse) and the first worktree Git lists. When no project can be selected, the content area stays blank.
