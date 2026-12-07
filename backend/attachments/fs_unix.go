//go:build !windows

package attachments

import (
	"errors"
	"os"
	"path/filepath"

	"aion/backend/model"
	"aion/backend/store"

	"golang.org/x/sys/unix"
)

func (s *Service) openManagedDir() (*os.File, error) {
	dir, err := os.OpenFile(s.store.AttachmentsDir(), os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
		return nil, errors.Join(model.ErrInvalid, err)
	}
	return dir, err
}

func linkStagedInManagedDir(stagedPath string, dir *os.File, storageName string) error {
	if err := unix.Linkat(unix.AT_FDCWD, stagedPath, int(dir.Fd()), storageName, 0); err != nil {
		return &os.LinkError{Op: "link", Old: stagedPath, New: filepath.Join(dir.Name(), storageName), Err: err}
	}
	return nil
}

func unlinkInManagedDir(dir *os.File, storageName string) error {
	return unix.Unlinkat(int(dir.Fd()), storageName, 0)
}

func (s *Service) openManaged(name string) (*os.File, error) {
	if !store.SafeFileName(name) {
		return nil, model.ErrInvalid
	}
	dir, err := s.openManagedDir()
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	path := filepath.Join(dir.Name(), name)
	if err != nil {
		return nil, &os.PathError{Op: "openat", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(fd), path)
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, errors.Join(model.ErrInvalid, err)
	}
	return file, nil
}
