package configedit_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/david-torres/dml/internal/configedit"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestManagerListModConfigFilesEnumeratesConfigINIPaths(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	modRoot := filepath.Join(root, "LocalAlpha")
	for _, path := range []string{
		filepath.Join(modRoot, "Config", "XComGame.ini"),
		filepath.Join(modRoot, "Config", "Subdir", "Extra.INI"),
		filepath.Join(modRoot, "ReadMe.txt"),
		filepath.Join(modRoot, "XComEngine.ini"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte("body"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	mod := domain.Mod{ID: "local.alpha", DisplayName: "Local Alpha", Path: modRoot}
	saved, err := manager.SaveModConfigOverride(context.Background(), mod, "Config/XComGame.ini", "saved")
	if err != nil {
		t.Fatalf("save override: %v", err)
	}

	files, err := manager.ListModConfigFiles(context.Background(), mod)
	if err != nil {
		t.Fatalf("list mod config files: %v", err)
	}

	if len(files) != 2 {
		t.Fatalf("expected two ini files, got %#v", files)
	}
	if files[0].RelativePath != "Config/Subdir/Extra.INI" {
		t.Fatalf("unexpected first entry %#v", files[0])
	}
	if files[1].RelativePath != "Config/XComGame.ini" {
		t.Fatalf("unexpected second entry %#v", files[1])
	}
	if !files[1].HasOverride || files[1].OverridePath != saved.File.OverridePath {
		t.Fatalf("expected saved override metadata, got %#v", files[1])
	}
}

func TestManagerSaveModConfigOverrideBacksUpLauncherOwnedCopy(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	modRoot := filepath.Join(root, "LocalAlpha")
	configPath := filepath.Join(modRoot, "Config", "XComGame.ini")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", configPath, err)
	}
	if err := os.WriteFile(configPath, []byte("disk-original\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", configPath, err)
	}

	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	mod := domain.Mod{ID: "local.alpha", DisplayName: "Local Alpha", Path: modRoot}

	first, err := manager.SaveModConfigOverride(context.Background(), mod, "Config/XComGame.ini", "saved-one\n")
	if err != nil {
		t.Fatalf("first save override: %v", err)
	}
	second, err := manager.SaveModConfigOverride(context.Background(), mod, "Config/XComGame.ini", "saved-two\n")
	if err != nil {
		t.Fatalf("second save override: %v", err)
	}

	overrideBody, err := os.ReadFile(first.File.OverridePath)
	if err != nil {
		t.Fatalf("read override body: %v", err)
	}
	if string(overrideBody) != "saved-two\n" {
		t.Fatalf("unexpected override body %q", string(overrideBody))
	}
	if !second.Backups[0].Existed {
		t.Fatalf("expected existing override backup, got %#v", second.Backups)
	}

	rolledBack, err := manager.Rollback(context.Background(), second.ManifestPath)
	if err != nil {
		t.Fatalf("rollback second save: %v", err)
	}
	if len(rolledBack.Restored) != 1 || rolledBack.Restored[0].OriginalPath != first.File.OverridePath {
		t.Fatalf("unexpected rollback result %#v", rolledBack)
	}

	overrideBody, err = os.ReadFile(first.File.OverridePath)
	if err != nil {
		t.Fatalf("read restored override body: %v", err)
	}
	if string(overrideBody) != "saved-one\n" {
		t.Fatalf("expected restored saved-one body, got %q", string(overrideBody))
	}
}

func TestManagerApplyAndRemoveModConfigOverrideAreRollbackSafe(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	modRoot := filepath.Join(root, "LocalAlpha")
	configPath := filepath.Join(modRoot, "Config", "XComGame.ini")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", configPath, err)
	}
	if err := os.WriteFile(configPath, []byte("disk-original\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", configPath, err)
	}

	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	mod := domain.Mod{ID: "local.alpha", DisplayName: "Local Alpha", Path: modRoot}
	saved, err := manager.SaveModConfigOverride(context.Background(), mod, "Config/XComGame.ini", "saved-override\n")
	if err != nil {
		t.Fatalf("save override: %v", err)
	}

	applied, err := manager.ApplyModConfigOverride(context.Background(), mod, "Config/XComGame.ini")
	if err != nil {
		t.Fatalf("apply override: %v", err)
	}
	if applied.Action != "apply" {
		t.Fatalf("unexpected apply result %#v", applied)
	}

	diskBody, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read applied disk file: %v", err)
	}
	if string(diskBody) != "saved-override\n" {
		t.Fatalf("expected saved override on disk, got %q", string(diskBody))
	}

	if _, err := manager.RemoveModConfigOverride(context.Background(), mod, "../escape.ini"); err == nil {
		t.Fatal("expected unsafe path rejection")
	}

	removed, err := manager.RemoveModConfigOverride(context.Background(), mod, "Config/XComGame.ini")
	if err != nil {
		t.Fatalf("remove override: %v", err)
	}
	if _, err := os.Stat(saved.File.OverridePath); !os.IsNotExist(err) {
		t.Fatalf("expected override removal, got %v", err)
	}

	if _, err := manager.Rollback(context.Background(), removed.ManifestPath); err != nil {
		t.Fatalf("rollback remove: %v", err)
	}
	overrideBody, err := os.ReadFile(saved.File.OverridePath)
	if err != nil {
		t.Fatalf("read restored override: %v", err)
	}
	if string(overrideBody) != "saved-override\n" {
		t.Fatalf("expected restored override body, got %q", string(overrideBody))
	}

	if _, err := manager.Rollback(context.Background(), applied.ManifestPath); err != nil {
		t.Fatalf("rollback apply: %v", err)
	}
	diskBody, err = os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read rolled back disk file: %v", err)
	}
	if string(diskBody) != "disk-original\n" {
		t.Fatalf("expected disk rollback body, got %q", string(diskBody))
	}
}
