//go:build windows

package frontend

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func readWindowsUserPath(env integrationEnv) (string, bool, bool, error) {
	if env.winPathRead != nil {
		return env.winPathRead()
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", true, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	defer k.Close()
	val, valType, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return "", true, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	return val, valType == registry.EXPAND_SZ, true, nil
}

func writeWindowsUserPath(env integrationEnv, value string, expand bool) error {
	if env.winPathWrite != nil {
		return env.winPathWrite(value, expand)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if expand {
		err = k.SetExpandStringValue("Path", value)
	} else {
		err = k.SetStringValue("Path", value)
	}
	if err != nil {
		return err
	}
	broadcastWindowsEnvironmentChange()
	return nil
}

func broadcastWindowsEnvironmentChange() {
	envName, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	var result uintptr
	_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		0xffff, 0x001A, 0, uintptr(unsafe.Pointer(envName)), 0x0002, 1000, uintptr(unsafe.Pointer(&result)),
	)
}

func expandWindowsUserPath(env integrationEnv, value string, expand bool) string {
	if !expand || value == "" {
		return value
	}
	fn := registry.ExpandString
	if env.winExpand != nil {
		fn = env.winExpand
	}
	if expanded, err := fn(value); err == nil {
		return expanded
	}
	return value
}

func cliWindowsState(env integrationEnv, info MCPCapability) (IntegrationState, string, error) {
	wantExe, _, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		st, _ := IntegrationState{Target: IntegrationCLI}.withErr(err)
		return st, "", err
	}
	binDir := filepath.Dir(wantExe)
	return IntegrationState{Target: IntegrationCLI, ConfigPath: binDir, DisplayPath: "用户 PATH · " + shortIntegrationPath(binDir, env)}, binDir, nil
}

func probeLocalCLI(env integrationEnv, info MCPCapability) IntegrationState {
	st, binDir, err := cliWindowsState(env, info)
	if err != nil {
		return st
	}
	pathVal, expand, _, err := readWindowsUserPath(env)
	if err != nil {
		st, _ = st.withErr(fmt.Errorf("读取用户 PATH 失败: %w", err))
		return st
	}
	if windowsPathContainsDir(expandWindowsUserPath(env, pathVal, expand), binDir) || windowsPathContainsDir(pathVal, binDir) {
		st.Status = IntegrationStatusConfigured
		return st
	}
	st.Status = IntegrationStatusUnconfigured
	return st
}

func applyLocalCLI(env integrationEnv, info MCPCapability) (IntegrationState, error) {
	st, binDir, err := cliWindowsState(env, info)
	if err != nil {
		return st, err
	}
	pathVal, expand, exists, err := readWindowsUserPath(env)
	if err != nil {
		return st.withErr(fmt.Errorf("读取用户 PATH 失败: %w", err))
	}
	if !exists {
		expand = false
	}
	if !windowsPathContainsDir(expandWindowsUserPath(env, pathVal, expand), binDir) {
		if updated, changed := mergeWindowsUserPath(pathVal, binDir); changed {
			if err := writeWindowsUserPath(env, updated, expand); err != nil {
				return st.withErr(fmt.Errorf("更新用户 PATH 失败: %w", err))
			}
			if env.winPathWrite == nil {
				if cur := os.Getenv("PATH"); !windowsPathContainsDir(cur, binDir) {
					nextProc, _ := mergeWindowsUserPath(cur, binDir)
					_ = os.Setenv("PATH", nextProc)
				}
			}
		}
	}
	st.Status = IntegrationStatusConfigured
	return st, nil
}
