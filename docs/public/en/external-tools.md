---
title: External tools and Custom Commands
description: Open worktrees in your file manager, terminal and editor, use external diff and merge tools, and add your own commands.
group: Tools and settings
order: 21
---

Buttons at the right of the title bar open the current worktree in your file manager, terminal and editor, and on its hosting site. Choose the apps in Settings → **Tools**.

## Terminal and editor

Onegit finds the apps you have installed when it starts. **Automatic** picks the first one found; you can choose another, or **Don't show** to hide the button.

| | macOS | Windows and Linux |
| --- | --- | --- |
| File manager | Finder | File Explorer; the default file manager through `xdg-open` |
| Terminal | Terminal, Ghostty, iTerm, Warp | Windows Terminal, GNOME Terminal, Konsole, kitty, WezTerm, Alacritty, Ghostty |
| Editor | Visual Studio Code, Cursor, Windsurf, Zed, Sublime Text, Nova, Xcode, IntelliJ IDEA, GoLand, WebStorm, PyCharm, Android Studio, Fork, Tower | Visual Studio Code, Cursor, Windsurf, Zed, Sublime Text, IntelliJ IDEA, GoLand, WebStorm, PyCharm |

On macOS, Onegit looks for the apps in the Applications folders. On Windows and Linux, it looks for their commands, such as `code`, `subl` or `wt`, on your `PATH`.

## Diff and merge tools

Settings → **Tools → External diff & merge tools** chooses a tool for **Open in External Diff Tool** and **Open in External Merge Tool**:

| Tool | macOS | Windows | Linux |
| --- | --- | --- | --- |
| Visual Studio Code, Cursor | ✓ | ✓ | ✓ |
| Beyond Compare, KDiff3, P4Merge, Meld, Sublime Merge | ✓ | ✓ | ✓ |
| Araxis Merge | ✓ | ✓ | |
| Kaleidoscope | ✓ | | |
| WinMerge | | ✓ | |

Every tool compares and merges. For another tool, choose **Custom** and write its command with placeholders:

```text
/path/to/diff $LOCAL $REMOTE
/path/to/merge $BASE $LOCAL $REMOTE $MERGED
```

Onegit writes the versions to compare into temporary files and deletes them when the tool closes. A merge tool saves its result into the conflicted file, `$MERGED`.

## Custom Commands

Custom Commands run your own shell scripts or open web addresses with values from the repository, such as the selected commit. Manage them in Settings → **Custom Commands**:

- **New Command…** creates one, and each command can be edited, turned off or deleted.
- **Add Starter Templates** adds a few examples, such as a status summary and a commit diff stat.
- **Import Fork JSON…** imports the custom commands of the Fork Git client.

### Where commands appear

| Target | Appears in |
| --- | --- |
| Repository | The title bar's Custom Commands button, a repository's sidebar menu, Quick Launch and the **Repository Actions** menu |
| Commit, Ref, Branch, Tag, Stash, File | That item's context menu |

### Write a command

A command is a **Shell Script** or an **Open URL** action. A script runs in the worktree's folder, with `sh` on macOS and Linux and `cmd` on Windows, unless you choose bash, PowerShell or pwsh.

| Placeholder | Value |
| --- | --- |
| `${repo}`, `${worktree}` | The repository's and the worktree's paths |
| `${branch}`, `${ref}`, `${remote}` | The current branch, the chosen ref and its remote |
| `${sha}`, `${short_sha}`, `${parent_sha}` | The chosen commit, shortened, and its parent |
| `${file}`, `${files}` | The chosen file, and all chosen files |
| `${input:name}` | The value entered in the input field `name` |

```sh
git log --oneline ${parent_sha}..${sha} -- ${file}
```

- Values are quoted for the shell, or encoded in a URL, so they cannot break the command.
- Fork's `$sha`, `$branch`, `$path` and similar placeholders work too.
- Scripts also get the values as `ONEGIT_REPO`, `ONEGIT_WORKTREE`, `ONEGIT_BRANCH`, `ONEGIT_SHA`, `ONEGIT_FILE` and `ONEGIT_INPUT_<NAME>` environment variables.

**Input fields** ask for values before the command runs: text, a choice from a list, a branch, a ref or a file path. **Wait for exit** and **Show output** run the script in a dialog that shows its output and exit code and can cancel it.
