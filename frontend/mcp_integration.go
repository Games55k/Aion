package frontend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// IntegrationTarget identifies a supported local AI agent or CLI integration target.
type IntegrationTarget string

const (
	IntegrationAntigravity IntegrationTarget = "antigravity"
	IntegrationCodex       IntegrationTarget = "codex"
	IntegrationClaudeCode  IntegrationTarget = "claude_code"
	IntegrationCLI         IntegrationTarget = "cli"
)

var allIntegrationTargets = []IntegrationTarget{
	IntegrationAntigravity,
	IntegrationCodex,
	IntegrationClaudeCode,
	IntegrationCLI,
}

// IntegrationStatus reports whether Aion is configured for a local agent or CLI target.
type IntegrationStatus string

const (
	IntegrationStatusUnknown      IntegrationStatus = ""
	IntegrationStatusUnconfigured IntegrationStatus = "unconfigured"
	IntegrationStatusConfigured   IntegrationStatus = "configured"
	IntegrationStatusOutdated     IntegrationStatus = "outdated"
	IntegrationStatusError        IntegrationStatus = "error"
)

// IntegrationState describes the probed or updated state of a local integration target.
type IntegrationState struct {
	Target      IntegrationTarget
	Status      IntegrationStatus
	ConfigPath  string
	DisplayPath string
	Detail      string
}

const maxIntegrationConfigBytes = 4 << 20 // 4 MiB safety ceiling for user config files

type integrationEnv struct {
	homeDir      string
	getenv       func(string) string
	goos         string
	winPathRead  func() (value string, expand bool, exists bool, err error)
	winPathWrite func(value string, expand bool) error
	winExpand    func(string) (string, error)
}

func resolvedMCPCommandAndArgs(info MCPCapability) (string, []string, error) {
	cmd := strings.TrimSpace(info.ExecutablePath)
	if cmd == "" {
		return "", nil, errors.New("无法确定当前 Aion 可执行文件路径")
	}
	if !filepath.IsAbs(cmd) {
		return "", nil, fmt.Errorf("当前可执行文件路径不是绝对路径: %s", cmd)
	}
	args := []string{"mcp"}
	if dir := strings.TrimSpace(info.DataDirArg); dir != "" {
		args = append(args, "-data-dir", dir)
	}
	return cmd, args, nil
}

func defaultIntegrationEnv() (integrationEnv, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return integrationEnv{}, fmt.Errorf("无法定位用户主目录: %w", err)
	}
	return integrationEnv{
		homeDir: home,
		getenv:  os.Getenv,
		goos:    runtime.GOOS,
	}, nil
}

// DefaultProbeLocalIntegrations inspects Antigravity, Codex, Claude Code, and local CLI status on the host.
func DefaultProbeLocalIntegrations(info MCPCapability) []IntegrationState {
	env, err := defaultIntegrationEnv()
	if err != nil {
		out := make([]IntegrationState, 0, len(allIntegrationTargets))
		for _, target := range allIntegrationTargets {
			out = append(out, IntegrationState{
				Target: target,
				Status: IntegrationStatusError,
				Detail: err.Error(),
			})
		}
		return out
	}
	return probeLocalIntegrations(env, info)
}

// DefaultApplyLocalIntegration writes or updates the configuration for a single local target on the host.
func DefaultApplyLocalIntegration(target IntegrationTarget, info MCPCapability) (IntegrationState, error) {
	env, err := defaultIntegrationEnv()
	if err != nil {
		return IntegrationState{
			Target: target,
			Status: IntegrationStatusError,
			Detail: err.Error(),
		}, err
	}
	return applyLocalIntegration(env, target, info)
}

func probeLocalIntegrations(env integrationEnv, info MCPCapability) []IntegrationState {
	out := make([]IntegrationState, 0, len(allIntegrationTargets))
	for _, target := range allIntegrationTargets {
		out = append(out, probeLocalIntegration(env, target, info))
	}
	return out
}

