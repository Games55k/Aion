package frontend

import (
	"encoding/json"
	"fmt"
	"maps"
	"runtime"
	"strings"
)

// MCPCapability describes the local MCP/IPC bridge status and launch command details
// shown in Settings so users can connect Antigravity or Codex with one click.
type MCPCapability struct {
	Ready          bool
	SocketPath     string
	ExecutablePath string
	DataDirArg     string
	LastError      string
}

// MCPCapability returns a snapshot of the local MCP bridge state without acquiring Store locks.
func (w *Workbench) MCPCapability() MCPCapability {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.mcpInfo
}

// SetMCPCapability updates the cached MCP bridge state without acquiring Store locks.
func (w *Workbench) SetMCPCapability(info MCPCapability) {
	w.mu.Lock()
	w.mcpInfo = info
	w.mu.Unlock()
}

func mcpCommandAndArgs(info MCPCapability) (string, []string) {
	cmd := strings.TrimSpace(info.ExecutablePath)
	if cmd == "" {
		cmd = "/Applications/Aion.app/Contents/MacOS/Aion"
	}
	args := []string{"mcp"}
	if dir := strings.TrimSpace(info.DataDirArg); dir != "" {
		args = append(args, "-data-dir", dir)
	}
	return cmd, args
}

// FormatMCPJSONConfig formats a standard mcpServers JSON snippet compatible with Antigravity.
func FormatMCPJSONConfig(info MCPCapability) string {
	cmd, args := mcpCommandAndArgs(info)
	payload := struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}{
		MCPServers: map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		}{
			"aion": {
				Command: cmd,
				Args:    args,
			},
		},
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

// FormatMCPLaunchCommand formats the standalone Aion stdio MCP launch command for display or manual copy.
func FormatMCPLaunchCommand(info MCPCapability) string {
	return formatMCPLaunchCommand(info, runtime.GOOS)
}

func formatMCPLaunchCommand(info MCPCapability, platform string) string {
	cmd, args := mcpCommandAndArgs(info)
	parts := make([]string, 0, 2+len(args))
	if platform == "windows" {
		parts = append(parts, "&")
	}
	parts = append(parts, commandQuote(cmd, platform))
	for _, a := range args {
		parts = append(parts, commandQuote(a, platform))
	}
	return strings.Join(parts, " ")
}

// FormatCodexMCPCommand formats a shell command that registers Aion as a stdio MCP server in Codex.
func FormatCodexMCPCommand(info MCPCapability) string {
	return formatCodexMCPCommand(info, runtime.GOOS)
}

func formatCodexMCPCommand(info MCPCapability, platform string) string {
	cmd, args := mcpCommandAndArgs(info)
	parts := make([]string, 0, 5+len(args))
	parts = append(parts, "codex", "mcp", "add", "aion", "--", commandQuote(cmd, platform))
	for _, a := range args {
		parts = append(parts, commandQuote(a, platform))
	}
	return strings.Join(parts, " ")
}

// FormatClaudeCodeMCPCommand formats a shell command that registers Aion as a user-scope stdio MCP server in Claude Code.
func FormatClaudeCodeMCPCommand(info MCPCapability) string {
	return formatClaudeCodeMCPCommand(info, runtime.GOOS)
}

func formatClaudeCodeMCPCommand(info MCPCapability, platform string) string {
	cmd, args := mcpCommandAndArgs(info)
	parts := make([]string, 0, 7+len(args))
	parts = append(parts, "claude", "mcp", "add", "--scope", "user", "aion", "--", commandQuote(cmd, platform))
	for _, a := range args {
		parts = append(parts, commandQuote(a, platform))
	}
	return strings.Join(parts, " ")
}

// FormatCLISymlinkCommand formats the platform CLI installation command.
func FormatCLISymlinkCommand(info MCPCapability) string {
	return formatCLIInstallCommand(info, runtime.GOOS)
}

func formatCLIInstallCommand(info MCPCapability, platform string) string {
	cmd, _ := mcpCommandAndArgs(info)
	if platform == "windows" {
		return "$bin = [IO.Path]::GetDirectoryName(" + powershellQuote(cmd) + "); " +
			"$userPath = [Environment]::GetEnvironmentVariable('Path', 'User'); " +
			"if ($bin -notin ($userPath -split ';')) { [Environment]::SetEnvironmentVariable('Path', ($bin + ';' + $userPath), 'User') }; " +
			"$env:Path = $bin + ';' + $env:Path"
	}
	return "mkdir -p ~/.local/bin && ln -sf " + shellQuote(cmd) + " ~/.local/bin/aion"
}

func powershellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func commandQuote(s, platform string) string {
	if platform == "windows" {
		return powershellQuote(s)
	}
	return shellQuote(s)
}

