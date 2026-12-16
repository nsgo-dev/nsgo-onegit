<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <img src="../../.github/banner/zh-light.webp" alt="Onegit：以 Worktree 为中心的多仓库原生 Git 客户端" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://nsgo.dev/onegit/"><img alt="官网" src="https://img.shields.io/badge/%E5%AE%98%E7%BD%91-nsgo.dev%2Fonegit-0969da"></a>
  <a href="https://nsgo.dev/onegit/docs/"><img alt="文档" src="https://img.shields.io/badge/%E6%96%87%E6%A1%A3-nsgo.dev%2Fonegit%2Fdocs-0969da"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="博客" src="https://img.shields.io/badge/%E5%8D%9A%E5%AE%A2-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub 赞助" src="https://img.shields.io/badge/GitHub%20%E8%B5%9E%E5%8A%A9-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  Onegit 是以 worktree 为中心的原生 Git 客户端，在一个窗口中汇集多个仓库。它将统一的多仓库侧边栏与就地 worktree 切换，和完整对标 Fork 的 Git 工作流结合在一起。
</p>

<p align="center">
  <img src="../../docs/images/screenshot.jpg" alt="Onegit 显示项目的提交图谱并打开提交菜单">
</p>

## 功能

- **统一多仓库侧边栏：** 扫描父目录或直接添加、克隆、初始化仓库，用置顶、拖拽分组与图标整理项目，查看领先/落后计数并快速启动。
- **以 worktree 为中心：** 无需 `git checkout` 即可就地切换 worktree，用文件管理器、终端或编辑器打开当前 worktree，并运行外部差异/合并工具与自定义命令。
- **更改与差异查看：** 在树状或平铺列表中查看内联、分栏或图片滑块对比，按行暂存或丢弃更改，管理 `.gitignore` 与补丁，并使用模板和草稿提交。
- **历史、引用与冲突：** 浏览提交图谱，支持按引用筛选、历史搜索、reflog、文件追溯、交互式变基、Git Bisect 与三方冲突解决器。
- **仓库工具箱：** 管理分支、标签、远程、贮藏、子模块、Git Flow、Git LFS、Pull Requests、仓库统计与活动日志。
- **显式写入与零轮询：** 所有 Git 写入仅在用户操作时执行（设为打开 worktree 时自动获取的远程除外），不进行后台轮询。

## 运行

Onegit 还没有可下载的发布版本。仓库中已打版本标签，但没有发布安装包，请按[开发](#开发)从源码构建。运行时需能从 `PATH` 找到 Git。

## 快速开始

1. 按 `⌘,` 打开设置选择项目父目录，或点击侧边栏 `+` 添加、克隆、初始化仓库。
2. 等待后台扫描填充侧边栏，或按 `⌘P` 打开快速启动。
3. 选择项目；要就地切换到另一个 worktree，双击在其中检出的分支（在提交图中以文件夹标记）。
4. 用 `⌘1` 查看当前更改、`⌘2` 查看全部提交，或在标题栏使用同步与仓库操作菜单。

[用户指南](https://nsgo.dev/onegit/docs/)介绍了所有功能、快捷键与设置。

## 开发

需要 macOS、Go 1.27.5 或更新版本及 Xcode。[NSGo](https://github.com/nsgo-dev/nsgo) CLI 是 [go.mod](../../go.mod) 中声明的 Go 工具依赖，无需全局安装。

在仓库根目录运行：

```sh
GOWORK=off go mod download
GOWORK=off go tool nsgo dev apps/onegit
```

`go tool nsgo dev apps/onegit` 运行 Onegit，代码修改后自动重新加载。

格式检查、检查、测试与构建：

```sh
gofmt -l .
GOWORK=off go tool nsgo check apps/onegit
GOWORK=off go tool nsgo test
GOWORK=off go test -race ./...
GOWORK=off go tool nsgo build apps/onegit
```

测试均为无界面运行，不会打开窗口或原生对话框。目录、图标与保存选择器、各界面外观、打包与应用图标需人工检查。

`go tool nsgo build apps/onegit` 构建 [apps/onegit/nsgo.yaml](../../apps/onegit/nsgo.yaml) 列出的全部目标：Apple 芯片与 Intel 的 macOS，以及 x64 与 Arm64 的 Windows 和 Linux。安装包写入 `apps/onegit/dist/releases`：磁盘映像、Windows 安装程序、Debian 与 Arch 包及 AppImage。

修改代码前先阅读 [ARCHITECTURE.md](../../ARCHITECTURE.md)，协作规则见 [AGENTS.md](../../AGENTS.md)。发布历史见 [GitHub Releases](https://github.com/nsgo-dev/nsgo-onegit/releases)，未发布变更记录见 [changelog.d/](../../changelog.d/README.md)。

## 许可证

采用 [MIT](../../LICENSE) 协议 © 2026 ONEO。
