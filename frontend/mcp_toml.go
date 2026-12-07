package frontend

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

func stripUTF8BOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}) }

func validateCodexTOML(data []byte) (map[string]any, bool, error) {
	clean := stripUTF8BOM(data)
	if len(bytes.TrimSpace(clean)) == 0 {
		return nil, false, nil
	}
	var doc struct {
		MCPServers any `toml:"mcp_servers"`
	}
	if _, err := toml.Decode(string(clean), &doc); err != nil {
		return nil, false, fmt.Errorf("config.toml 解析失败: %w", err)
	}
	if doc.MCPServers == nil {
		return nil, false, nil
	}
	servers, ok := doc.MCPServers.(map[string]any)
	if !ok {
		return nil, false, errors.New("config.toml 中 mcp_servers 不是标准表定义，未自动覆盖")
	}
	rawAion, exists := servers["aion"]
	if !exists {
		return nil, false, nil
	}
	aionMap, ok := rawAion.(map[string]any)
	if !ok {
		return nil, false, errors.New("config.toml 中 mcp_servers.aion 不是标准表定义，未自动覆盖")
	}
	for _, k := range []string{"command", "args", "url", "enabled"} {
		if _, isMap := aionMap[k].(map[string]any); isMap {
			return nil, false, fmt.Errorf("config.toml 中 mcp_servers.aion.%s 为嵌套表定义，未自动覆盖", k)
		}
	}
	return aionMap, true, nil
}

type tomlSectionSpan struct {
	lines          []string
	lineSep        string
	secStart       int
	secEnd         int
	keyLines       map[string][2]int
	hasKeyConflict bool
}

// scanTOMLLine scans s outside quotes/multiline strings, updating *inML and returning
// the first unquoted '=' index, first '#' index, and net '['/'{' bracket delta.
func scanTOMLLine(s string, inML *string) (eq, comment, delta int) {
	eq, comment = -1, -1
	inD, inS := false, false
	for i := 0; i < len(s); i++ {
		if *inML != "" {
			if strings.HasPrefix(s[i:], *inML) {
				*inML = ""
				i += 2
			}
			continue
		}
		if !inD && !inS {
			if strings.HasPrefix(s[i:], `"""`) || strings.HasPrefix(s[i:], `'''`) {
				*inML = s[i : i+3]
				i += 2
				continue
			}
			if s[i] == '#' {
				comment = i
				break
			}
		}
		switch s[i] {
		case '\\':
			if inD {
				i++
			}
		case '"':
			if !inS {
				inD = !inD
			}
		case '\'':
			if !inD {
				inS = !inS
			}
		case '=':
			if !inD && !inS && eq < 0 {
				eq = i
			}
		case '[', '{':
			if !inD && !inS {
				delta++
			}
		case ']', '}':
			if !inD && !inS {
				delta--
			}
		}
	}
	return eq, comment, delta
}

func normalizeTOMLHeader(s string) string {
	parts := strings.Split(s, ".")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if len(p) >= 2 && ((p[0] == '"' && p[len(p)-1] == '"') || (p[0] == '\'' && p[len(p)-1] == '\'')) {
			p = p[1 : len(p)-1]
		}
		parts[i] = p
	}
	return strings.Join(parts, ".")
}

func scanCodexTOMLLines(data []byte) (tomlSectionSpan, error) {
	text := string(stripUTF8BOM(data))
	sep := pick(strings.Contains(text, "\r\n"), "\r\n", "\n")
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	sp := tomlSectionSpan{lines: lines, lineSep: sep, secStart: -1, secEnd: len(lines), keyLines: map[string][2]int{}}

	var curSec, inML, activeKey string
	depth, activeStart := 0, -1
	for i, line := range lines {
		if inML != "" {
			idx := strings.Index(line, inML)
			if idx < 0 {
				continue
			}
			inML, line = "", line[idx+3:]
		}
		trimmed := strings.TrimSpace(line)
		if depth > 0 {
			_, _, d := scanTOMLLine(line, &inML)
			if depth += d; depth <= 0 {
				depth = 0
				if curSec == "mcp_servers.aion" && activeKey != "" {
					sp.keyLines[activeKey], activeKey = [2]int{activeStart, i + 1}, ""
				}
			}
			continue
		}
		if trimmed == "" || trimmed[0] == '#' {
			continue
		}
		if trimmed[0] == '[' {
			if curSec == "mcp_servers.aion" && sp.secEnd == len(lines) {
				sp.secEnd = i
			}
			_, cmt, _ := scanTOMLLine(trimmed, new(string))
			hdr := trimmed
			if cmt >= 0 {
				hdr = strings.TrimSpace(hdr[:cmt])
			}
			if strings.HasPrefix(hdr, "[[") {
				curSec = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(hdr, "[["), "]]"))
				continue
			}
			curSec = normalizeTOMLHeader(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(hdr, "["), "]")))
			if curSec == "mcp_servers.aion" {
				if sp.secStart >= 0 {
					return sp, errors.New("config.toml 中存在重复的 [mcp_servers.aion]")
				}
				sp.secStart, sp.secEnd = i, len(lines)
			}
			continue
		}
		eq, _, _ := scanTOMLLine(line, new(string))
		if eq < 0 {
			continue
		}
		lhs, rhs := normalizeTOMLHeader(strings.TrimSpace(line[:eq])), strings.TrimSpace(line[eq+1:])
		if (curSec == "" && (lhs == "mcp_servers" || strings.HasPrefix(lhs, "mcp_servers.aion"))) ||
			(curSec == "mcp_servers" && (lhs == "aion" || strings.HasPrefix(lhs, "aion."))) {
			sp.hasKeyConflict = true
		}
		_, _, d := scanTOMLLine(rhs, &inML)
		if curSec == "mcp_servers.aion" {
			if d > 0 {
				activeKey, activeStart, depth = lhs, i, d
			} else {
				sp.keyLines[lhs] = [2]int{i, i + 1}
			}
		} else if d > 0 {
			depth = d
		}
	}
	return sp, nil
}

