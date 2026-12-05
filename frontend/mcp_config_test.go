package frontend

import (
	"os/exec"
	"strings"
	"testing"
)

// Platform commands preserve literal path characters, while CLI installation retains the ordinary default-data-directory behavior.
func TestPlatformMCPAndCLICommands(t *testing.T) {
	info := MCPCapability{ExecutablePath: `C:\Users\O'Brien\应用 %TEMP% !\Aion.exe`, DataDirArg: `C:\data\O'Brien\应用`}
	want := `codex mcp add aion -- 'C:\Users\O''Brien\应用 %TEMP% !\Aion.exe' 'mcp' '-data-dir' 'C:\data\O''Brien\应用'`
	if got := formatCodexMCPCommand(info, "windows"); got != want {
		t.Fatalf("command=%q", got)
	}
	wantClaude := `claude mcp add --scope user aion -- 'C:\Users\O''Brien\应用 %TEMP% !\Aion.exe' 'mcp' '-data-dir' 'C:\data\O''Brien\应用'`
	if got := formatClaudeCodeMCPCommand(info, "windows"); got != wantClaude {
		t.Fatalf("claude command=%q", got)
	}
	wantLaunch := `& 'C:\Users\O''Brien\应用 %TEMP% !\Aion.exe' 'mcp' '-data-dir' 'C:\data\O''Brien\应用'`
	if got := formatMCPLaunchCommand(info, "windows"); got != wantLaunch {
		t.Fatalf("launch command=%q", got)
	}
	install := formatCLIInstallCommand(info, "windows")
	if !strings.HasPrefix(install, "$bin = [IO.Path]::GetDirectoryName('C:\\Users\\O''Brien\\应用 %TEMP% !\\Aion.exe'); ") {
		t.Fatalf("installation path=%q", install)
	}
	for _, platform := range []string{"windows", "darwin"} {
		command := formatCLIInstallCommand(info, platform)
		if strings.Contains(command, info.DataDirArg) || strings.Contains(command, "-data-dir") {
			t.Fatalf("CLI unexpectedly pins data-dir: %s", command)
		}
	}
	path := "/Applications/O'Brien Apps/Aion"
	cmd := formatCLIInstallCommand(MCPCapability{ExecutablePath: path}, "darwin")
	want = "mkdir -p ~/.local/bin && ln -sf '/Applications/O'\\''Brien Apps/Aion' ~/.local/bin/aion"
	if cmd != want {
		t.Fatalf("command=%q", cmd)
	}
	if _, err := exec.LookPath("sh"); err == nil {
		out, err := exec.Command("sh", "-c", "printf %s "+shellQuote(path)).Output()
		if err != nil || string(out) != path {
			t.Fatalf("shell path=%q err=%v", out, err)
		}
	}
}
