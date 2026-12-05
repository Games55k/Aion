<p align="center">
  <img src="assets/icon/aion-icon.svg" width="64" height="64" alt="Aion logo" />
</p>

<h1 align="center">Aion</h1>

<p align="center">
  适用于 macOS 和 Windows 的本地项目与求职管理工具，使用 Go 和 MyGo 编写。
</p>

<p align="center">
  <img src="https://img.shields.io/badge/macOS-000000?style=flat&logo=apple&logoColor=white" alt="macOS" />
  <img src="https://img.shields.io/badge/Windows-0078D4?style=flat&logo=windows&logoColor=white" alt="Windows" />
  <img src="https://img.shields.io/badge/Go-1.27.3+-4B5563?style=flat&logo=go&logoColor=00ADD8&labelColor=18181B" alt="Go 1.27.3+" />
  <a href="https://mygo.run"><img src="https://img.shields.io/badge/MyGo-Native_UI-2563EB?style=flat&labelColor=18181B" alt="MyGo Native UI" /></a>
</p>

<p align="center">
  <img src="assets/screenshot.png" alt="按状态分列显示任务卡片的 Aion 看板界面" />
</p>

Aion 读作 `EYE-on`，源自古希腊语 αἰών，意为生命、时代和永恒。它把项目、任务、本地附件和求职投递放在同一个原生桌面应用中。所有数据保存在本地 SQLite 数据库和本地目录里，无需注册账号，不依赖云服务，离线也能使用。

## 功能

- **今天总览与工作区导航。** 顶部栏用 `⌘1`、`⌘2`、`⌘3` 和 `⌘,` 在今天、项目、求职和设置之间切换。顶部栏还包含 `⌘K` 命令面板、回收站、问题反馈、深浅外观切换和新建菜单。今天总览汇总待推进任务、活跃项目进度、进行中求职投递和本地 MCP 状态。你可以在设置页隐藏暂不需要的模块，隐藏只收起入口，不删除数据。
- **多项目看板。** 你可以管理活跃项目和已归档项目。三列看板按计划、进行中和已完成分组，支持跨列拖拽、列内排序和修改优先级。你可以用 `⌘F` 搜索当前看板，并按截止日期和多个标签的交集筛选任务。
- **任务详情与子任务。** 右侧详情抽屉自动保存修改。正文使用支持编辑、预览和分栏模式的 Markdown 编辑器，子任务支持新增、勾选、重命名和排序。
- **求职投递与时间线。** 求职页面按全部、进行中、已获 Offer 和已结束查看求职投递，并统计 Offer 转化率。填写投递链接后，Aion 自动获取公司网站图标。未填写链接或获取失败时，列表显示公司首字图标。每条求职投递支持更新阶段、添加备注、补录历史阶段，以及结束或重新开启流程。
- **本地受管附件。** 点击选择或拖入文件和图片即可归档到本地附件目录。Aion 支持缩略图和大图预览，也支持用系统默认应用打开、在文件管理器中定位和另存为导出。
- **本地 MCP 与 CLI。** 内置标准 stdio MCP 服务和 `summary`、`project`、`task`、`job`、`trash` 五个子命令，设置页支持一键导入 Antigravity、Codex、Claude Code 配置与本地 CLI。桌面端运行时，外部写入通过本地 Socket 同步到界面，且不覆盖未保存的草稿。桌面端关闭时，MCP 和 CLI 按次打开并读写本地数据库。仓库附带 [aion-workbench Skill](skills/aion-workbench/SKILL.md)。
- **回收站与备份。** 删除的项目、任务和求职投递先进入统一回收站，支持恢复和彻底清除。Aion 默认每天自动备份一次并保留最近 7 份。设置页可以展开查看历史自动备份和恢复前安全备份，也可以手动导出或恢复完整 `.zip` 备份。

## 快速开始

### 下载安装包

前往官网 [aion.sleepwf.dev](https://aion.sleepwf.dev) 或 [GitHub Releases](https://github.com/Games55k/Aion/releases) 下载对应平台的最新安装包。正式安装包在后台检查更新，发现新版本后在顶部栏右侧显示更新图标。点击图标即可在应用内查看更新说明并决定是否安装。

- **macOS Universal。** 下载 `aion-<版本>.dmg`，将 `Aion.app` 拖入应用程序目录。
- **Windows 64 位 x64。** 下载并运行 `aion-setup-<版本>-amd64.exe`。安装程序默认将应用安装到 `%LOCALAPPDATA%\Programs\Aion`，创建开始菜单和桌面快捷方式，并支持应用内更新。

### 从源码运行

需要 Go 1.27.3 或更新版本。

```bash
git clone https://github.com/Games55k/Aion.git
cd Aion
go run .
```

如果需要用独立的数据目录启动，可以传入 `-data-dir`，不会影响正式数据：

```bash
go run . -data-dir /tmp/aion-dev
```

## 数据与备份

默认数据目录位于系统应用配置目录下：

- macOS 位于 `~/Library/Application Support/Aion/`。
- Windows 位于 `%AppData%\Aion\`。

目录内包含 Schema v3 格式的 `aion.sqlite` 数据库、存放受管附件的 `attachments/` 目录，以及存放自动备份和恢复前安全备份的 `backups/` 目录。

打开设置页可以配置自动备份周期和保留份数，也可以手动导出或恢复完整 `.zip` 备份。设置页快捷键在 macOS 上是 `⌘,`，在 Windows 上是 `Ctrl+,`。完整的目录规范、附件并发机制、Schema 升级和回收站规则见 [数据存储、备份与回收站](docs/data-and-backup.md)。

## 开发与构建

Aion 使用 [MyGo](https://github.com/egoist/mygo) 构建 macOS 和 Windows 原生应用，不打包 Chromium 或 WebView。

```bash
go tool mygo dev                              # 开发模式运行
go tool mygo build                            # 构建当前平台安装包，macOS 输出 .dmg，Windows 输出 .exe
go tool mygo build -platform windows/amd64    # 交叉构建 Windows amd64 .exe，在 Windows 上同时打包 NSIS 安装包
go test ./...                                 # 运行入口、后端和无头 UI 测试
go vet ./...                                  # 运行 Go 静态检查
go tool mygo vet .                            # 运行 MyGo 布局和状态检查
```

无头视觉快照、真实窗口自动化测试、仓库结构和发布流程见 [开发、测试与发布指南](docs/development.md)。

## 文档

- [交互与持久化行为说明](docs/behavior.md) 说明自动保存、草稿恢复、后台写入、更新检查、本地 MCP 同步和快捷键行为。
- [数据存储、备份与回收站](docs/data-and-backup.md) 说明数据目录结构、受管附件、备份限制、Schema v3 恢复和回收站机制。
- [开发、测试与发布指南](docs/development.md) 说明构建打包、无头视觉快照、真实窗口自动化测试、仓库结构和发布流程。
