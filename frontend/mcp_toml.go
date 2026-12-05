package frontend

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type tomlAssignment struct {
	keys      []string
	startLine int
	endLine   int // exclusive
	rawValue  string
}

type tomlCodexParse struct {
	lines        []string
	lineEnding   string
	trailingNL   bool
	sectionFound bool
	sectionStart int
	sectionEnd   int // exclusive
	assignments  []tomlAssignment
	conflict     bool
}

func probeCodexTOML(data []byte, wantCmd string, wantArgs []string) (IntegrationStatus, string) {
	if len(bytes.TrimSpace(stripUTF8BOM(data))) == 0 {
		return IntegrationStatusUnconfigured, ""
	}
	parsed, err := parseCodexTOML(data)
	if err != nil {
		return IntegrationStatusError, err.Error()
	}
	if parsed.conflict {
		return IntegrationStatusError, "config.toml 中的 mcp_servers.aion 为内联或点分格式，请手动更新"
	}
	if !parsed.sectionFound {
		return IntegrationStatusUnconfigured, ""
	}

	var (
		hasCmd   bool
		gotCmd   string
		hasArgs  bool
		gotArgs  []string
		hasURL   bool
		disabled bool
	)
	for _, a := range parsed.assignments {
		if len(a.keys) != 1 {
			continue
		}
		switch a.keys[0] {
		case "command":
			v, err := parseTOMLStringValue(a.rawValue)
			if err != nil {
				return IntegrationStatusError, fmt.Sprintf("mcp_servers.aion.command 解析失败: %v", err)
			}
			hasCmd = true
			gotCmd = v
		case "args":
			v, err := parseTOMLStringArrayValue(a.rawValue)
			if err != nil {
				return IntegrationStatusError, fmt.Sprintf("mcp_servers.aion.args 解析失败: %v", err)
			}
			hasArgs = true
			gotArgs = v
		case "url":
			hasURL = true
		case "enabled":
			b, err := parseTOMLBoolValue(a.rawValue)
			if err != nil {
				return IntegrationStatusError, fmt.Sprintf("mcp_servers.aion.enabled 解析失败: %v", err)
			}
			disabled = !b
		}
	}

	if hasURL {
		return IntegrationStatusOutdated, "当前为远程 URL 配置，需更新为本地 stdio"
	}
	if disabled {
		return IntegrationStatusOutdated, "当前配置已禁用"
	}
	if hasCmd && hasArgs && gotCmd == wantCmd && slices.Equal(gotArgs, wantArgs) {
		return IntegrationStatusConfigured, ""
	}
	if gotCmd != "" && gotCmd != wantCmd {
		return IntegrationStatusOutdated, "当前指向 " + gotCmd
	}
	return IntegrationStatusOutdated, "当前指向其他实例或数据目录"
}

