package common

import (
	"io/fs"
	"os"
	"path/filepath"
)

type FS interface {
	ReadFile(string) ([]byte, error)
	ReadDir(string) ([]fs.DirEntry, error)
	Stat(string) (fs.FileInfo, error)
	MkdirAll(string, fs.FileMode) error
	Remove(string) error
	WriteFile(string, []byte, fs.FileMode) error
	Glob(string) ([]string, error)
	UserHomeDir() (string, error)
	Getenv(string) string
}

type OSFS struct{}

func (OSFS) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(name)
}

func (OSFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return os.ReadDir(name)
}

func (OSFS) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(name)
}

func (OSFS) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (OSFS) Remove(name string) error {
	return os.Remove(name)
}

func (OSFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(name, data, perm)
}

func (OSFS) Glob(pattern string) ([]string, error) {
	return filepath.Glob(pattern)
}

func (OSFS) UserHomeDir() (string, error) {
	return os.UserHomeDir()
}

func (OSFS) Getenv(key string) string {
	return os.Getenv(key)
}
