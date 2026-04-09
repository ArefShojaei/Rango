package storage

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
)

type Storage struct {
	BasePath string
}

func New(base string) *Storage {
	os.MkdirAll(base, os.ModePerm)

	return &Storage{BasePath: base}
}

func (s *Storage) SaveFromURL(url string, filename string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	path := filepath.Join(s.BasePath, filename)

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(file, resp.Body)
	return err
}

func (s *Storage) Delete(filename string) error {
	path := filepath.Join(s.BasePath, filename)
	return os.Remove(path)
}

func (s *Storage) List() ([]string, error) {
	entries, err := os.ReadDir(s.BasePath)
	if err != nil {
		return nil, err
	}

	files := []string{}

	for _, e := range entries {
		files = append(files, e.Name())
	}

	return files, nil
}