func upsertCodexTOML(data []byte, wantCmd string, wantArgs []string) ([]byte, error) {
	cmdLine := "command = " + formatTOMLBasicString(wantCmd)
	argsLine := "args = " + formatTOMLStringArray(wantArgs)

	clean := stripUTF8BOM(data)
	if len(bytes.TrimSpace(clean)) == 0 {
		out := []byte("[mcp_servers.aion]\n" + cmdLine + "\n" + argsLine + "\n")
		if st, detail := probeCodexTOML(out, wantCmd, wantArgs); st != IntegrationStatusConfigured {
			return nil, fmt.Errorf("生成的 Codex 配置自检失败: %s", detail)
		}
		return out, nil
	}

	parsed, err := parseCodexTOML(data)
	if err != nil {
		return nil, err
	}
	if parsed.conflict {
		return nil, errors.New("config.toml 中的 mcp_servers.aion 为内联或点分格式，为避免键冲突未自动覆盖，请使用复制按钮手动配置")
	}

	var outLines []string
	if !parsed.sectionFound {
		outLines = append(outLines, parsed.lines...)
		// Trim excess trailing blank lines so we always have a clean single blank separator.
		for len(outLines) > 0 && strings.TrimSpace(outLines[len(outLines)-1]) == "" {
			outLines = outLines[:len(outLines)-1]
		}
		if len(outLines) > 0 {
			outLines = append(outLines, "")
		}
		outLines = append(outLines, "[mcp_servers.aion]", cmdLine, argsLine)
	} else {
		outLines = append(outLines, parsed.lines[:parsed.sectionStart+1]...)
		bodyStart := parsed.sectionStart + 1
		bodyEnd := parsed.sectionEnd

		type editOp struct {
			start   int
			end     int
			replace []string
		}
		var ops []editOp
		hasCmd := false
		hasArgs := false
		for _, a := range parsed.assignments {
			if len(a.keys) != 1 {
				continue
			}
			switch a.keys[0] {
			case "command":
				if !hasCmd {
					ops = append(ops, editOp{start: a.startLine, end: a.endLine, replace: []string{cmdLine}})
					hasCmd = true
				} else {
					ops = append(ops, editOp{start: a.startLine, end: a.endLine})
				}
			case "args":
				if !hasArgs {
					ops = append(ops, editOp{start: a.startLine, end: a.endLine, replace: []string{argsLine}})
					hasArgs = true
				} else {
					ops = append(ops, editOp{start: a.startLine, end: a.endLine})
				}
			case "url":
				ops = append(ops, editOp{start: a.startLine, end: a.endLine})
			case "enabled":
				b, err := parseTOMLBoolValue(a.rawValue)
				if err != nil {
					return nil, fmt.Errorf("mcp_servers.aion.enabled 解析失败: %w", err)
				}
				if !b {
					ops = append(ops, editOp{start: a.startLine, end: a.endLine})
				}
			}
		}

		// Rebuild section body while preserving untouched lines, comments, and trailing blank lines.
		var body []string
		opIdx := 0
		for i := bodyStart; i < bodyEnd; {
			if opIdx < len(ops) && i == ops[opIdx].start {
				body = append(body, ops[opIdx].replace...)
				i = ops[opIdx].end
				opIdx++
				continue
			}
			body = append(body, parsed.lines[i])
			i++
		}

		// Insert missing command/args before any trailing blank lines of the section.
		insertAt := len(body)
		for insertAt > 0 && strings.TrimSpace(body[insertAt-1]) == "" {
			insertAt--
		}
		var missing []string
		if !hasCmd {
			missing = append(missing, cmdLine)
		}
		if !hasArgs {
			missing = append(missing, argsLine)
		}
		if len(missing) > 0 {
			body = slices.Insert(body, insertAt, missing...)
		}

		outLines = append(outLines, body...)
		outLines = append(outLines, parsed.lines[bodyEnd:]...)
	}

	out := []byte(strings.Join(outLines, parsed.lineEnding) + parsed.lineEnding)
	if st, detail := probeCodexTOML(out, wantCmd, wantArgs); st != IntegrationStatusConfigured {
		return nil, fmt.Errorf("更新后的 Codex 配置自检失败: %s", detail)
	}
	return out, nil
}