func probeLocalIntegration(env integrationEnv, target IntegrationTarget, info MCPCapability) IntegrationState {
	switch target {
	case IntegrationAntigravity:
		return probeJSONAgentIntegration(env, target, antigravityConfigPath(env), info)
	case IntegrationClaudeCode:
		path, err := claudeCodeConfigPath(env)
		if err != nil {
			return IntegrationState{Target: target, Status: IntegrationStatusError, Detail: err.Error()}
		}
		return probeJSONAgentIntegration(env, target, path, info)
	case IntegrationCodex:
		return probeCodexIntegration(env, info)
	case IntegrationCLI:
		return probeLocalCLI(env, info)
	default:
		return IntegrationState{
			Target: target,
			Status: IntegrationStatusError,
			Detail: fmt.Sprintf("不支持的接入目标: %s", target),
		}
	}
}

func applyLocalIntegration(env integrationEnv, target IntegrationTarget, info MCPCapability) (IntegrationState, error) {
	switch target {
	case IntegrationAntigravity:
		return applyJSONAgentIntegration(env, target, antigravityConfigPath(env), info, false)
	case IntegrationClaudeCode:
		path, err := claudeCodeConfigPath(env)
		if err != nil {
			return IntegrationState{Target: target, Status: IntegrationStatusError, Detail: err.Error()}, err
		}
		return applyJSONAgentIntegration(env, target, path, info, true)
	case IntegrationCodex:
		return applyCodexIntegration(env, info)
	case IntegrationCLI:
		return applyLocalCLI(env, info)
	default:
		err := fmt.Errorf("不支持的接入目标: %s", target)
		return IntegrationState{Target: target, Status: IntegrationStatusError, Detail: err.Error()}, err
	}
}

func antigravityConfigPath(env integrationEnv) string {
	primary := filepath.Join(env.homeDir, ".gemini", "config", "mcp_config.json")
	migrated := filepath.Join(env.homeDir, ".gemini", "config", ".migrated")
	legacy := filepath.Join(env.homeDir, ".gemini", "antigravity", "mcp_config.json")
	if !pathExistsLstat(primary) && !pathExistsLstat(migrated) && pathExistsLstat(legacy) {
		return legacy
	}
	return primary
}

func codexConfigPath(env integrationEnv) (string, error) {
	if env.getenv != nil {
		if custom := strings.TrimSpace(env.getenv("CODEX_HOME")); custom != "" {
			dir := expandHomePrefix(custom, env.homeDir)
			if !filepath.IsAbs(dir) {
				return "", fmt.Errorf("环境变量 CODEX_HOME 不是绝对路径: %s", custom)
			}
			return filepath.Join(dir, "config.toml"), nil
		}
	}
	return filepath.Join(env.homeDir, ".codex", "config.toml"), nil
}

func claudeCodeConfigPath(env integrationEnv) (string, error) {
	if env.getenv != nil {
		if custom := strings.TrimSpace(env.getenv("CLAUDE_CONFIG_DIR")); custom != "" {
			dir := expandHomePrefix(custom, env.homeDir)
			if !filepath.IsAbs(dir) {
				return "", fmt.Errorf("环境变量 CLAUDE_CONFIG_DIR 不是绝对路径: %s", custom)
			}
			return filepath.Join(dir, ".claude.json"), nil
		}
	}
	return filepath.Join(env.homeDir, ".claude.json"), nil
}

func expandHomePrefix(path, homeDir string) string {
	if path == "~" {
		return homeDir
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return filepath.Join(homeDir, path[2:])
	}
	return filepath.Clean(path)
}