func cliInstallButtonLabel() string {
	if runtime.GOOS == "windows" {
		return "复制 CLI 安装命令（PowerShell）"
	}
	return "复制 CLI 软链命令"
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '/' || r == '.' || r == '-' || r == '_' || r == ':' || r == '@') {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type integrationFeedback struct {
	Type        alertType
	Title       string
	Description string
}

type integrationTargetSpec struct {
	target            IntegrationTarget
	name              string
	defaultPathUnix   string
	defaultPathWin    string
	configuredLabel   string
	unconfiguredLabel string
	applyLabel        string
	updateLabel       string
	reapplyLabel      string
	applyingLabel     string
	applyActionLabel  string
	copyActionLabel   func() string
	copyContent       func(MCPCapability) string
	copyFeedbackTitle string
	copyFeedbackDesc  func(displayPath string) string
	applySuccessTitle string
	applyErrorTitle   string
}

var integrationTargetSpecs = []integrationTargetSpec{
	{
		target:            IntegrationAntigravity,
		name:              "Antigravity",
		defaultPathUnix:   "~/.gemini/config/mcp_config.json",
		defaultPathWin:    `%USERPROFILE%\.gemini\config\mcp_config.json`,
		configuredLabel:   "已接入",
		unconfiguredLabel: "未配置",
		applyLabel:        "导入",
		updateLabel:       "更新配置",
		reapplyLabel:      "重新导入",
		applyingLabel:     "导入中...",
		applyActionLabel:  "导入到 Antigravity",
		copyActionLabel:   func() string { return "复制 Antigravity 配置" },
		copyContent:       FormatMCPJSONConfig,
		copyFeedbackTitle: "已复制 Antigravity 配置",
		copyFeedbackDesc: func(displayPath string) string {
			return "可手动粘贴到 " + displayPath
		},
		applySuccessTitle: "已导入到 Antigravity",
		applyErrorTitle:   "导入 Antigravity 配置失败",
	},
	{
		target:            IntegrationCodex,
		name:              "Codex",
		defaultPathUnix:   "~/.codex/config.toml",
		defaultPathWin:    `%USERPROFILE%\.codex\config.toml`,
		configuredLabel:   "已接入",
		unconfiguredLabel: "未配置",
		applyLabel:        "导入",
		updateLabel:       "更新配置",
		reapplyLabel:      "重新导入",
		applyingLabel:     "导入中...",
		applyActionLabel:  "导入到 Codex",
		copyActionLabel:   func() string { return "复制 Codex 命令" },
		copyContent:       FormatCodexMCPCommand,
		copyFeedbackTitle: "已复制 Codex 注册命令",
		copyFeedbackDesc: func(displayPath string) string {
			return "可在终端执行，或直接点击导入写入 " + displayPath
		},
		applySuccessTitle: "已导入到 Codex",
		applyErrorTitle:   "导入 Codex 配置失败",
	},
	{
		target:            IntegrationClaudeCode,
		name:              "Claude Code",
		defaultPathUnix:   "~/.claude.json",
		defaultPathWin:    `%USERPROFILE%\.claude.json`,
		configuredLabel:   "已接入",
		unconfiguredLabel: "未配置",
		applyLabel:        "导入",
		updateLabel:       "更新配置",
		reapplyLabel:      "重新导入",
		applyingLabel:     "导入中...",
		applyActionLabel:  "导入到 Claude Code",
		copyActionLabel:   func() string { return "复制 Claude Code 命令" },
		copyContent:       FormatClaudeCodeMCPCommand,
		copyFeedbackTitle: "已复制 Claude Code 注册命令",
		copyFeedbackDesc: func(displayPath string) string {
			return "可在终端执行，或直接点击导入写入 " + displayPath
		},
		applySuccessTitle: "已导入到 Claude Code",
		applyErrorTitle:   "导入 Claude Code 配置失败",
	},
	{
		target:            IntegrationCLI,
		name:              "本地 CLI",
		defaultPathUnix:   "~/.local/bin/aion",
		defaultPathWin:    "用户 PATH",
		configuredLabel:   "已安装",
		unconfiguredLabel: "未安装",
		applyLabel:        "安装",
		updateLabel:       "更新",
		reapplyLabel:      "重新安装",
		applyingLabel:     "安装中...",
		applyActionLabel:  "安装本地 CLI",
		copyActionLabel:   cliInstallButtonLabel,
		copyContent:       FormatCLISymlinkCommand,
		copyFeedbackTitle: "已复制 CLI 安装命令",
		copyFeedbackDesc: func(displayPath string) string {
			if runtime.GOOS == "windows" {
				return "可在 PowerShell 中运行，将 Aion 所在目录加入用户 PATH"
			}
			return "可在终端运行，在 " + displayPath + " 创建命令软链"
		},
		applySuccessTitle: "已安装本地 CLI",
		applyErrorTitle:   "安装本地 CLI 失败",
	},
}

func specForIntegrationTarget(target IntegrationTarget) (integrationTargetSpec, bool) {
	for _, spec := range integrationTargetSpecs {
		if spec.target == target {
			return spec, true
		}
	}
	return integrationTargetSpec{}, false
}

func (s integrationTargetSpec) displayPath(st IntegrationState) string {
	if p := strings.TrimSpace(st.DisplayPath); p != "" {
		return p
	}
	if p := strings.TrimSpace(st.ConfigPath); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		return s.defaultPathWin
	}
	return s.defaultPathUnix
}