func parseCodexTOML(raw []byte) (*tomlCodexParse, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("config.toml 不是有效的 UTF-8 文本")
	}
	text := string(stripUTF8BOM(raw))
	lineEnding := "\n"
	if strings.Contains(text, "\r\n") {
		lineEnding = "\r\n"
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	trailingNL := strings.HasSuffix(normalized, "\n")
	trimmed := strings.TrimSuffix(normalized, "\n")
	var lines []string
	if trimmed != "" || trailingNL {
		lines = strings.Split(trimmed, "\n")
	}

	res := &tomlCodexParse{
		lines:      lines,
		lineEnding: lineEnding,
		trailingNL: trailingNL,
	}

	var (
		currentTable []string
		isArrayTable bool
		inAion       bool
	)
	seenAionKeys := make(map[string]bool)

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmedLine := strings.TrimLeft(line, " \t")
		if trimmedLine == "" || strings.HasPrefix(trimmedLine, "#") {
			continue
		}

		if strings.HasPrefix(trimmedLine, "[") {
			table, arrayTable, err := parseTOMLTableHeader(trimmedLine)
			if err != nil {
				return nil, fmt.Errorf("config.toml 第 %d 行表头无效: %w", i+1, err)
			}
			if inAion {
				res.sectionEnd = i
				inAion = false
			}
			currentTable = table
			isArrayTable = arrayTable
			if arrayTable && ((len(table) == 1 && table[0] == "mcp_servers") ||
				(len(table) >= 2 && table[0] == "mcp_servers" && table[1] == "aion")) {
				res.conflict = true
			}
			if len(table) >= 3 && table[0] == "mcp_servers" && table[1] == "aion" && isAionManagedKey(table[2]) {
				res.conflict = true
			}
			if !arrayTable && len(table) == 2 && table[0] == "mcp_servers" && table[1] == "aion" {
				if res.sectionFound {
					return nil, errors.New("config.toml 存在重复的 [mcp_servers.aion] 配置段")
				}
				res.sectionFound = true
				res.sectionStart = i
				res.sectionEnd = len(lines)
				inAion = true
			}
			continue
		}

		keys, rhs, err := splitTOMLAssignment(trimmedLine)
		if err != nil {
			return nil, fmt.Errorf("config.toml 第 %d 行语法无效: %w", i+1, err)
		}
		if trimmedRHS := strings.TrimLeft(rhs, " \t"); trimmedRHS == "" || strings.HasPrefix(trimmedRHS, "#") {
			return nil, fmt.Errorf("config.toml 第 %d 行缺少值", i+1)
		}

		startLine := i
		valBuf := strings.Builder{}
		valBuf.WriteString(rhs)
		bracketDepth, braceDepth, nextML, err := scanTOMLValueState(rhs, "", 0, 0)
		if err != nil {
			return nil, fmt.Errorf("config.toml 第 %d 行值语法无效: %w", startLine+1, err)
		}
		for (nextML != "" || bracketDepth > 0 || braceDepth > 0) && i+1 < len(lines) {
			i++
			valBuf.WriteByte('\n')
			valBuf.WriteString(lines[i])
			if nextML != "" {
				// Scan continuation inside multiline string, then inspect remainder of closing line.
				rem, stillML := consumeTOMLMultilineRemainder(lines[i], nextML)
				nextML = stillML
				if nextML == "" && rem != "" {
					bracketDepth, braceDepth, nextML, err = scanTOMLValueState(rem, "", bracketDepth, braceDepth)
					if err != nil {
						return nil, fmt.Errorf("config.toml 第 %d 行值语法无效: %w", i+1, err)
					}
				}
			} else {
				bracketDepth, braceDepth, nextML, err = scanTOMLValueState(lines[i], "", bracketDepth, braceDepth)
				if err != nil {
					return nil, fmt.Errorf("config.toml 第 %d 行值语法无效: %w", i+1, err)
				}
			}
		}
		if nextML != "" || bracketDepth > 0 || braceDepth > 0 {
			return nil, fmt.Errorf("config.toml 第 %d 行的值未闭合", startLine+1)
		}
		endLine := i + 1
		rawVal := valBuf.String()

		if !isArrayTable {
			if len(currentTable) == 0 {
				if len(keys) >= 2 && keys[0] == "mcp_servers" && keys[1] == "aion" {
					res.conflict = true
				} else if len(keys) == 1 && keys[0] == "mcp_servers" {
					// In TOML 1.0, an inline table `mcp_servers = { ... }` is sealed and cannot be extended by `[mcp_servers.aion]`.
					res.conflict = true
				}
			} else if len(currentTable) == 1 && currentTable[0] == "mcp_servers" {
				if len(keys) >= 1 && keys[0] == "aion" {
					res.conflict = true
				}
			} else if inAion {
				if len(keys) > 1 && isAionManagedKey(keys[0]) {
					res.conflict = true
				}
				fullKey := strings.Join(keys, "\x00")
				if seenAionKeys[fullKey] {
					return nil, fmt.Errorf("config.toml 第 %d 行在 [mcp_servers.aion] 中重复定义了键 %q", startLine+1, strings.Join(keys, "."))
				}
				seenAionKeys[fullKey] = true
				res.assignments = append(res.assignments, tomlAssignment{
					keys:      keys,
					startLine: startLine,
					endLine:   endLine,
					rawValue:  rawVal,
				})
			}
		}
	}

	return res, nil
}

func isAionManagedKey(k string) bool {
	return k == "command" || k == "args" || k == "url" || k == "enabled"
}

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

func parseTOMLTableHeader(s string) ([]string, bool, error) {
	arrayTable := strings.HasPrefix(s, "[[")
	pos := 1
	if arrayTable {
		pos = 2
	}
	keys, nextPos, err := parseTOMLKeyPath(s, pos, ']')
	if err != nil {
		return nil, false, err
	}
	if arrayTable {
		if nextPos+1 >= len(s) || s[nextPos] != ']' || s[nextPos+1] != ']' {
			return nil, false, errors.New("缺少闭合 ]]")
		}
		nextPos += 2
	} else {
		if nextPos >= len(s) || s[nextPos] != ']' {
			return nil, false, errors.New("缺少闭合 ]")
		}
		nextPos++
	}
	rest := strings.TrimLeft(s[nextPos:], " \t")
	if rest != "" && !strings.HasPrefix(rest, "#") {
		return nil, false, fmt.Errorf("表头后存在多余内容 %q", rest)
	}
	return keys, arrayTable, nil
}

