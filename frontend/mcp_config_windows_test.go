package frontend

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Windows installation and Codex registration execute literal Unicode, apostrophe, percent, and exclamation-mark paths in PowerShell.
func TestWindowsCLICommandsExecute(t *testing.T) {
	root := t.TempDir()
	weird := filepath.Join(root, "应用 O'Brien %TEMP% !")
	if err := os.MkdirAll(weird, 0700); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(root, "helper.go")
	if err := os.WriteFile(helper, []byte(`package main
import("encoding/json";"os")
func main(){ b,_:=json.Marshal(os.Args[1:]);if err:=os.WriteFile(os.Getenv("AION_TEST_ARGS"),b,0600);err!=nil {panic(err)} }
`), 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(weird, "Aion.exe")
	if out, err := exec.Command("go", "build", "-o", executable, helper).CombinedOutput(); err != nil {
		t.Fatalf("build: %s %v", out, err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(weird, "codex.exe"), data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(weird, "claude.exe"), data, 0700); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "args.json")
	t.Setenv("AION_TEST_ARGS", output)
	info := MCPCapability{ExecutablePath: executable, DataDirArg: filepath.Join(weird, "data")}
	run := func(script string, want []string) {
		t.Helper()
		if out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
			t.Fatalf("PowerShell: %s %v", out, err)
		}
		b, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("args=%q want=%q", got, want)
		}
	}
	// Exercise installation with process-scoped environment writes, keeping the runner's user PATH untouched.
	install := strings.ReplaceAll(FormatCLISymlinkCommand(info), "'User'", "'Process'")
	script := install + "; & aion task 'hello world' " + powershellQuote(info.DataDirArg) + "; if ($LASTEXITCODE -ne 0) { throw 'CLI failed' }"
	run(script, []string{"task", "hello world", info.DataDirArg})
	t.Setenv("PATH", weird+";"+os.Getenv("PATH"))
	run(FormatCodexMCPCommand(info), []string{"mcp", "add", "aion", "--", executable, "mcp", "-data-dir", info.DataDirArg})
	run(FormatClaudeCodeMCPCommand(info), []string{"mcp", "add", "--scope", "user", "aion", "--", executable, "mcp", "-data-dir", info.DataDirArg})
	run(FormatMCPLaunchCommand(info), []string{"mcp", "-data-dir", info.DataDirArg})
}
