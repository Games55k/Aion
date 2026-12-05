//go:build !windows

package frontend

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func cliSymlinkPath(env integrationEnv) string {
	return filepath.Join(env.homeDir, ".local", "bin", "aion")
}

func probeLocalCLI(env integrationEnv, info MCPCapability) IntegrationState {
	linkPath := cliSymlinkPath(env)
	state := IntegrationState{
		Target:      IntegrationCLI,
		ConfigPath:  linkPath,
		DisplayPath: shortIntegrationPath(linkPath, env),
	}
	wantExe, _, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state
	}

	linfo, err := os.Lstat(linkPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			state.Status = IntegrationStatusUnconfigured
			return state
		}
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state
	}
	if linfo.Mode()&os.ModeSymlink == 0 {
		state.Status = IntegrationStatusError
		state.Detail = "目标路径已存在非符号链接文件，请手动处理"
		return state
	}
	target, err := os.Readlink(linkPath)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state
	}
	resolvedTarget := target
	if !filepath.IsAbs(resolvedTarget) {
		resolvedTarget = filepath.Join(filepath.Dir(linkPath), resolvedTarget)
	}
	if sameExecutablePath(resolvedTarget, wantExe) {
		state.Status = IntegrationStatusConfigured
		return state
	}
	state.Status = IntegrationStatusOutdated
	state.Detail = "当前指向 " + target
	return state
}

func applyLocalCLI(env integrationEnv, info MCPCapability) (IntegrationState, error) {
	linkPath := cliSymlinkPath(env)
	state := IntegrationState{
		Target:      IntegrationCLI,
		ConfigPath:  linkPath,
		DisplayPath: shortIntegrationPath(linkPath, env),
	}
	wantExe, _, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}

	if linfo, err := os.Lstat(linkPath); err == nil {
		if linfo.Mode()&os.ModeSymlink == 0 {
			err := fmt.Errorf("%s 已存在且不是符号链接，为安全起见未自动覆盖", state.DisplayPath)
			state.Status = IntegrationStatusError
			state.Detail = err.Error()
			return state, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}

	binDir := filepath.Dir(linkPath)
	if err := os.MkdirAll(binDir, 0755); err != nil {
		err = fmt.Errorf("创建目录 %s 失败: %w", shortIntegrationPath(binDir, env), err)
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}

	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	tmpLink := filepath.Join(binDir, ".aion-link-"+hex.EncodeToString(rnd[:]))
	if err := os.Symlink(wantExe, tmpLink); err != nil {
		err = fmt.Errorf("创建临时软链失败: %w", err)
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpLink)
		}
	}()

	if linfo, err := os.Lstat(linkPath); err == nil && linfo.Mode()&os.ModeSymlink == 0 {
		err := fmt.Errorf("%s 已存在且不是符号链接，为安全起见未自动覆盖", state.DisplayPath)
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	if err := os.Rename(tmpLink, linkPath); err != nil {
		err = fmt.Errorf("更新软链 %s 失败: %w", state.DisplayPath, err)
		state.Status = IntegrationStatusError
		state.Detail = err.Error()
		return state, err
	}
	committed = true

	state.Status = IntegrationStatusConfigured
	state.Detail = ""
	return state, nil
}

func sameExecutablePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	ia, errA := os.Stat(ca)
	ib, errB := os.Stat(cb)
	if errA == nil && errB == nil && os.SameFile(ia, ib) {
		return true
	}
	return false
}