func splitTOMLAssignment(s string) ([]string, string, error) {
	keys, nextPos, err := parseTOMLKeyPath(s, 0, '=')
	if err != nil {
		return nil, "", err
	}
	if nextPos >= len(s) || s[nextPos] != '=' {
		return nil, "", errors.New("缺少 '='")
	}
	return keys, strings.TrimLeft(s[nextPos+1:], " \t"), nil
}

func parseTOMLKeyPath(s string, pos int, stop byte) ([]string, int, error) {
	var keys []string
	for {
		pos = skipTOMLSpaces(s, pos)
		if pos >= len(s) {
			return nil, pos, errors.New("意外结束")
		}
		var (
			key string
			err error
		)
		switch s[pos] {
		case '"':
			key, pos, err = parseTOMLBasicString(s, pos)
		case '\'':
			key, pos, err = parseTOMLLiteralString(s, pos)
		default:
			start := pos
			for pos < len(s) && isTOMLBareKeyByte(s[pos]) {
				pos++
			}
			if pos == start {
				return nil, pos, fmt.Errorf("非法键字符 %q", s[pos])
			}
			key = s[start:pos]
		}
		if err != nil {
			return nil, pos, err
		}
		keys = append(keys, key)
		pos = skipTOMLSpaces(s, pos)
		if pos < len(s) && s[pos] == '.' {
			pos++
			continue
		}
		if pos < len(s) && s[pos] == stop {
			return keys, pos, nil
		}
		return nil, pos, fmt.Errorf("期望 %q", stop)
	}
}

func isTOMLBareKeyByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func skipTOMLSpaces(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t') {
		pos++
	}
	return pos
}

func skipTOMLWhitespaceAndComments(s string, pos int) int {
	for pos < len(s) {
		switch s[pos] {
		case ' ', '\t', '\r', '\n':
			pos++
		case '#':
			for pos < len(s) && s[pos] != '\n' {
				pos++
			}
		default:
			return pos
		}
	}
	return pos
}

func parseTOMLBasicString(s string, pos int) (string, int, error) {
	if pos >= len(s) || s[pos] != '"' {
		return "", pos, errors.New("缺少起始双引号")
	}
	pos++
	var b strings.Builder
	for pos < len(s) {
		ch := s[pos]
		if ch == '"' {
			return b.String(), pos + 1, nil
		}
		if ch == '\n' || ch == '\r' {
			return "", pos, errors.New("单行字符串包含换行")
		}
		if ch == '\\' {
			r, nextPos, err := parseTOMLEscape(s, pos+1)
			if err != nil {
				return "", pos, err
			}
			b.WriteRune(r)
			pos = nextPos
			continue
		}
		r, size := utf8.DecodeRuneInString(s[pos:])
		b.WriteRune(r)
		pos += size
	}
	return "", pos, errors.New("字符串缺少闭合双引号")
}

func parseTOMLLiteralString(s string, pos int) (string, int, error) {
	if pos >= len(s) || s[pos] != '\'' {
		return "", pos, errors.New("缺少起始单引号")
	}
	pos++
	start := pos
	for pos < len(s) {
		if s[pos] == '\'' {
			return s[start:pos], pos + 1, nil
		}
		if s[pos] == '\n' || s[pos] == '\r' {
			return "", pos, errors.New("单行字面量字符串包含换行")
		}
		pos++
	}
	return "", pos, errors.New("字面量字符串缺少闭合单引号")
}

