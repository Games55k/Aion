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
	st := IntegrationState{Target: IntegrationCLI, ConfigPath: linkPath, DisplayPath: shortIntegrationPath(linkPath, env)}
	wantExe, _, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		st, _ = st.withErr(err)
		return st
	}
	linfo, err := os.Lstat(linkPath)
	if errors.Is(err, os.ErrNotExist) {
		st.Status = IntegrationStatusUnconfigured
		return st
	}
	if err != nil {
		st, _ = st.withErr(err)
		return st
	}
	if linfo.Mode()&os.ModeSymlink == 0 {
		st, _ = st.withErr(errors.New("目标路径已存在非符号链接文件，请手动处理"))
		return st
	}
	target, err := os.Readlink(linkPath)
	if err != nil {
		st, _ = st.withErr(err)
		return st
	}
	resolved := target
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(linkPath), resolved)
	}
	if sameExecutablePath(resolved, wantExe) {
		st.Status = IntegrationStatusConfigured
		return st
	}
	st.Status, st.Detail = IntegrationStatusOutdated, "当前指向 "+target
	return st
}

func applyLocalCLI(env integrationEnv, info MCPCapability) (IntegrationState, error) {
	linkPath := cliSymlinkPath(env)
	st := IntegrationState{Target: IntegrationCLI, ConfigPath: linkPath, DisplayPath: shortIntegrationPath(linkPath, env)}
	wantExe, _, err := resolvedMCPCommandAndArgs(info)
	if err != nil {
		return st.withErr(err)
	}
	checkSymlink := func() error {
		if linfo, err := os.Lstat(linkPath); err == nil && linfo.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%s 已存在且不是符号链接，为安全起见未自动覆盖", st.DisplayPath)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := checkSymlink(); err != nil {
		return st.withErr(err)
	}
	binDir := filepath.Dir(linkPath)
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return st.withErr(fmt.Errorf("创建目录 %s 失败: %w", shortIntegrationPath(binDir, env), err))
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return st.withErr(err)
	}
	tmpLink := filepath.Join(binDir, ".aion-link-"+hex.EncodeToString(rnd[:]))
	if err := os.Symlink(wantExe, tmpLink); err != nil {
		return st.withErr(fmt.Errorf("创建临时软链失败: %w", err))
	}
	defer os.Remove(tmpLink)
	if err := checkSymlink(); err != nil {
		return st.withErr(err)
	}
	if err := os.Rename(tmpLink, linkPath); err != nil {
		return st.withErr(fmt.Errorf("更新软链 %s 失败: %w", st.DisplayPath, err))
	}
	st.Status = IntegrationStatusConfigured
	return st, nil
}

func sameExecutablePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	ia, errA := os.Stat(ca)
	ib, errB := os.Stat(cb)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}
