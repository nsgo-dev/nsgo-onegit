---
title: Embed the Git view
description: Show Onegit's Git view in your own NSGo app, on this machine or on a remote one.
group: Developers
order: 30
---

The `gitview` package is Onegit's repository page as an NSGo component: the refs pane, changes, commit graph, conflict resolver, dialogs and tools, for one worktree at a time. Other NSGo apps, such as Heron, embed it.

```sh
go get github.com/nsgo-dev/nsgo-onegit/gitview@latest
```

## Show a worktree

```go
func Root(cx *core.Scope) core.Node {
	view := gitview.New(gitview.Options{Dispatch: cx.Post})
	view.Bind(cx)
	cx.Cleanup(view.Close)
	return core.View{Children: []core.Node{
		view.ToolbarCompact(cx, nil),
		view.Node(),
	}}
}
```

- `New` takes `Options`; only `Dispatch` is required. Bind the view to a scope that outlives every place it shows, such as the window's.
- Call `view.SetPath(dir)` when the user picks a worktree, and `SetPath("")` to clear it.
- `Node` fills the space it is given. Place `ToolbarCompact` (Fetch, Pull, Push and, unless `HideToolbarStash` is set, Stash) and `ToolbarUtilities` (the Activity indicator and the **Repository Actions** menu) where they fit, typically in your title bar.
- If your app shows the toolbar while `Node` is not mounted (such as across tabs), mount `view.Dialogs()` once at the window root; while it is mounted, `Node` omits its own copy.
- The view never polls. Call `Reload` after changes it cannot know about, and `Close` when you discard it.

Colors follow your NSGo theme. `Options.Language` picks English, Chinese or Japanese strings, and `SetLanguage` changes them later.

## What your app provides

| Option | Purpose |
| --- | --- |
| `State`, `OnState` | Restores and hands back the layout and choices the user makes; you decide where to store them |
| `RefsWidth`, `OnRefsWidth` | Lets your app own the refs pane's width, such as to share it between windows |
| `OnWrite` | Reports every finished Git write, so you can refresh what surrounds the view |
| `AvatarDir` | A folder to cache author pictures in; empty draws initials and downloads nothing |
| `Toaster`, `DialogInset` | Shows failures as toasts, and keeps dialogs below your title bar |
| `OpenWorktree`, `OpenRepository` | Switch to another worktree or repository, such as a submodule |
| `OpenFile`, `RevealFile`, `OpenInEditor`, `OpenInTerminal`, `OpenURL` | Open files, folders and links |
| `OpenExternalDiff`, `OpenExternalMerge` | Hand diffs and conflicts to external tools |
| `CustomCommands`, `RunCustomCommand` | Add your commands to commit, ref, stash and file menus |
| `HideToolbarStash`, `HideCurrentChanges`, `CompactCommitRows`, `ReadOnly` | Omit Stash from the sync toolbar, hide the Current changes entry and `⌘1` shortcut, use compact commit rows, or disable repository-mutating actions outside the sync toolbar |

Every hook is optional. Leaving one nil hides its actions, or falls back to NSGo's platform behavior.

## Repositories on another machine

`Options.Host` is the machine holding the repositories. Every `git`, `git-lfs`, `gh` and `glab` run and every worktree file access goes through it. Nil is `host.Local`, this machine.

To show repositories on a server your app reaches over its own protocol, implement `host.Host`:

- each method takes a context the view cancels, and plain data, so it maps onto a remote call;
- `Run` streams the program's output as it arrives;
- paths are the host's own, in its syntax, even when it runs another system than your app;
- the host provides the base environment, leaving out inherited `GIT_*` variables.

Avatars, temporary copies of files for external tools, the clipboard and opening links stay on your app's machine.