func pathExistsLstat(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func shortIntegrationPath(path string, env integrationEnv) string {
	clean := filepath.Clean(path)
	if env.homeDir == "" {
		return clean
	}
	home := filepath.Clean(env.homeDir)
	if clean == home {
		if env.goos == "windows" {
			return "%USERPROFILE%"
		}
		return "~"
	}
	prefix := home + string(filepath.Separator)
	if env.goos == "windows" {
		if len(clean) > len(prefix) && strings.EqualFold(clean[:len(prefix)], prefix) {
			return `%USERPROFILE%\` + clean[len(prefix):]
		}
		return clean
	}
	if strings.HasPrefix(clean, prefix) {
		return "~/" + filepath.ToSlash(clean[len(prefix):])
	}
	return clean
}

func probeJSONAgentIntegration(env integrationEnv, target IntegrationTarget, path string, info MCPCapability) IntegrationState {
	state := IntegrationState{
		Target:      target,
		ConfigPath:  path,
		DisplayPath: shortIntegrationPath(path, env),
	}
	wantCmd, wantArgs, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state
	}
	data, _, exists, err := readRegularFileBounded(path)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state
	}
	if !exists {
		state.Status = IntegrationStatusUnconfigured
		return state
	}
	state.Status, state.Detail = probeMCPJSON(data, wantCmd, wantArgs)
	return state
}

func applyJSONAgentIntegration(env integrationEnv, target IntegrationTarget, path string, info MCPCapability, includeStdioType bool) (IntegrationState, error) {
	state := IntegrationState{
		Target:      target,
		ConfigPath:  path,
		DisplayPath: shortIntegrationPath(path, env),
	}
	wantCmd, wantArgs, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	data, perm, exists, err := readRegularFileBounded(path)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	if !exists {
		perm = 0600
	}
	updated, err := upsertMCPJSON(data, wantCmd, wantArgs, includeStdioType)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	if err := writeFileAtomicRegular(path, updated, perm); err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	state.Status = IntegrationStatusConfigured
	state.Detail = ""
	return state, nil
}

func probeCodexIntegration(env integrationEnv, info MCPCapability) IntegrationState {
	path, err := codexConfigPath(env)
	if err != nil {
		return IntegrationState{
			Target: IntegrationCodex,
			Status: IntegrationStatusError,
			Detail: err.Error(),
		}
	}
	state := IntegrationState{
		Target:      IntegrationCodex,
		ConfigPath:  path,
		DisplayPath: shortIntegrationPath(path, env),
	}
	wantCmd, wantArgs, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state
	}
	data, _, exists, err := readRegularFileBounded(path)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state
	}
	if !exists {
		state.Status = IntegrationStatusUnconfigured
		return state
	}
	state.Status, state.Detail = probeCodexTOML(data, wantCmd, wantArgs)
	return state
}

func applyCodexIntegration(env integrationEnv, info MCPCapability) (IntegrationState, error) {
	path, err := codexConfigPath(env)
	if err != nil {
		return IntegrationState{
			Target: IntegrationCodex,
			Status: IntegrationStatusError,
			Detail: err.Error(),
		}, err
	}
	state := IntegrationState{
		Target:      IntegrationCodex,
		ConfigPath:  path,
		DisplayPath: shortIntegrationPath(path, env),
	}
	wantCmd, wantArgs, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	data, perm, exists, err := readRegularFileBounded(path)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	if !exists {
		perm = 0600
	}
	updated, err := upsertCodexTOML(data, wantCmd, wantArgs)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	if err := writeFileAtomicRegular(path, updated, perm); err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	state.Status = IntegrationStatusConfigured
	state.Detail = ""
	return state, nil
}

func probeMCPJSON(data []byte, wantCmd string, wantArgs []string) (IntegrationStatus, string) {
	clean := bytes.TrimSpace(stripUTF8BOM(data))
	if len(clean) == 0 {
		return IntegrationStatusUnconfigured, ""
	}
	if clean[0] != '{' {
		return IntegrationStatusError, "配置文件根节点不是 JSON 对象"
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(clean, &root); err != nil {
		return IntegrationStatusError, fmt.Sprintf("JSON 解析失败: %v", err)
	}
	rawServers, ok := root["mcpServers"]
	if !ok || len(bytes.TrimSpace(rawServers)) == 0 || bytes.Equal(bytes.TrimSpace(rawServers), []byte("null")) {
		return IntegrationStatusUnconfigured, ""
	}
	trimmedServers := bytes.TrimSpace(rawServers)
	if trimmedServers[0] != '{' {
		return IntegrationStatusError, "mcpServers 字段不是 JSON 对象"
	}
	var servers map[string]json.RawMessage
	if err := json.Unmarshal(trimmedServers, &servers); err != nil {
		return IntegrationStatusError, fmt.Sprintf("mcpServers 解析失败: %v", err)
	}
	rawAion, ok := servers["aion"]
	if !ok || len(bytes.TrimSpace(rawAion)) == 0 || bytes.Equal(bytes.TrimSpace(rawAion), []byte("null")) {
		return IntegrationStatusUnconfigured, ""
	}
	trimmedAion := bytes.TrimSpace(rawAion)
	if trimmedAion[0] != '{' {
		return IntegrationStatusError, "mcpServers.aion 不是 JSON 对象"
	}
	var entry struct {
		Type      string   `json:"type"`
		Command   string   `json:"command"`
		Args      []string `json:"args"`
		URL       string   `json:"url"`
		ServerURL string   `json:"serverUrl"`
		Disabled  bool     `json:"disabled"`
	}
	if err := json.Unmarshal(trimmedAion, &entry); err != nil {
		return IntegrationStatusError, fmt.Sprintf("mcpServers.aion 解析失败: %v", err)
	}
	if entry.Disabled {
		return IntegrationStatusOutdated, "当前配置已禁用"
	}
	if strings.TrimSpace(entry.URL) != "" || strings.TrimSpace(entry.ServerURL) != "" {
		return IntegrationStatusOutdated, "当前为远程 URL 配置，需更新为本地 stdio"
	}
	if entry.Type != "" && entry.Type != "stdio" {
		return IntegrationStatusOutdated, "当前传输方式不是 stdio"
	}
	if entry.Command == wantCmd && slices.Equal(entry.Args, wantArgs) {
		return IntegrationStatusConfigured, ""
	}
	if entry.Command != "" && entry.Command != wantCmd {
		return IntegrationStatusOutdated, "当前指向 " + entry.Command
	}
	return IntegrationStatusOutdated, "当前指向其他实例或数据目录"
}

func upsertMCPJSON(data []byte, wantCmd string, wantArgs []string, includeStdioType bool) ([]byte, error) {
	clean := bytes.TrimSpace(stripUTF8BOM(data))
	root := make(map[string]json.RawMessage)
	if len(clean) > 0 {
		if clean[0] != '{' {
			return nil, errors.New("配置文件根节点不是 JSON 对象，未自动覆盖")
		}
		if err := json.Unmarshal(clean, &root); err != nil {
			return nil, fmt.Errorf("现有 JSON 配置解析失败，未自动覆盖: %w", err)
		}
	}

	servers := make(map[string]json.RawMessage)
	if rawServers, ok := root["mcpServers"]; ok {
		trimmed := bytes.TrimSpace(rawServers)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			if trimmed[0] != '{' {
				return nil, errors.New("现有配置中的 mcpServers 不是 JSON 对象，未自动覆盖")
			}
			if err := json.Unmarshal(trimmed, &servers); err != nil {
				return nil, fmt.Errorf("现有 mcpServers 解析失败，未自动覆盖: %w", err)
			}
		}
	}

	aionObj := make(map[string]json.RawMessage)
	if rawAion, ok := servers["aion"]; ok {
		trimmed := bytes.TrimSpace(rawAion)
		if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			if trimmed[0] != '{' {
				return nil, errors.New("现有配置中的 mcpServers.aion 不是 JSON 对象，未自动覆盖")
			}
			if err := json.Unmarshal(trimmed, &aionObj); err != nil {
				return nil, fmt.Errorf("现有 mcpServers.aion 解析失败，未自动覆盖: %w", err)
			}
		}
	}
	delete(aionObj, "url")
	delete(aionObj, "serverUrl")
	delete(aionObj, "disabled")
	if includeStdioType {
		typeRaw, _ := json.Marshal("stdio")
		aionObj["type"] = typeRaw
	} else {
		delete(aionObj, "type")
	}

	cmdRaw, err := json.Marshal(wantCmd)
	if err != nil {
		return nil, err
	}
	argsRaw, err := json.Marshal(wantArgs)
	if err != nil {
		return nil, err
	}
	aionObj["command"] = cmdRaw
	aionObj["args"] = argsRaw

	aionBytes, err := json.Marshal(aionObj)
	if err != nil {
		return nil, err
	}
	servers["aion"] = aionBytes

	serversBytes, err := json.Marshal(servers)
	if err != nil {
		return nil, err
	}
	root["mcpServers"] = serversBytes

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	out = append(out, '\n')

	if st, detail := probeMCPJSON(out, wantCmd, wantArgs); st != IntegrationStatusConfigured {
		return nil, fmt.Errorf("更新后的 JSON 配置自检失败: %s", detail)
	}
	return out, nil
}

func readRegularFileBounded(path string) ([]byte, os.FileMode, bool, error) {
	linfo, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, false, nil
		}
		return nil, 0, false, err
	}
	if !linfo.Mode().IsRegular() {
		return nil, 0, true, errors.New("目标配置文件不是普通文件（例如符号链接或目录），为安全起见未自动修改，请使用复制按钮手动配置")
	}
	if linfo.Size() > maxIntegrationConfigBytes {
		return nil, 0, true, errors.New("目标配置文件超过 4 MiB 上限，为安全起见未自动修改")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, true, err
	}
	defer f.Close()

	finfo, err := f.Stat()
	if err != nil {
		return nil, 0, true, err
	}
	if !finfo.Mode().IsRegular() || !os.SameFile(linfo, finfo) {
		return nil, 0, true, errors.New("读取期间目标配置文件发生变化或不再是普通文件，已取消")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxIntegrationConfigBytes+1))
	if err != nil {
		return nil, 0, true, err
	}
	if int64(len(data)) > maxIntegrationConfigBytes {
		return nil, 0, true, errors.New("目标配置文件超过 4 MiB 上限，为安全起见未自动修改")
	}
	return data, linfo.Mode().Perm(), true, nil
}

func writeFileAtomicRegular(path string, data []byte, perm os.FileMode) error {
	if perm == 0 {
		perm = 0600
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("目标配置文件不是普通文件（例如符号链接或目录），为安全起见未自动覆盖")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".aion-mcp-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()

	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(perm); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("设置配置文件权限失败: %w", err)
		}
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入临时配置文件失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("落盘临时配置文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时配置文件失败: %w", err)
	}

	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("提交前检测到目标配置文件不再是普通文件，已取消覆盖")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("替换配置文件失败: %w", err)
	}
	committed = true
	return nil
}

func normalizeWindowsPathEntry(entry string) string {
	s := strings.TrimSpace(entry)
	s = strings.Trim(s, `"`)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "/", `\`)
	// Preserve drive root like `C:\`, strip trailing backslashes from regular directories.
	for len(s) > 3 && strings.HasSuffix(s, `\`) {
		s = strings.TrimSuffix(s, `\`)
	}
	return s
}

func windowsPathContainsDir(pathEnv, dir string) bool {
	want := normalizeWindowsPathEntry(dir)
	if want == "" {
		return false
	}
	for _, part := range strings.Split(pathEnv, ";") {
		if strings.EqualFold(normalizeWindowsPathEntry(part), want) {
			return true
		}
	}
	return false
}

func mergeWindowsUserPath(existing, dir string) (string, bool) {
	want := normalizeWindowsPathEntry(dir)
	if want == "" {
		return existing, false
	}
	if windowsPathContainsDir(existing, want) {
		return existing, false
	}
	trimmed := strings.Trim(existing, ";")
	if strings.TrimSpace(trimmed) == "" {
		return want, true
	}
	return want + ";" + trimmed, true
}
