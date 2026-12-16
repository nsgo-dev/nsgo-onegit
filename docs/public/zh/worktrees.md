---
title: Worktree
description: 就地切换仓库的 worktree，以及添加、锁定或移除 worktree。
group: 使用 Onegit
order: 11
---

Git worktree 是从同一仓库检出的另一个文件夹，各自位于自己的分支上。Onegit 把 worktree 当作你工作的单位：更改、当前分支和进行中的操作都属于某一个 worktree，窗口每次显示一个 worktree。

## 切换 worktree

在提交图谱中，分支旁的文件夹图标表示该分支已在某个 worktree 中检出。双击在另一个 worktree 中检出的分支，或在其菜单中选择 **打开“…”Worktree**，窗口就会切换到那个 worktree。

- 切换只改变 Onegit 显示的文件夹。它从不运行 `git checkout` 或 `git switch`，任何 worktree 的文件都不会改变。
- Onegit 列出 Git 报告的每个 worktree，包括父目录之外的。
- 每个仓库都会记住你上次使用的 worktree。

另一个 worktree 以分离 `HEAD` 检出的提交，其菜单中也有同样的操作。

## 添加 worktree

1. 在本地或远程分支的菜单中选择 **检出为 Worktree…**，或在 **分支** 标题的菜单中选择 **添加工作树…**。
2. 选择新 worktree 的文件夹。
3. 按 **创建 Worktree**。

当前 worktree 保持不变。

## 管理 worktree

在另一个 worktree 中检出的分支或提交，其菜单中有 **工作树“…”** 子菜单：

| 操作 | 作用 |
| --- | --- |
| **锁定工作树** / **解锁工作树** | 阻止或允许 Git 清理、移动或移除它，例如位于移动硬盘上的 worktree |
| **移除工作树…** | 删除 worktree 的文件夹及其记录；有未提交的更改时需勾选强制移除 |
| **复制工作树路径** | 复制它的文件夹路径 |
| **打开文件夹**、**在终端中打开**、**在外部编辑器中打开** | 在文件管理器或你配置的应用中打开它的文件夹 |

**分支** 标题菜单中的 **清理工作树** 会清除文件夹已不存在的 worktree 记录。删除在另一个 worktree 中检出的分支时，可以选择同时删除那个 worktree。

## 打开 worktree 时自动获取

远程的菜单中有 **自动获取 '…'**。开启后，每次打开该仓库的某个 worktree，Onegit 都会获取这个远程。这是 Onegit 唯一一个无需你按下按钮就会运行的 Git 命令。
