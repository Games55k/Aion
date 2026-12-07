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

	"aion/backend/store"
)

type IntegrationTarget string

const (
	IntegrationAntigravity IntegrationTarget = "antigravity"
	IntegrationCodex       IntegrationTarget = "codex"
	IntegrationClaudeCode  IntegrationTarget = "claude_code"
	IntegrationCLI         IntegrationTarget = "cli"
)

var allIntegrationTargets = []IntegrationTarget{IntegrationAntigravity, IntegrationCodex, IntegrationClaudeCode, IntegrationCLI}

type IntegrationStatus string

const (
	IntegrationStatusUnknown      IntegrationStatus = ""
	IntegrationStatusUnconfigured IntegrationStatus = "unconfigured"
	IntegrationStatusConfigured   IntegrationStatus = "configured"
	IntegrationStatusOutdated     IntegrationStatus = "outdated"
	IntegrationStatusError        IntegrationStatus = "error"
)

type IntegrationState struct {
	Target                          IntegrationTarget
	Status                          IntegrationStatus
	ConfigPath, DisplayPath, Detail string
}

func (s IntegrationState) withErr(err error) (IntegrationState, error) {
	s.Status, s.Detail = IntegrationStatusError, err.Error()
	return s, err
}

const maxIntegrationConfigBytes = 4 << 20

type integrationEnv struct {
	homeDir, goos string
	getenv        func(string) string
	winPathRead   func() (value string, expand bool, exists bool, err error)
	winPathWrite  func(value string, expand bool) error
	winExpand     func(string) (string, error)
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
	return integrationEnv{homeDir: home, getenv: os.Getenv, goos: runtime.GOOS}, nil
}

func DefaultProbeLocalIntegrations(info MCPCapability) []IntegrationState {
	env, err := defaultIntegrationEnv()
	if err != nil {
		out := make([]IntegrationState, len(allIntegrationTargets))
		for i, target := range allIntegrationTargets {
			out[i] = IntegrationState{Target: target, Status: IntegrationStatusError, Detail: err.Error()}
		}
		return out
	}
	return probeLocalIntegrations(env, info)
}

func DefaultApplyLocalIntegration(target IntegrationTarget, info MCPCapability) (IntegrationState, error) {
	env, err := defaultIntegrationEnv()
	if err != nil {
		return IntegrationState{Target: target}.withErr(err)
	}
	return applyLocalIntegration(env, target, info)
}

func probeLocalIntegrations(env integrationEnv, info MCPCapability) []IntegrationState {
	out := make([]IntegrationState, len(allIntegrationTargets))
	for i, target := range allIntegrationTargets {
		out[i] = probeLocalIntegration(env, target, info)
	}
	return out
}

func envConfigPath(env integrationEnv, envVar, fileName string, defaultParts ...string) (string, error) {
	if env.getenv != nil {
		if custom := strings.TrimSpace(env.getenv(envVar)); custom != "" {
			dir := expandHomePrefix(custom, env.homeDir)
			if !filepath.IsAbs(dir) {
				return "", fmt.Errorf("环境变量 %s 不是绝对路径: %s", envVar, custom)
			}
			return filepath.Join(dir, fileName), nil
		}
	}
	return filepath.Join(append([]string{env.homeDir}, defaultParts...)...), nil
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

func targetConfigPath(env integrationEnv, target IntegrationTarget) (string, error) {
	switch target {
	case IntegrationAntigravity:
		return antigravityConfigPath(env), nil
	case IntegrationCodex:
		return envConfigPath(env, "CODEX_HOME", "config.toml", ".codex", "config.toml")
	case IntegrationClaudeCode:
		return envConfigPath(env, "CLAUDE_CONFIG_DIR", ".claude.json", ".claude.json")
	default:
		return "", fmt.Errorf("不支持的接入目标: %s", target)
	}
}

func prepareIntegrationTarget(env integrationEnv, target IntegrationTarget, info MCPCapability) (IntegrationState, string, []string, []byte, os.FileMode, bool, error) {
	path, err := targetConfigPath(env, target)
	if err != nil {
		st, err := IntegrationState{Target: target}.withErr(err)
		return st, "", nil, nil, 0, false, err
	}
	st := IntegrationState{Target: target, ConfigPath: path, DisplayPath: shortIntegrationPath(path, env)}
	wantCmd, wantArgs, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		st, err = st.withErr(err)
		return st, "", nil, nil, 0, false, err
	}
	data, perm, exists, err := readRegularFileBounded(path)
	if err != nil {
		st, err = st.withErr(err)
		return st, "", nil, nil, 0, false, err
	}
	return st, wantCmd, wantArgs, data, perm, exists, nil
}

