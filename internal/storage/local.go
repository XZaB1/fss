package storage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)
type LocalStorage struct {
	dir string
}


func NewLocal(dir string) (*LocalStorage, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	return &LocalStorage{dir: dir}, nil
}

func (s *LocalStorage) Save(r io.Reader) (storedName string, size int64, err error) {
	storedName = uuid.NewString()
	fullPath := filepath.Join(s.dir, storedName)

	f, err := os.Create(fullPath)
	if err != nil {
		return "", 0, fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	// io.Copy копирует поток и возвращает количество скопированных байт.
	size, err = io.Copy(f, r)
	if err != nil {
		// Если что-то пошло не так — удаляем частично записанный файл.
		_ = os.Remove(fullPath)
		return "", 0, fmt.Errorf("write file: %w", err)
	}

	return storedName, size, nil
}


func (s *LocalStorage) Path(storedName string) string {
	return filepath.Join(s.dir, storedName)
}
func (s *LocalStorage) Delete(storedName string) error {
	return os.Remove(s.Path(storedName))
}