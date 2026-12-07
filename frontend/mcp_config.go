package frontend

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
)

type MCPCapability struct {
	Ready                                             bool
	SocketPath, ExecutablePath, DataDirArg, LastError string
}

func (w *Workbench) MCPCapability() MCPCapability        { return lockedGet(&w.mu, &w.mcpInfo) }
func (w *Workbench) SetMCPCapability(info MCPCapability) { lockedSet(&w.mu, &w.mcpInfo, info) }

func mcpCommandAndArgs(info MCPCapability) (string, []string) {
	cmd := cmp.Or(strings.TrimSpace(info.ExecutablePath), "/Applications/Aion.app/Contents/MacOS/Aion")
	args := []string{"mcp"}
	if dir := strings.TrimSpace(info.DataDirArg); dir != "" {
		args = append(args, "-data-dir", dir)
	}
	return cmd, args
}

func FormatMCPJSONConfig(info MCPCapability) string {
	cmd, args := mcpCommandAndArgs(info)
	type srv struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
	b, _ := json.MarshalIndent(struct {
		MCPServers map[string]srv `json:"mcpServers"`
	}{map[string]srv{"aion": {cmd, args}}}, "", "  ")
	return string(b)
}

func formatQuotedCommand(prefix []string, info MCPCapability, platform string) string {
	cmd, args := mcpCommandAndArgs(info)
	parts := append(append([]string{}, prefix...), commandQuote(cmd, platform))
	for _, a := range args {
		parts = append(parts, commandQuote(a, platform))
	}
	return strings.Join(parts, " ")
}

func FormatMCPLaunchCommand(info MCPCapability) string {
	return formatMCPLaunchCommand(info, runtime.GOOS)
}
func FormatCodexMCPCommand(info MCPCapability) string {
	return formatCodexMCPCommand(info, runtime.GOOS)
}
func FormatClaudeCodeMCPCommand(info MCPCapability) string {
	return formatClaudeCodeMCPCommand(info, runtime.GOOS)
}
func FormatCLISymlinkCommand(info MCPCapability) string {
	return formatCLIInstallCommand(info, runtime.GOOS)
}
func formatCodexMCPCommand(info MCPCapability, p string) string {
	return formatQuotedCommand([]string{"codex", "mcp", "add", "aion", "--"}, info, p)
}
func formatClaudeCodeMCPCommand(info MCPCapability, p string) string {
	return formatQuotedCommand([]string{"claude", "mcp", "add", "--scope", "user", "aion", "--"}, info, p)
}

func formatMCPLaunchCommand(info MCPCapability, platform string) string {
	return formatQuotedCommand(pick(platform == "windows", []string{"&"}, nil), info, platform)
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
	return pick(platform == "windows", powershellQuote, shellQuote)(s)
}
func cliInstallButtonLabel() string {
	return pick(runtime.GOOS == "windows", "复制 CLI 安装命令（PowerShell）", "复制 CLI 软链命令")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("/.-_:@", r)) {
			return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		}
	}
	return s
}

type integrationFeedback struct {
	Type               alertType
	Title, Description string
}

type integrationTargetSpec struct {
	target                                               IntegrationTarget
	name, defaultPathUnix, defaultPathWin                string
	configuredLabel, unconfiguredLabel                   string
	applyLabel, updateLabel, reapplyLabel, applyingLabel string
	applyActionLabel, copyFeedbackTitle                  string
	applySuccessTitle, applyErrorTitle                   string
	copyActionLabel                                      func() string
	copyContent                                          func(MCPCapability) string
	copyFeedbackDesc                                     func(string) string
}

