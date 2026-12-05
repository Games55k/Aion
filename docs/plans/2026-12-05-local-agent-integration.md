# 本地 Agent 一键导入与设置页操作反馈计划

状态：已完成，实现、本地验证与两轮独立审查均通过。

## 目标

1. 修复设置页「本地接入」（以及「数据目录」路径复制）点击后无任何视觉反馈的问题。
2. 将「本地接入」升级为紧凑列表，覆盖 **Antigravity**、**Codex**、**Claude Code** 与 **本地 CLI** 四个目标：
   - 后台异步检测各目标的当前接入状态（`已接入` / `需更新` / `未配置` / `配置异常`，CLI 对应 `已安装` / `需更新` / `未安装` / `配置异常`），支持手动刷新检测。
   - 提供主按钮一键导入/更新配置（或安装/更新本地 CLI），并保留旁侧复制按钮（附带 2 秒勾选态与内联反馈提示）。
   - 所有文件读写均通过 `frontend.Host` 注入并运行在后台，不持有 SQLite `Store` 锁，无头测试完全隔离真实用户主目录。

## 写入与安全约束

- **Antigravity**：合并更新 `~/.gemini/config/mcp_config.json`（若尚未迁移且仅存在旧版 `~/.gemini/antigravity/mcp_config.json` 则兼容该路径）中的 `mcpServers.aion`，保留其余顶层键与其他 MCP 服务器配置。
- **Codex**：基于节感知 TOML 更新器（支持多行字符串、多行数组、转义、CRLF、注释保留）更新 `$CODEX_HOME/config.toml`（默认 `~/.codex/config.toml`）中的 `[mcp_servers.aion]`，保留原有注释、权限（如 `0600`）与其他配置；遇到冲突的内联/点分定义或损坏 TOML 时安全报错，不破坏原文件。
- **Claude Code**：合并更新 `$CLAUDE_CONFIG_DIR/.claude.json`（默认 `~/.claude.json`）顶层 `mcpServers.aion`，保留所有其余键与文件权限；旁侧复制提供 `claude mcp add --scope user aion -- ...`。
- **本地 CLI**：macOS/Unix 原子替换软链 `~/.local/bin/aion`（拒绝覆盖非软链普通文件或目录）；Windows 经用户注册表 `HKCU\Environment\Path` 将当前 `Aion.exe` 所在目录加入用户 PATH 并广播 `WM_SETTINGCHANGE`，无需管理员权限。
- 所有配置文件读写均校验常规文件（拒绝覆盖符号链接、FIFO、目录）、限制读取大小（4 MiB）、保留原文件权限（新建默认 `0600`）、写入前自检结果并通过同目录临时文件原子替换。
- 前端异步状态采用探测序号与按目标递增版本号防并发覆盖，阻止同目标重复提交与旧探测回滚新导入结果。

## 验证结果

- 本地已通过 `gofmt -l .`、`go vet ./...`、`go tool mygo vet .`、新增集成与 UI 并发测试 `-count=5 -race`、全量 `go test ./...`、核心包 `go test -race . ./backend/... ./cli/... ./ipc/... ./mcp/...`，以及 `GOOS=windows GOARCH=amd64` 全包构建、`go vet` 与前端测试交叉编译；并已渲染并人工核查 `AION_SAVE_SETTINGS_SNAPSHOT` 设置页视觉快照。
- Windows 真机 `powershell.exe` 命令执行（含新增的 `FormatClaudeCodeMCPCommand` 与 `FormatMCPLaunchCommand`）及 Windows 注入 PATH 单元测试由 Windows CI 执行验证。
- 已完成两轮对照 `REVIEW.md` 的独立上下文 diff 与本地安全审查：第一轮发现并修复 Windows 启动命令缺少 PowerShell `&`、空可执行路径回退硬编码路径、Codex TOML 冲突/非法语法检测缺口、相对环境变量目录、Windows 临时文件 `Chmod`、`REG_EXPAND_SZ` 展开去重与错误状态默认值；第二轮增量审查无阻塞项。
