---
title: 嵌入 Git 视图
description: 在你自己的 NSGo 应用中显示 Onegit 的 Git 视图，仓库可以在本机，也可以在远程机器上。
group: 开发者
order: 30
---

`gitview` 包是作为 NSGo 组件提供的 Onegit 仓库页面：引用面板、更改、提交图谱、冲突解决器、对话框和工具，每次显示一个 worktree。Heron 等其他 NSGo 应用嵌入了它。

```sh
go get github.com/nsgo-dev/nsgo-onegit/gitview@latest
```

## 显示 worktree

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

- `New` 接收 `Options`，只有 `Dispatch` 是必需的。把视图绑定到一个比它所有显示位置都长寿的作用域，例如窗口的作用域。
- 用户选择 worktree 时调用 `view.SetPath(dir)`，用 `SetPath("")` 清空。
- `Node` 填满给它的空间。把 `ToolbarCompact`（获取、拉取、推送，以及未设置 `HideToolbarStash` 时的贮藏）和 `ToolbarUtilities`（活动指示器和 **仓库操作** 菜单）放在合适的位置，通常是标题栏。
- 如果应用在未挂载 `Node` 时也显示工具栏（例如在多个标签页之间），可在窗口根部挂载一次 `view.Dialogs()`；挂载期间 `Node` 会省略自身副本。
- 视图从不轮询。发生它无法得知的更改后调用 `Reload`，丢弃视图时调用 `Close`。

颜色跟随你的 NSGo 主题。`Options.Language` 选择英文、中文或日文文案，之后可用 `SetLanguage` 修改。

## 应用需要提供的内容

| 选项 | 用途 |
| --- | --- |
| `State`、`OnState` | 恢复并交回用户的布局和选择，由你决定存放位置 |
| `RefsWidth`、`OnRefsWidth` | 让应用自己掌管引用面板的宽度，例如在多个窗口之间共享 |
| `OnWrite` | 报告每次完成的 Git 写入，以便刷新视图周围的内容 |
| `AvatarDir` | 缓存作者头像的文件夹；为空时只显示首字母，不下载任何内容 |
| `Toaster`、`DialogInset` | 以通知显示失败，并让对话框位于标题栏下方 |
| `OpenWorktree`、`OpenRepository` | 切换到另一个 worktree 或仓库，例如子模块 |
| `OpenFile`、`RevealFile`、`OpenInEditor`、`OpenInTerminal`、`OpenURL` | 打开文件、文件夹和链接 |
| `OpenExternalDiff`、`OpenExternalMerge` | 把差异和冲突交给外部工具 |
| `CustomCommands`、`RunCustomCommand` | 把你的命令加入提交、引用、贮藏和文件菜单 |
| `HideToolbarStash`、`HideCurrentChanges`、`CompactCommitRows`、`ReadOnly` | 隐藏同步工具栏中的贮藏按钮、隐藏当前更改条目和 `⌘1` 快捷键、使用紧凑提交行，或禁用同步工具栏之外的仓库修改操作 |

所有钩子都是可选的。留空会隐藏对应的操作，或回退到 NSGo 的平台行为。

## 位于其他机器上的仓库

`Options.Host` 是存放仓库的机器。所有 `git`、`git-lfs`、`gh` 和 `glab` 的运行以及 worktree 文件访问都经过它。为空时是 `host.Local`，即本机。

要显示应用通过自有协议访问的服务器上的仓库，请实现 `host.Host`：

- 每个方法都接收一个由视图取消的 context 和普通数据，因此可以直接映射为远程调用；
- `Run` 在程序输出到达时就流式传回；
- 路径使用主机自己的语法，即使它运行的系统与你的应用不同；
- 主机提供基础环境变量，并去掉继承的 `GIT_*` 变量。

头像、供外部工具使用的文件临时副本、剪贴板和打开链接都留在你的应用所在的机器上。
