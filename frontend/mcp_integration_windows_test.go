//go:build windows

package frontend

import (
	"testing"
)

// Windows local CLI install updates the injected user PATH store idempotently, preserves REG_EXPAND_SZ dedup, and defaults missing keys to REG_SZ.
func TestWindowsLocalCLIUsesInjectedPathStore(t *testing.T) {
	storedVal := `%USERPROFILE%\bin;C:\Tools`
	storedExpand := true
	storedExists := true
	writeCount := 0

	env := integrationEnv{
		homeDir: `C:\Users\Alice`,
		getenv:  func(string) string { return "" },
		goos:    "windows",
		winPathRead: func() (string, bool, bool, error) {
			return storedVal, storedExpand, storedExists, nil
		},
		winPathWrite: func(val string, expand bool) error {
			writeCount++
			storedVal = val
			storedExpand = expand
			storedExists = true
			return nil
		},
		winExpand: func(s string) (string, error) {
			return s, nil
		},
	}
	info := MCPCapability{ExecutablePath: `C:\Users\Alice\AppData\Local\Programs\Aion\Aion.exe`}

	if st := probeLocalIntegration(env, IntegrationCLI, info); st.Status != IntegrationStatusUnconfigured {
		t.Fatalf("initial probe = %+v", st)
	}
	if st, err := applyLocalIntegration(env, IntegrationCLI, info); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("apply = %+v err=%v", st, err)
	}
	if writeCount != 1 || !storedExpand || !windowsPathContainsDir(storedVal, `C:\Users\Alice\AppData\Local\Programs\Aion`) {
		t.Fatalf("unexpected write state: count=%d expand=%v val=%q", writeCount, storedExpand, storedVal)
	}
	// Re-apply is idempotent and does not write duplicate PATH entries.
	if st, err := applyLocalIntegration(env, IntegrationCLI, info); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("re-apply = %+v err=%v", st, err)
	}
	if writeCount != 1 {
		t.Fatalf("expected idempotent re-apply without extra write, got %d writes", writeCount)
	}

	// Existing REG_EXPAND_SZ referencing %LOCALAPPDATA% is recognized as configured without prepending a duplicate literal entry.
	storedVal = `%LOCALAPPDATA%\Programs\Aion;C:\Tools`
	storedExpand = true
	env.winExpand = func(s string) (string, error) {
		return `C:\Users\Alice\AppData\Local\Programs\Aion;C:\Tools`, nil
	}
	if st := probeLocalIntegration(env, IntegrationCLI, info); st.Status != IntegrationStatusConfigured {
		t.Fatalf("expanded REG_EXPAND_SZ probe = %+v", st)
	}
	if st, err := applyLocalIntegration(env, IntegrationCLI, info); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("expanded REG_EXPAND_SZ apply = %+v err=%v", st, err)
	}
	if writeCount != 1 {
		t.Fatalf("expected no duplicate write for expanded PATH match, got %d writes", writeCount)
	}

	// Missing HKCU\Environment\Path defaults to REG_SZ (expand=false) so literal %TEMP% directories are not expanded.
	storedVal = ""
	storedExpand = true
	storedExists = false
	percentInfo := MCPCapability{ExecutablePath: `C:\Users\Alice\%TEMP%\Aion\Aion.exe`}
	if st, err := applyLocalIntegration(env, IntegrationCLI, percentInfo); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("missing key apply = %+v err=%v", st, err)
	}
	if storedExpand {
		t.Fatal("expected missing Path key to be created as REG_SZ (expand=false)")
	}
}
