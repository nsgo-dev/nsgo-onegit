---
title: 简介
description: Onegit 是什么、运行在哪些平台上，以及从哪里开始。
group: 入门
order: 1
---

Onegit 是一款原生 Git 客户端，面向同时在许多仓库和 worktree 之间工作的人。一个窗口列出你的所有仓库，每个仓库打开在它的某个 worktree 上，显示更改、历史与工具。

![Onegit 显示项目的提交图谱并打开提交菜单](../images/screenshot.jpg)

## 有何不同

- **一个侧边栏容纳众多仓库。** Onegit 扫描存放项目的父目录，也接收你从任意位置添加、克隆或新建的仓库。
- **切换 worktree，而不是检出。** 打开另一个 worktree 时，窗口切换到那个文件夹；Onegit 从不为此运行 `git checkout`。
- **不会背着你做任何事。** 只有你要求时 Onegit 才会写入仓库，它也从不轮询或监视文件。唯一的例外是你标记为在打开 worktree 时获取的远程。

Onegit 运行在 macOS、Windows 和 Linux 上，提供英文与简体中文界面。它免费开源，采用 MIT 许可证。

## 从哪里开始

1. [安装](install.md) Onegit。
2. [快速开始](getting-started.md)：填充侧边栏并熟悉快捷键。
3. 在[侧边栏](sidebar.md)中整理项目，并在 [worktree](worktrees.md) 之间切换。
4. 查看[更改并提交](changes.md)，再浏览[历史](history.md)。
5. 让[分支、远程与贮藏](branches.md)保持同步，合并因冲突停下时[解决冲突](conflicts.md)。
6. 使用[仓库工具](repository-tools.md)：子模块、Git Flow、Git LFS、拉取请求与统计。
7. 接入你的[终端、编辑器与差异工具](external-tools.md)，并调整[设置](settings.md)。

要在 NSGo 上构建自己的 Git 客户端？[嵌入 Git 视图](embedding.md)。