func probeLocalIntegration(env integrationEnv, target IntegrationTarget, info MCPCapability) IntegrationState {
	if target == IntegrationCLI {
		return probeLocalCLI(env, info)
	}
	st, wantCmd, wantArgs, data, _, exists, err := prepareIntegrationTarget(env, target, info)
	if err != nil {
		return st
	}
	if !exists {
		st.Status = IntegrationStatusUnconfigured
		return st
	}
	if target == IntegrationCodex {
		st.Status, st.Detail = probeCodexTOML(data, wantCmd, wantArgs)
	} else {
		st.Status, st.Detail = probeMCPJSON(data, wantCmd, wantArgs)
	}
	return st
}

func applyLocalIntegration(env integrationEnv, target IntegrationTarget, info MCPCapability) (IntegrationState, error) {
	if target == IntegrationCLI {
		return applyLocalCLI(env, info)
	}
	st, wantCmd, wantArgs, data, perm, exists, err := prepareIntegrationTarget(env, target, info)
	if err != nil {
		return st, err
	}
	if !exists {
		perm = 0600
	}
	var updated []byte
	if target == IntegrationCodex {
		updated, err = upsertCodexTOML(data, wantCmd, wantArgs)
	} else {
		updated, err = upsertMCPJSON(data, wantCmd, wantArgs, target == IntegrationClaudeCode)
	}
	if err != nil {
		return st.withErr(err)
	}
	if err := writeFileAtomicRegular(st.ConfigPath, updated, perm); err != nil {
		return st.withErr(err)
	}
	st.Status = IntegrationStatusConfigured
	return st, nil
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

func pathExistsLstat(path string) bool { _, err := os.Lstat(path); return err == nil }

func shortIntegrationPath(path string, env integrationEnv) string {
	clean, home := filepath.Clean(path), filepath.Clean(env.homeDir)
	if env.homeDir == "" {
		return clean
	}
	if clean == home {
		return pick(env.goos == "windows", "%USERPROFILE%", "~")
	}
	prefix := home + string(filepath.Separator)
	if env.goos == "windows" {
		return pick(len(clean) > len(prefix) && strings.EqualFold(clean[:len(prefix)], prefix), `%USERPROFILE%\`+clean[len(prefix):], clean)
	}
	if rest, ok := strings.CutPrefix(clean, prefix); ok {
		return "~/" + filepath.ToSlash(rest)
	}
	return clean
}

func unmarshalJSONObject(raw []byte, label string) (map[string]json.RawMessage, bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return map[string]json.RawMessage{}, false, nil
	}
	if trimmed[0] != '{' {
		return nil, true, fmt.Errorf("%s 不是 JSON 对象", label)
	}
	out := make(map[string]json.RawMessage)
	if err := json.Unmarshal(trimmed, &out); err != nil {
		return nil, true, fmt.Errorf("%s 解析失败: %w", label, err)
	}
	return out, true, nil
}

func probeStdioMCPFields(disabled, hasURL bool, transport, cmd string, args []string, wantCmd string, wantArgs []string) (IntegrationStatus, string) {
	switch {
	case disabled:
		return IntegrationStatusOutdated, "当前配置已禁用"
	case hasURL:
		return IntegrationStatusOutdated, "当前为远程 URL 配置，需更新为本地 stdio"
	case transport != "" && transport != "stdio":
		return IntegrationStatusOutdated, "当前传输方式不是 stdio"
	case cmd == wantCmd && slices.Equal(args, wantArgs):
		return IntegrationStatusConfigured, ""
	case cmd != "" && cmd != wantCmd:
		return IntegrationStatusOutdated, "当前指向 " + cmd
	default:
		return IntegrationStatusOutdated, "当前指向其他实例或数据目录"
	}
}

func probeMCPJSON(data []byte, wantCmd string, wantArgs []string) (IntegrationStatus, string) {
	root, ok, err := unmarshalJSONObject(stripUTF8BOM(data), "配置文件根节点")
	if err != nil {
		return IntegrationStatusError, err.Error()
	}
	if !ok {
		return IntegrationStatusUnconfigured, ""
	}
	servers, ok, err := unmarshalJSONObject(root["mcpServers"], "mcpServers")
	if err != nil {
		return IntegrationStatusError, err.Error()
	}
	if !ok {
		return IntegrationStatusUnconfigured, ""
	}
	rawAion := bytes.TrimSpace(servers["aion"])
	if len(rawAion) == 0 || bytes.Equal(rawAion, []byte("null")) {
		return IntegrationStatusUnconfigured, ""
	}
	if rawAion[0] != '{' {
		return IntegrationStatusError, "mcpServers.aion 不是 JSON 对象"
	}
	var e struct {
		Type, Command, URL, ServerURL string
		Args                          []string
		Disabled                      bool
	}
	if err := json.Unmarshal(rawAion, &e); err != nil {
		return IntegrationStatusError, fmt.Sprintf("mcpServers.aion 解析失败: %v", err)
	}
	return probeStdioMCPFields(e.Disabled, strings.TrimSpace(e.URL) != "" || strings.TrimSpace(e.ServerURL) != "", e.Type, e.Command, e.Args, wantCmd, wantArgs)
}

func upsertMCPJSON(data []byte, wantCmd string, wantArgs []string, includeStdioType bool) ([]byte, error) {
	root, _, err := unmarshalJSONObject(stripUTF8BOM(data), "配置文件根节点")
	if err != nil {
		return nil, err
	}
	servers, _, err := unmarshalJSONObject(root["mcpServers"], "mcpServers")
	if err != nil {
		return nil, err
	}
	aionObj, _, err := unmarshalJSONObject(servers["aion"], "mcpServers.aion")
	if err != nil {
		return nil, err
	}
	for _, k := range []string{"url", "serverUrl", "disabled", "type"} {
		delete(aionObj, k)
	}
	if includeStdioType {
		aionObj["type"] = json.RawMessage(`"stdio"`)
	}
	aionObj["command"], _ = json.Marshal(wantCmd)
	aionObj["args"], _ = json.Marshal(wantArgs)
	servers["aion"], _ = json.Marshal(aionObj)
	root["mcpServers"], _ = json.Marshal(servers)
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
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	if !linfo.Mode().IsRegular() {
		return nil, 0, true, errors.New("目标配置文件不是普通文件（例如符号链接或目录），为安全起见未自动修改，请使用复制按钮手动配置")
	}
	if linfo.Size() > maxIntegrationConfigBytes {
		return nil, 0, true, errors.New("目标配置文件超过 4 MiB 上限，为安全起见未自动修改")
	}
	f, err := store.OpenRegular(path)
	if err != nil {
		return nil, 0, true, err
	}
	defer f.Close()
	if finfo, err := f.Stat(); err != nil || !finfo.Mode().IsRegular() || !os.SameFile(linfo, finfo) {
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
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("目标配置文件不是普通文件（例如符号链接或目录），为安全起见未自动覆盖")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if perm == 0 {
		perm = 0600
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	if err := store.AtomicWriteFile(dir, ".aion-mcp-*.tmp", path, data); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(path, perm)
	}
	return nil
}

func normalizeWindowsPathEntry(entry string) string {
	s := strings.ReplaceAll(strings.TrimSpace(strings.Trim(strings.TrimSpace(entry), `"`)), "/", `\`)
	for len(s) > 3 && strings.HasSuffix(s, `\`) {
		s = strings.TrimSuffix(s, `\`)
	}
	return s
}

func windowsPathContainsDir(pathEnv, dir string) bool {
	want := normalizeWindowsPathEntry(dir)
	return want != "" && slices.ContainsFunc(strings.Split(pathEnv, ";"), func(p string) bool { return strings.EqualFold(normalizeWindowsPathEntry(p), want) })
}

func mergeWindowsUserPath(existing, dir string) (string, bool) {
	want := normalizeWindowsPathEntry(dir)
	if want == "" || windowsPathContainsDir(existing, want) {
		return existing, false
	}
	if trimmed := strings.TrimSpace(strings.Trim(existing, ";")); trimmed != "" {
		return want + ";" + trimmed, true
	}
	return want, true
}