func probeCodexTOML(data []byte, wantCmd string, wantArgs []string) (IntegrationStatus, string) {
	aionMap, hasAion, err := validateCodexTOML(data)
	if err != nil {
		return IntegrationStatusError, err.Error()
	}
	sp, err := scanCodexTOMLLines(data)
	if err != nil {
		return IntegrationStatusError, err.Error()
	}
	if sp.hasKeyConflict {
		return IntegrationStatusError, "config.toml 中存在非标准内联或点分 mcp_servers.aion 定义，请手动编辑"
	}
	if !hasAion {
		return IntegrationStatusUnconfigured, ""
	}
	en, hasEn := aionMap["enabled"].(bool)
	u, _ := aionMap["url"].(string)
	cmd, _ := aionMap["command"].(string)
	var args []string
	if rawArgs, ok := aionMap["args"].([]any); ok {
		for _, v := range rawArgs {
			s, ok := v.(string)
			if !ok {
				return IntegrationStatusOutdated, "当前 args 包含非字符串项"
			}
			args = append(args, s)
		}
	}
	return probeStdioMCPFields(hasEn && !en, strings.TrimSpace(u) != "", "", cmd, args, wantCmd, wantArgs)
}

func upsertCodexTOML(data []byte, wantCmd string, wantArgs []string) ([]byte, error) {
	if _, _, err := validateCodexTOML(data); err != nil {
		return nil, err
	}
	sp, err := scanCodexTOMLLines(data)
	if err != nil {
		return nil, err
	}
	if sp.hasKeyConflict {
		return nil, errors.New("config.toml 中存在非标准内联或点分 mcp_servers.aion 定义，未自动覆盖")
	}
	cmdLine := "command = " + formatTOMLBasicString(wantCmd)
	argItems := make([]string, len(wantArgs))
	for i, a := range wantArgs {
		argItems[i] = formatTOMLBasicString(a)
	}
	argsLine := "args = [" + strings.Join(argItems, ", ") + "]"

	var outLines []string
	if sp.secStart < 0 {
		outLines = slices.Clone(sp.lines)
		for len(outLines) > 0 && strings.TrimSpace(outLines[len(outLines)-1]) == "" {
			outLines = outLines[:len(outLines)-1]
		}
		if len(outLines) > 0 {
			outLines = append(outLines, "")
		}
		outLines = append(outLines, "[mcp_servers.aion]", cmdLine, argsLine)
	} else {
		skip, replace := map[int]bool{}, map[int]string{}
		mark := func(key, line string) bool {
			r, ok := sp.keyLines[key]
			if !ok {
				return false
			}
			for j := r[0]; j < r[1]; j++ {
				skip[j] = true
			}
			if line != "" {
				replace[r[0]] = line
				delete(skip, r[0])
			}
			return true
		}
		hasCmd, hasArgs := mark("command", cmdLine), mark("args", argsLine)
		mark("url", "")
		mark("enabled", "")
		outLines = append(outLines, sp.lines[:sp.secStart]...)
		for i := sp.secStart; i < sp.secEnd; i++ {
			if skip[i] {
				continue
			}
			if rep, ok := replace[i]; ok {
				outLines = append(outLines, rep)
			} else {
				outLines = append(outLines, sp.lines[i])
			}
		}
		insertAt := len(outLines)
		for insertAt > sp.secStart+1 && strings.TrimSpace(outLines[insertAt-1]) == "" {
			insertAt--
		}
		var missing []string
		if !hasCmd {
			missing = append(missing, cmdLine)
		}
		if !hasArgs {
			missing = append(missing, argsLine)
		}
		outLines = append(slices.Insert(outLines, insertAt, missing...), sp.lines[sp.secEnd:]...)
	}
	out := []byte(strings.Join(outLines, sp.lineSep) + sp.lineSep)
	if st, detail := probeCodexTOML(out, wantCmd, wantArgs); st != IntegrationStatusConfigured {
		return nil, fmt.Errorf("更新后的 config.toml 自检失败: %s", detail)
	}
	return out, nil
}

func formatTOMLBasicString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(buf.String(), "\n")
}
