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

func readWindowsUserPath(env integrationEnv) (value string, expand bool, exists bool, err error) {
	if env.winPathRead != nil {
		return env.winPathRead()
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", true, false, nil
		}
		return "", false, false, err
	}
	defer k.Close()

	val, valType, err := k.GetStringValue("Path")
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", true, false, nil
		}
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
		if err := k.SetExpandStringValue("Path", value); err != nil {
			return err
		}
	} else {
		if err := k.SetStringValue("Path", value); err != nil {
			return err
		}
	}
	broadcastWindowsEnvironmentChange()
	return nil
}

func broadcastWindowsEnvironmentChange() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	proc := user32.NewProc("SendMessageTimeoutW")
	envName, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	const (
		hwndBroadcast   = uintptr(0xffff)
		wmSettingChange = uintptr(0x001A)
		smtoAbortIfHung = uintptr(0x0002)
	)
	var result uintptr
	_, _, _ = proc.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envName)),
		smtoAbortIfHung,
		1000,
		uintptr(unsafe.Pointer(&result)),
	)
}

func expandWindowsUserPath(env integrationEnv, value string, expand bool) string {
	if !expand || value == "" {
		return value
	}
	if env.winExpand != nil {
		if expanded, err := env.winExpand(value); err == nil {
			return expanded
		}
		return value
	}
	if expanded, err := registry.ExpandString(value); err == nil {
		return expanded
	}
	return value
}

func probeLocalCLI(env integrationEnv, info MCPCapability) IntegrationState {
	wantExe, _, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		return IntegrationState{
			Target: IntegrationCLI,
			Status: IntegrationStatusError,
			Detail: err.Error(),
		}
	}
	binDir := filepath.Dir(wantExe)
	state := IntegrationState{
		Target:      IntegrationCLI,
		ConfigPath:  binDir,
		DisplayPath: "用户 PATH · " + shortIntegrationPath(binDir, env),
	}
	pathVal, expand, _, err := readWindowsUserPath(env)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = fmt.Sprintf("读取用户 PATH 失败: %v", err)
		return state
	}
	checkVal := expandWindowsUserPath(env, pathVal, expand)
	if windowsPathContainsDir(checkVal, binDir) || windowsPathContainsDir(pathVal, binDir) {
		state.Status = IntegrationStatusConfigured
		return state
	}
	state.Status = IntegrationStatusUnconfigured
	return state
}

func applyLocalCLI(env integrationEnv, info MCPCapability) (IntegrationState, error) {
	wantExe, _, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		return IntegrationState{
			Target: IntegrationCLI,
			Status: IntegrationStatusError,
			Detail: err.Error(),
		}, err
	}
	binDir := filepath.Dir(wantExe)
	state := IntegrationState{
		Target:      IntegrationCLI,
		ConfigPath:  binDir,
		DisplayPath: "用户 PATH · " + shortIntegrationPath(binDir, env),
	}
	pathVal, expand, exists, err := readWindowsUserPath(env)
	if err != nil {
		err = fmt.Errorf("读取用户 PATH 失败: %w", err)
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	if !exists {
		expand = false
	}
	checkVal := expandWindowsUserPath(env, pathVal, expand)
	if !windowsPathContainsDir(checkVal, binDir) {
		updated, changed := mergeWindowsUserPath(pathVal, binDir)
		if changed {
			if err := writeWindowsUserPath(env, updated, expand); err != nil {
				err = fmt.Errorf("更新用户 PATH 失败: %w", err)
				state.Status = IntegrationStatusError
				state.Detail = err.Error()
				return state, err
			}
			if env.winPathWrite == nil {
				if cur := os.Getenv("PATH"); !windowsPathContainsDir(cur, binDir) {
					nextProc, _ := mergeWindowsUserPath(cur, binDir)
					_ = os.Setenv("PATH", nextProc)
				}
			}
		}
	}
	state.Status = IntegrationStatusConfigured
	state.Detail = ""
	return state, nil
}
