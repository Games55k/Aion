//go:build windows

package attachments

import (
	"os"
	"path/filepath"

	"aion/backend/model"
	"aion/backend/store"
)

func (s *Service) openManagedDir() (*os.File, error) {
	dirPath := s.store.AttachmentsDir()
	st, err := os.Lstat(dirPath)
	if err != nil {
		return nil, err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return nil, model.ErrInvalid
	}
	return os.Open(dirPath)
}

func linkStagedInManagedDir(stagedPath string, dir *os.File, storageName string) error {
	return os.Link(stagedPath, filepath.Join(dir.Name(), storageName))
}

func unlinkInManagedDir(dir *os.File, storageName string) error {
	return os.Remove(filepath.Join(dir.Name(), storageName))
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
	return store.OpenRegular(filepath.Join(dir.Name(), name))
}
