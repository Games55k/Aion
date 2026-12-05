//go:build !windows

package frontend

import (
	"os"
	"path/filepath"
	"testing"
)

// Unix local CLI install creates and updates ~/.local/bin/aion symlinks atomically and refuses to overwrite non-symlink files.
func TestUnixLocalCLISymlinkLifecycleAndProtection(t *testing.T) {
	home := t.TempDir()
	env := integrationEnv{homeDir: home, getenv: func(string) string { return "" }, goos: "darwin"}
	exe1 := filepath.Join(home, "v1", "Aion")
	exe2 := filepath.Join(home, "v2", "Aion")
	info1 := MCPCapability{ExecutablePath: exe1}
	info2 := MCPCapability{ExecutablePath: exe2}

	linkPath := filepath.Join(home, ".local", "bin", "aion")
	if st := probeLocalIntegration(env, IntegrationCLI, info1); st.Status != IntegrationStatusUnconfigured {
		t.Fatalf("initial CLI probe = %+v", st)
	}

	if st, err := applyLocalIntegration(env, IntegrationCLI, info1); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("initial CLI install = %+v, err=%v", st, err)
	}
	target, err := os.Readlink(linkPath)
	if err != nil || target != exe1 {
		t.Fatalf("symlink target = %q err=%v, want %q", target, err, exe1)
	}

	// Switching to a newer executable reports outdated and updates symlink cleanly.
	if st := probeLocalIntegration(env, IntegrationCLI, info2); st.Status != IntegrationStatusOutdated {
		t.Fatalf("expected outdated for different exe, got %+v", st)
	}
	if st, err := applyLocalIntegration(env, IntegrationCLI, info2); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("update CLI install = %+v, err=%v", st, err)
	}
	target, err = os.Readlink(linkPath)
	if err != nil || target != exe2 {
		t.Fatalf("updated symlink target = %q err=%v, want %q", target, err, exe2)
	}

	// Regular file at ~/.local/bin/aion must never be overwritten.
	if err := os.Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(linkPath, []byte("custom-script"), 0755); err != nil {
		t.Fatal(err)
	}
	if st := probeLocalIntegration(env, IntegrationCLI, info2); st.Status != IntegrationStatusError {
		t.Fatalf("expected error on regular file, got %+v", st)
	}
	if _, err := applyLocalIntegration(env, IntegrationCLI, info2); err == nil {
		t.Fatal("expected refusal to overwrite non-symlink file")
	}
	if got, _ := os.ReadFile(linkPath); string(got) != "custom-script" {
		t.Fatalf("regular file was modified: %q", got)
	}

	// Non-absolute executable path is rejected.
	if _, err := applyLocalIntegration(env, IntegrationCLI, MCPCapability{ExecutablePath: "relative/Aion"}); err == nil {
		t.Fatal("expected error for relative executable path")
	}
}