func parseTOMLMultilineBasicString(s string, pos int) (string, int, error) {
	if !strings.HasPrefix(s[pos:], `"""`) {
		return "", pos, errors.New("缺少多行双引号")
	}
	pos += 3
	if strings.HasPrefix(s[pos:], "\r\n") {
		pos += 2
	} else if strings.HasPrefix(s[pos:], "\n") {
		pos++
	}
	var b strings.Builder
	for pos < len(s) {
		if strings.HasPrefix(s[pos:], `"""`) {
			// TOML allows 1 or 2 trailing quotes before the closing """.
			quotes := 0
			for pos+quotes < len(s) && s[pos+quotes] == '"' && quotes < 5 {
				quotes++
			}
			if quotes > 3 {
				b.WriteString(s[pos : pos+quotes-3])
			}
			return b.String(), pos + quotes, nil
		}
		if s[pos] == '\\' {
			// Line-ending backslash trims whitespace and newlines.
			rest := pos + 1
			for rest < len(s) && (s[rest] == ' ' || s[rest] == '\t') {
				rest++
			}
			if rest < len(s) && (s[rest] == '\n' || s[rest] == '\r') {
				for rest < len(s) && (s[rest] == ' ' || s[rest] == '\t' || s[rest] == '\n' || s[rest] == '\r') {
					rest++
				}
				pos = rest
				continue
			}
			r, nextPos, err := parseTOMLEscape(s, pos+1)
			if err != nil {
				return "", pos, err
			}
			b.WriteRune(r)
			pos = nextPos
			continue
		}
		r, size := utf8.DecodeRuneInString(s[pos:])
		b.WriteRune(r)
		pos += size
	}
	return "", pos, errors.New("多行字符串未闭合")
}

func parseTOMLMultilineLiteralString(s string, pos int) (string, int, error) {
	if !strings.HasPrefix(s[pos:], `'''`) {
		return "", pos, errors.New("缺少多行单引号")
	}
	pos += 3
	if strings.HasPrefix(s[pos:], "\r\n") {
		pos += 2
	} else if strings.HasPrefix(s[pos:], "\n") {
		pos++
	}
	start := pos
	for pos < len(s) {
		if strings.HasPrefix(s[pos:], `'''`) {
			quotes := 0
			for pos+quotes < len(s) && s[pos+quotes] == '\'' && quotes < 5 {
				quotes++
			}
			return s[start : pos+quotes-3], pos + quotes, nil
		}
		pos++
	}
	return "", pos, errors.New("多行字面量字符串未闭合")
}

func parseTOMLEscape(s string, pos int) (rune, int, error) {
	if pos >= len(s) {
		return 0, pos, errors.New("无效转义结尾")
	}
	switch s[pos] {
	case 'b':
		return '\b', pos + 1, nil
	case 't':
		return '\t', pos + 1, nil
	case 'n':
		return '\n', pos + 1, nil
	case 'f':
		return '\f', pos + 1, nil
	case 'r':
		return '\r', pos + 1, nil
	case '"':
		return '"', pos + 1, nil
	case '\\':
		return '\\', pos + 1, nil
	case 'u':
		if pos+5 > len(s) {
			return 0, pos, errors.New("无效 \\u 转义")
		}
		v, err := strconv.ParseUint(s[pos+1:pos+5], 16, 32)
		if err != nil || !utf8.ValidRune(rune(v)) {
			return 0, pos, errors.New("无效 \\u 码点")
		}
		return rune(v), pos + 5, nil
	case 'U':
		if pos+9 > len(s) {
			return 0, pos, errors.New("无效 \\U 转义")
		}
		v, err := strconv.ParseUint(s[pos+1:pos+9], 16, 32)
		if err != nil || !utf8.ValidRune(rune(v)) {
			return 0, pos, errors.New("无效 \\U 码点")
		}
		return rune(v), pos + 9, nil
	default:
		return 0, pos, fmt.Errorf("不支持的转义 \\%c", s[pos])
	}
}

func parseTOMLStringAt(s string, pos int) (string, int, error) {
	switch {
	case strings.HasPrefix(s[pos:], `"""`):
		return parseTOMLMultilineBasicString(s, pos)
	case strings.HasPrefix(s[pos:], `'''`):
		return parseTOMLMultilineLiteralString(s, pos)
	case pos < len(s) && s[pos] == '"':
		return parseTOMLBasicString(s, pos)
	case pos < len(s) && s[pos] == '\'':
		return parseTOMLLiteralString(s, pos)
	default:
		return "", pos, errors.New("期望字符串值")
	}
}

func parseTOMLStringValue(raw string) (string, error) {
	pos := skipTOMLWhitespaceAndComments(raw, 0)
	v, pos, err := parseTOMLStringAt(raw, pos)
	if err != nil {
		return "", err
	}
	pos = skipTOMLWhitespaceAndComments(raw, pos)
	if pos != len(raw) {
		return "", fmt.Errorf("字符串后存在多余内容 %q", raw[pos:])
	}
	return v, nil
}

