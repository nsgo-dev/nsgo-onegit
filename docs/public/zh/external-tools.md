---
title: 外部工具与自定义命令
description: 在文件管理器、终端和编辑器中打开 worktree，使用外部差异与合并工具，并添加自己的命令。
group: 工具与设置
order: 21
---

标题栏右侧的按钮可以在文件管理器、终端和编辑器中打开当前 worktree，或在托管网站上打开它。在设置 → **工具** 中选择这些应用。

## 终端与编辑器

Onegit 启动时查找你已安装的应用。**自动** 使用找到的第一个；你也可以选择其他应用，或选择 **不显示** 隐藏该按钮。

| | macOS | Windows 和 Linux |
| --- | --- | --- |
| 文件管理器 | 访达 | 文件资源管理器；通过 `xdg-open` 使用默认文件管理器 |
| 终端 | 终端、Ghostty、iTerm、Warp | Windows Terminal、GNOME Terminal、Konsole、kitty、WezTerm、Alacritty、Ghostty |
| 编辑器 | Visual Studio Code、Cursor、Windsurf、Zed、Sublime Text、Nova、Xcode、IntelliJ IDEA、GoLand、WebStorm、PyCharm、Android Studio、Fork、Tower | Visual Studio Code、Cursor、Windsurf、Zed、Sublime Text、IntelliJ IDEA、GoLand、WebStorm、PyCharm |

在 macOS 上，Onegit 在“应用程序”文件夹中查找这些应用。在 Windows 和 Linux 上，它在 `PATH` 中查找它们的命令，例如 `code`、`subl` 或 `wt`。

## 差异与合并工具

设置 → **工具 → 外部差异与合并工具** 为 **在外部差异工具中打开** 和 **在外部合并工具中打开** 选择工具：

| 工具 | macOS | Windows | Linux |
| --- | --- | --- | --- |
| Visual Studio Code、Cursor | ✓ | ✓ | ✓ |
| Beyond Compare、KDiff3、P4Merge、Meld、Sublime Merge | ✓ | ✓ | ✓ |
| Araxis Merge | ✓ | ✓ | |
| Kaleidoscope | ✓ | | |
| WinMerge | | ✓ | |

每个工具都支持比较和合并。其他工具请选择 **自定义**，并用占位符写出它的命令：

```text
/path/to/diff $LOCAL $REMOTE
/path/to/merge $BASE $LOCAL $REMOTE $MERGED
```

Onegit 把要比较的版本写入临时文件，工具关闭后删除。合并工具把结果保存到冲突文件 `$MERGED` 中。

## 自定义命令

自定义命令用仓库中的值（例如所选提交）运行你自己的 Shell 脚本或打开网址。在设置 → **自定义命令** 中管理：

- **新建命令…** 创建命令，每条命令都可以编辑、停用或删除。
- **添加预设模板** 添加几个示例，例如状态摘要和提交差异统计。
- **导入 Fork JSON…** 导入 Git 客户端 Fork 的自定义命令。

### 命令出现的位置

| 目标 | 出现在 |
| --- | --- |
| 仓库 | 标题栏的自定义命令按钮、侧边栏中仓库的菜单、快速启动和 **仓库操作** 菜单 |
| 提交、引用、分支、标签、贮藏、文件 | 对应项的右键菜单 |

### 编写命令

命令的动作是 **Shell 脚本** 或 **打开链接**。脚本在 worktree 的文件夹中运行，macOS 和 Linux 上使用 `sh`，Windows 上使用 `cmd`，也可以改选 bash、PowerShell 或 pwsh。

| 占位符 | 值 |
| --- | --- |
| `${repo}`、`${worktree}` | 仓库和 worktree 的路径 |
| `${branch}`、`${ref}`、`${remote}` | 当前分支、所选引用及其远程 |
| `${sha}`、`${short_sha}`、`${parent_sha}` | 所选提交、它的短哈希及其父提交 |
| `${file}`、`${files}` | 所选文件，以及所有所选文件 |
| `${input:name}` | 输入参数 `name` 中填写的值 |

```sh
git log --oneline ${parent_sha}..${sha} -- ${file}
```

- 值会按 Shell 规则加引号，或在 URL 中编码，因此无法破坏命令。
- Fork 的 `$sha`、`$branch`、`$path` 等占位符同样可用。
- 脚本还会以环境变量 `ONEGIT_REPO`、`ONEGIT_WORKTREE`、`ONEGIT_BRANCH`、`ONEGIT_SHA`、`ONEGIT_FILE` 和 `ONEGIT_INPUT_<NAME>` 获得这些值。

**输入参数** 在命令运行前询问取值：文本、下拉选项、分支、引用或文件路径。**等待执行完成** 和 **显示输出** 会在对话框中运行脚本，显示输出和退出码，并可以取消。
