package linux

import (
	"path/filepath"

	"github.com/david-torres/dml/internal/platform/common"
)

func XDGConfigDir(fs common.FS) (string, error) {
	return xdgDir(fs, "XDG_CONFIG_HOME", ".config")
}

func XDGStateDir(fs common.FS) (string, error) {
	return xdgDir(fs, "XDG_STATE_HOME", filepath.Join(".local", "state"))
}

func XDGCacheDir(fs common.FS) (string, error) {
	return xdgDir(fs, "XDG_CACHE_HOME", ".cache")
}

func xdgDir(fs common.FS, envKey, suffix string) (string, error) {
	if value := fs.Getenv(envKey); value != "" {
		return filepath.Join(value, "dml"), nil
	}
	home, err := fs.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, suffix, "dml"), nil
}

func SteamBaseCandidates(home string) []string {
	return []string{
		filepath.Join(home, ".steam", "steam"),
		filepath.Join(home, ".local", "share", "Steam"),
	}
}