func parseTOMLStringArrayValue(raw string) ([]string, error) {
	pos := skipTOMLWhitespaceAndComments(raw, 0)
	if pos >= len(raw) || raw[pos] != '[' {
		return nil, errors.New("期望数组值")
	}
	pos++
	out := make([]string, 0)
	for {
		pos = skipTOMLWhitespaceAndComments(raw, pos)
		if pos >= len(raw) {
			return nil, errors.New("数组缺少闭合 ]")
		}
		if raw[pos] == ']' {
			pos++
			break
		}
		elem, nextPos, err := parseTOMLStringAt(raw, pos)
		if err != nil {
			return nil, err
		}
		out = append(out, elem)
		pos = skipTOMLWhitespaceAndComments(raw, nextPos)
		if pos >= len(raw) {
			return nil, errors.New("数组缺少闭合 ]")
		}
		if raw[pos] == ',' {
			pos++
			continue
		}
		if raw[pos] == ']' {
			pos++
			break
		}
		return nil, fmt.Errorf("数组元素间期望 ',' 或 ']'，得到 %q", raw[pos])
	}
	pos = skipTOMLWhitespaceAndComments(raw, pos)
	if pos != len(raw) {
		return nil, fmt.Errorf("数组后存在多余内容 %q", raw[pos:])
	}
	return out, nil
}

func parseTOMLBoolValue(raw string) (bool, error) {
	pos := skipTOMLWhitespaceAndComments(raw, 0)
	end := pos
	for end < len(raw) && raw[end] != ' ' && raw[end] != '\t' && raw[end] != '#' && raw[end] != '\n' && raw[end] != '\r' {
		end++
	}
	tok := raw[pos:end]
	rest := skipTOMLWhitespaceAndComments(raw, end)
	if rest != len(raw) {
		return false, fmt.Errorf("布尔值后存在多余内容 %q", raw[rest:])
	}
	switch tok {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("无效布尔值 %q", tok)
	}
}

func consumeTOMLMultilineRemainder(line, delim string) (string, string) {
	for i := 0; i < len(line); {
		if delim == `"""` && line[i] == '\\' {
			i += 2
			continue
		}
		if strings.HasPrefix(line[i:], delim) {
			q := delim[0]
			n := 0
			for i+n < len(line) && line[i+n] == q && n < 5 {
				n++
			}
			return line[i+n:], ""
		}
		i++
	}
	return "", delim
}

func scanTOMLValueState(s, ml string, startBracket, startBrace int) (bracketDepth, braceDepth int, nextML string, err error) {
	bracketDepth, braceDepth, nextML = startBracket, startBrace, ml
	for i := 0; i < len(s); {
		if nextML != "" {
			rem, still := consumeTOMLMultilineRemainder(s[i:], nextML)
			nextML = still
			if still != "" {
				return bracketDepth, braceDepth, nextML, nil
			}
			s = rem
			i = 0
			continue
		}
		ch := s[i]
		if ch == '#' {
			return bracketDepth, braceDepth, "", nil
		}
		if strings.HasPrefix(s[i:], `"""`) {
			nextML = `"""`
			i += 3
			continue
		}
		if strings.HasPrefix(s[i:], `'''`) {
			nextML = `'''`
			i += 3
			continue
		}
		if ch == '"' {
			i++
			closed := false
			for i < len(s) {
				if s[i] == '\\' {
					if i+1 >= len(s) {
						return 0, 0, "", errors.New("单行字符串未闭合")
					}
					i += 2
					continue
				}
				if s[i] == '"' {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return 0, 0, "", errors.New("单行字符串未闭合")
			}
			continue
		}
		if ch == '\'' {
			i++
			closed := false
			for i < len(s) {
				if s[i] == '\'' {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return 0, 0, "", errors.New("单行字面量字符串未闭合")
			}
			continue
		}
		switch ch {
		case '[':
			bracketDepth++
		case ']':
			bracketDepth--
			if bracketDepth < 0 {
				return 0, 0, "", errors.New("存在未匹配的 ']'")
			}
		case '{':
			braceDepth++
		case '}':
			braceDepth--
			if braceDepth < 0 {
				return 0, 0, "", errors.New("存在未匹配的 '}'")
			}
		}
		i++
	}
	return bracketDepth, braceDepth, nextML, nil
}

func formatTOMLBasicString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func formatTOMLStringArray(items []string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(formatTOMLBasicString(item))
	}
	b.WriteByte(']')
	return b.String()
}
