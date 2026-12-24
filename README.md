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

- **今天总览与工作区导航。** 顶部栏默认用 `⌘1`、`⌘2`、`⌘3` 和 `⌘,` 在今天、项目、求职和设置之间切换，长按 `⌘`（Windows 为 `Ctrl`）可在顶部导航下方实时预览各入口快捷键；所有导航、命令面板与页内搜索快捷键均可在设置页自定义或一键恢复默认。顶部栏还包含 `⌘K` 命令面板、回收站、问题反馈、深浅外观切换和新建菜单。你可以在设置页隐藏暂不需要的模块，隐藏只收起入口，不删除数据。
- **聚光灯功能引导。** 首次启动自动播放聚光灯高亮与箭头指引，快速走查今天总览、三列看板、任务详情、求职追踪、`⌘K` 命令面板与快速新建；支持零项目一步创建第一条任务，也可随时通过 `⌘K` 命令面板或设置页重放引导。
- **多项目看板。** 管理活跃与已归档项目。单击看板顶部的项目标签切换项目，双击即可编辑名称、图标和简介。三列看板支持跨列拖拽、列内排序、优先级设置、`⌘F` 页内搜索、截止日期筛选和多标签交集筛选。
- **任务详情与子任务。** 右侧详情抽屉自动保存修改，支持 Markdown 编辑器与子任务新增、勾选、重命名和排序。
- **求职投递与时间线。** 按全部、进行中、已获 Offer 和已结束查看求职投递并统计 Offer 转化率，支持网站图标自动抓取、阶段流转、备注、历史阶段补录及结束/重启流程。
- **本地受管附件。** 点击选择或拖入文件和图片归档到本地目录，支持缩略图与大图预览、系统默认应用打开、文件管理器定位和另存为导出。
- **本地 MCP 与 CLI。** 内置标准 stdio MCP 服务（`aion mcp`）和 `summary`、`project`、`task`、`job`、`trash` 子命令，设置页支持一键导入 Antigravity、Codex、Claude Code 配置与本地 CLI。桌面端运行时经本地 Socket 实时同步界面且不覆盖未保存草稿；关闭时按次读写本地库。
- **回收站与备份。** 软删除条目进入统一回收站，支持恢复和彻底清除。默认每天自动备份并保留最近 7 份，支持手动导出与恢复完整 `.zip` 备份（恢复前自动生成安全备份）。

## 快速开始

### 下载安装包

前往官网 [aion.sleepwf.dev](https://aion.sleepwf.dev) 或 [GitHub Releases](https://github.com/Games55k/Aion/releases) 下载对应平台的最新安装包。正式安装包支持后台检查更新与应用内升级。

- **macOS Universal。** 下载 `aion-<版本>.dmg`，将 `Aion.app` 拖入应用程序目录。
- **Windows 64 位 x64。** 下载并运行 `aion-setup-<版本>-amd64.exe`。

### 从源码运行

需要 Go 1.27.3 或更新版本。

```bash
git clone https://github.com/Games55k/Aion.git
cd Aion
go run .
go run . -data-dir /tmp/aion-dev   # 使用独立数据目录启动
```

## 数据与备份

默认数据目录位于系统应用配置目录下：

- macOS：`~/Library/Application Support/Aion/`
- Windows：`%AppData%\Aion\`

目录内包含 Schema v3 的 `aion.sqlite`、`attachments/` 与 `backups/`。在设置页（macOS `⌘,`，Windows `Ctrl+,`）可配置自动备份或手动导出/恢复完整 `.zip` 备份。

## 开发与构建

Aion 使用 [MyGo](https://github.com/egoist/mygo) 构建 macOS 和 Windows 原生应用。

```bash
go tool mygo dev                              # 开发模式运行
go tool mygo build                            # 构建当前平台安装包
go tool mygo build -platform windows/amd64    # 交叉构建 Windows amd64 .exe
go test ./...                                 # 运行入口、后端、无头 UI 与仓库不变量测试
go vet ./... && go tool mygo vet .            # 运行 Go 与 MyGo 静态检查
git config core.hooksPath .githooks           # 启用本地 pre-commit / commit-msg / pre-push hooks
```