// IntegrationState returns the last probed or applied status for a local integration target.
func (w *Workbench) IntegrationState(target IntegrationTarget) IntegrationState {
	if w.integrationStates == nil {
		return IntegrationState{Target: target}
	}
	st, ok := w.integrationStates[target]
	if !ok {
		return IntegrationState{Target: target}
	}
	return st
}

// RefreshLocalIntegrations re-probes local agent MCP configs and CLI status off the UI thread.
func (w *Workbench) RefreshLocalIntegrations() {
	w.probeLocalIntegrations(true)
}

func (w *Workbench) probeLocalIntegrations(async bool) {
	probeFn := w.host.ProbeLocalIntegrations
	if probeFn == nil {
		return
	}
	info := w.MCPCapability()
	w.integrationProbeSeq++
	seq := w.integrationProbeSeq
	w.integrationProbing = true
	capturedVer := maps.Clone(w.integrationTargetVer)

	finish := func(states []IntegrationState) {
		if seq != w.integrationProbeSeq {
			return
		}
		w.integrationProbing = false
		if w.integrationStates == nil {
			w.integrationStates = make(map[IntegrationTarget]IntegrationState)
		}
		for _, st := range states {
			if w.integrationApplying[st.Target] {
				continue
			}
			if w.integrationTargetVer[st.Target] != capturedVer[st.Target] {
				continue
			}
			w.integrationStates[st.Target] = st
		}
	}

	if async && w.host.Dispatch != nil {
		dispatch := w.host.Dispatch
		w.taskWG.Go(func() {
			states := probeFn(info)
			dispatch(func() {
				finish(states)
			})
		})
		return
	}
	finish(probeFn(info))
}

// ApplyLocalIntegration writes or updates the user-level MCP config or CLI installation for target.
func (w *Workbench) ApplyLocalIntegration(target IntegrationTarget) {
	spec, ok := specForIntegrationTarget(target)
	if !ok {
		return
	}
	if w.integrationApplying[target] {
		return
	}
	applyFn := w.host.ApplyLocalIntegration
	if applyFn == nil {
		w.integrationFeedback = &integrationFeedback{
			Type:        alertWarning,
			Title:       spec.name + " 暂不支持自动导入",
			Description: "当前环境未启用本地配置写入，请点击右侧复制按钮手动配置。",
		}
		return
	}
	if w.integrationApplying == nil {
		w.integrationApplying = make(map[IntegrationTarget]bool)
	}
	if w.integrationTargetVer == nil {
		w.integrationTargetVer = make(map[IntegrationTarget]uint64)
	}
	if w.integrationStates == nil {
		w.integrationStates = make(map[IntegrationTarget]IntegrationState)
	}

	info := w.MCPCapability()
	w.integrationApplying[target] = true
	w.integrationTargetVer[target]++
	w.integrationFeedback = nil

	finish := func(st IntegrationState, err error) {
		delete(w.integrationApplying, target)
		w.integrationTargetVer[target]++
		if err != nil {
			if st.Status != "" || st.ConfigPath != "" || st.DisplayPath != "" {
				if st.Target == "" {
					st.Target = target
				}
				if st.Status == "" {
					st.Status = IntegrationStatusError
				}
				w.integrationStates[target] = st
			}
			w.integrationFeedback = &integrationFeedback{
				Type:        alertError,
				Title:       spec.applyErrorTitle,
				Description: err.Error(),
			}
			return
		}
		if st.Target == "" {
			st.Target = target
		}
		if st.Status == "" {
			st.Status = IntegrationStatusConfigured
		}
		w.integrationStates[target] = st
		path := spec.displayPath(st)
		var desc string
		if target == IntegrationCLI {
			if runtime.GOOS == "windows" {
				dir := strings.TrimSpace(st.ConfigPath)
				if dir == "" {
					dir = path
				}
				desc = fmt.Sprintf("已将 %s 加入用户 PATH，新开终端后即可直接运行 aion 命令。", dir)
			} else {
				desc = fmt.Sprintf("已创建软链 %s（若终端尚未识别，请确保 ~/.local/bin 在 PATH 中）。", path)
			}
		} else {
			desc = fmt.Sprintf("已写入 %s（若 %s 已打开，请刷新 MCP 或重启生效）。", path, spec.name)
		}
		w.integrationFeedback = &integrationFeedback{
			Type:        alertSuccess,
			Title:       spec.applySuccessTitle,
			Description: desc,
		}
	}

	if dispatch := w.host.Dispatch; dispatch != nil {
		w.taskWG.Go(func() {
			st, err := applyFn(target, info)
			dispatch(func() {
				finish(st, err)
			})
		})
		return
	}
	st, err := applyFn(target, info)
	finish(st, err)
}

func (w *Workbench) setIntegrationCopyFeedback(title, desc string) {
	w.integrationFeedback = &integrationFeedback{
		Type:        alertSuccess,
		Title:       title,
		Description: desc,
	}
}
