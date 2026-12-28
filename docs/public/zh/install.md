---
title: 安装
description: 从源码构建 Onegit，以及它运行时用到的工具。
group: 入门
order: 2
---

Onegit 还没有可下载的发布版本。仓库中已经打了版本标签，但没有发布安装包，所以需要从源码构建。

## 从源码构建

在装有 [Go](https://go.dev/dl/) 1.27.5 或更新版本及 Xcode 的 Mac 上，克隆仓库并构建：

```sh
git clone https://github.com/nsgo-dev/nsgo-onegit.git
cd nsgo-onegit
GOWORK=off go tool nsgo build -sign - apps/onegit
```

`-sign -` 对 macOS 应用做临时（ad hoc）签名，不加则不签名。构建会把 macOS（Apple 芯片与 Intel）、Windows 和 Linux（x64 与 Arm64）的安装包写入 `apps/onegit/dist/releases`：

| 系统 | 安装包 |
| --- | --- |
| macOS | `.dmg` 磁盘映像 |
| Windows | `-setup.exe` 安装程序 |
| Linux | `.deb` 与 Arch 软件包，以及 `.AppImage` |

[NSGo](https://nsgo.dev/docs/) 命令行作为 Go 工具随仓库提供，无需另外安装。

## 运行所需工具

| 工具 | 用于 |
| --- | --- |
| [Git](https://git-scm.com/) | 所有功能。Onegit 从 `PATH` 运行 `git`，其次在 `/opt/homebrew/bin` 和 `/usr/local/bin` 中查找，所以从访达打开时也能找到 Homebrew 安装的 Git |
| 已登录的 [GitHub CLI](https://cli.github.com/)（`gh`） | 列出和创建 GitHub 拉取请求，以及把没有远程的仓库发布到 GitHub |
| [GitLab CLI](https://gitlab.com/gitlab-org/cli)（`glab`） | 列出和创建 GitLab 合并请求 |
| [Git LFS](https://git-lfs.com/)（`git-lfs`） | Git LFS 工具 |

没有对应的托管 CLI 时，拉取请求相关操作会改为在浏览器中打开托管网站。

## 更新

拉取仓库最新代码后重新构建。设置和项目存放在应用之外，会保留下来（见[数据存放位置](settings.md#数据存放位置)）。