func agentTargetSpec(target IntegrationTarget, name, unixPath, copyBtn, copyTitle string, copyFn func(MCPCapability) string, copyDesc func(string) string) integrationTargetSpec {
	return integrationTargetSpec{
		target: target, name: name, defaultPathUnix: unixPath,
		defaultPathWin:  `%USERPROFILE%\` + strings.ReplaceAll(strings.TrimPrefix(unixPath, "~/"), "/", `\`),
		configuredLabel: "已接入", unconfiguredLabel: "未配置",
		applyLabel: "导入", updateLabel: "更新配置", reapplyLabel: "重新导入", applyingLabel: "导入中...",
		applyActionLabel: "导入到 " + name, copyActionLabel: func() string { return copyBtn },
		copyContent: copyFn, copyFeedbackTitle: copyTitle, copyFeedbackDesc: copyDesc,
		applySuccessTitle: "已导入到 " + name, applyErrorTitle: "导入 " + name + " 配置失败",
	}
}

var integrationTargetSpecs = []integrationTargetSpec{
	agentTargetSpec(IntegrationAntigravity, "Antigravity", "~/.gemini/config/mcp_config.json", "复制 Antigravity 配置", "已复制 Antigravity 配置", FormatMCPJSONConfig, func(p string) string { return "可手动粘贴到 " + p }),
	agentTargetSpec(IntegrationCodex, "Codex", "~/.codex/config.toml", "复制 Codex 命令", "已复制 Codex 注册命令", FormatCodexMCPCommand, func(p string) string { return "可在终端执行，或直接点击导入写入 " + p }),
	agentTargetSpec(IntegrationClaudeCode, "Claude Code", "~/.claude.json", "复制 Claude Code 命令", "已复制 Claude Code 注册命令", FormatClaudeCodeMCPCommand, func(p string) string { return "可在终端执行，或直接点击导入写入 " + p }),
	{
		target: IntegrationCLI, name: "本地 CLI", defaultPathUnix: "~/.local/bin/aion", defaultPathWin: "用户 PATH",
		configuredLabel: "已安装", unconfiguredLabel: "未安装", applyLabel: "安装", updateLabel: "更新", reapplyLabel: "重新安装",
		applyingLabel: "安装中...", applyActionLabel: "安装本地 CLI", copyActionLabel: cliInstallButtonLabel,
		copyContent: FormatCLISymlinkCommand, copyFeedbackTitle: "已复制 CLI 安装命令",
		copyFeedbackDesc: func(p string) string {
			if runtime.GOOS == "windows" {
				return "可在 PowerShell 中运行，将 Aion 所在目录加入用户 PATH"
			}
			return "可在终端运行，在 " + p + " 创建命令软链"
		},
		applySuccessTitle: "已安装本地 CLI", applyErrorTitle: "安装本地 CLI 失败",
	},
}

func (s integrationTargetSpec) displayPath(st IntegrationState) string {
	return cmp.Or(strings.TrimSpace(st.DisplayPath), strings.TrimSpace(st.ConfigPath), pick(runtime.GOOS == "windows", s.defaultPathWin, s.defaultPathUnix))
}

func (w *Workbench) IntegrationState(target IntegrationTarget) IntegrationState {
	if st, ok := w.integrationStates[target]; ok {
		return st
	}
	return IntegrationState{Target: target}
}

func (w *Workbench) RefreshLocalIntegrations() { w.probeLocalIntegrations(true) }

func (w *Workbench) probeLocalIntegrations(async bool) {
	probeFn := w.host.ProbeLocalIntegrations
	if probeFn == nil {
		return
	}
	info := w.MCPCapability()
	w.integrationProbeSeq++
	seq, capturedVer := w.integrationProbeSeq, maps.Clone(w.integrationTargetVer)
	w.integrationProbing = true
	finish := func(states []IntegrationState) {
		if seq != w.integrationProbeSeq {
			return
		}
		w.integrationProbing = false
		if w.integrationStates == nil {
			w.integrationStates = map[IntegrationTarget]IntegrationState{}
		}
		for _, st := range states {
			if !w.integrationApplying[st.Target] && w.integrationTargetVer[st.Target] == capturedVer[st.Target] {
				w.integrationStates[st.Target] = st
			}
		}
	}
	if async && w.host.Dispatch != nil {
		dispatch := w.host.Dispatch
		w.taskWG.Go(func() { states := probeFn(info); dispatch(func() { finish(states) }) })
		return
	}
	finish(probeFn(info))
}

func (w *Workbench) ApplyLocalIntegration(target IntegrationTarget) {
	idx := slices.IndexFunc(integrationTargetSpecs, func(s integrationTargetSpec) bool { return s.target == target })
	if idx < 0 || w.integrationApplying[target] {
		return
	}
	spec, applyFn := integrationTargetSpecs[idx], w.host.ApplyLocalIntegration
	if applyFn == nil {
		w.integrationFeedback = &integrationFeedback{Type: alertWarning, Title: spec.name + " 暂不支持自动导入", Description: "当前环境未启用本地配置写入，请点击右侧复制按钮手动配置。"}
		return
	}
	if w.integrationApplying == nil {
		w.integrationApplying = map[IntegrationTarget]bool{}
	}
	if w.integrationTargetVer == nil {
		w.integrationTargetVer = map[IntegrationTarget]uint64{}
	}
	if w.integrationStates == nil {
		w.integrationStates = map[IntegrationTarget]IntegrationState{}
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
				st.Target, st.Status = cmp.Or(st.Target, target), cmp.Or(st.Status, IntegrationStatusError)
				w.integrationStates[target] = st
			}
			w.integrationFeedback = &integrationFeedback{Type: alertError, Title: spec.applyErrorTitle, Description: err.Error()}
			return
		}
		st.Target, st.Status = cmp.Or(st.Target, target), cmp.Or(st.Status, IntegrationStatusConfigured)
		w.integrationStates[target] = st
		path := spec.displayPath(st)
		desc := fmt.Sprintf("已写入 %s（若 %s 已打开，请刷新 MCP 或重启生效）。", path, spec.name)
		if target == IntegrationCLI {
			desc = pick(runtime.GOOS == "windows",
				fmt.Sprintf("已将 %s 加入用户 PATH，新开终端后即可直接运行 aion 命令。", cmp.Or(strings.TrimSpace(st.ConfigPath), path)),
				fmt.Sprintf("已创建软链 %s（若终端尚未识别，请确保 ~/.local/bin 在 PATH 中）。", path))
		}
		w.integrationFeedback = &integrationFeedback{Type: alertSuccess, Title: spec.applySuccessTitle, Description: desc}
	}
	if dispatch := w.host.Dispatch; dispatch != nil {
		w.taskWG.Go(func() { st, err := applyFn(target, info); dispatch(func() { finish(st, err) }) })
		return
	}
	finish(applyFn(target, info))
}

func (w *Workbench) setIntegrationCopyFeedback(title, desc string) {
	w.integrationFeedback = &integrationFeedback{Type: alertSuccess, Title: title, Description: desc}
}
