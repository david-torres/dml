package configedit

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestReadActiveModsMergesLiveAndDefaultNativeConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	for _, file := range []struct {
		path    string
		content string
	}{
		{
			path: filepath.Join(configRoot, "XComModOptions.ini"),
			content: "[Engine.XComModOptions]\n" +
				"ActiveMods=\"core.shared\"\n" +
				"ActiveMods=\"local.alpha\"\n",
		},
		{
			path: filepath.Join(configRoot, "DefaultModOptions.ini"),
			content: "[Engine.XComModOptions]\n" +
				"ActiveMods=\"local.alpha\"\n" +
				"ActiveMods=\"wotc.beta\"\n",
		},
	} {
		if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", file.path, err)
		}
		if err := os.WriteFile(file.path, []byte(file.content), 0o644); err != nil {
			t.Fatalf("write %s: %v", file.path, err)
		}
	}

	result, err := NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups")).ReadActiveMods(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantXCOM2,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       root,
		ConfigRoot: configRoot,
	})
	if err != nil {
		t.Fatalf("read active mods: %v", err)
	}

	if len(result.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", result.Warnings)
	}
	if len(result.Sources) != 2 {
		t.Fatalf("expected two source files, got %#v", result.Sources)
	}
	assertStringSliceEqual(t, result.ModIDs, []string{"core.shared", "local.alpha", "wotc.beta"})
}

func TestReadActiveModsUsesDefaultInstallConfigForProton(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	userConfigRoot := filepath.Join(root, "compatdata", "268500", "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2 War of the Chosen", "XComGame", "Config")
	defaultConfigRoot := filepath.Join(root, "XCom2-WarOfTheChosen", "XComGame", "Config")
	for _, file := range []struct {
		path    string
		content string
	}{
		{
			path: filepath.Join(userConfigRoot, "XComModOptions.ini"),
			content: "[Engine.XComModOptions]\n" +
				"ActiveMods=\"workshop.one\"\n",
		},
		{
			path: filepath.Join(defaultConfigRoot, "DefaultModOptions.ini"),
			content: "[Engine.XComModOptions]\n" +
				"ActiveMods=\"workshop.two\"\n",
		},
	} {
		if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", file.path, err)
		}
		if err := os.WriteFile(file.path, []byte(file.content), 0o644); err != nil {
			t.Fatalf("write %s: %v", file.path, err)
		}
	}

	result, err := NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups")).ReadActiveMods(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeProton,
		Root:       root,
		ConfigRoot: userConfigRoot,
	})
	if err != nil {
		t.Fatalf("read active mods: %v", err)
	}

	if len(result.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", result.Warnings)
	}
	assertStringSliceEqual(t, result.ModIDs, []string{"workshop.one", "workshop.two"})
	if result.Sources[0] != filepath.Join(userConfigRoot, "XComModOptions.ini") {
		t.Fatalf("expected proton user config first, got %#v", result.Sources)
	}
	if result.Sources[1] != filepath.Join(defaultConfigRoot, "DefaultModOptions.ini") {
		t.Fatalf("expected install default config second, got %#v", result.Sources)
	}
}

func TestReadActiveModsWarnsForMissingAndMalformedFiles(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	defaultPath := filepath.Join(configRoot, "DefaultModOptions.ini")
	if err := os.MkdirAll(filepath.Dir(defaultPath), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", defaultPath, err)
	}
	if err := os.WriteFile(defaultPath, []byte("[Engine.XComModOptions]\nActiveMods\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", defaultPath, err)
	}

	result, err := NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups")).ReadActiveMods(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantXCOM2,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       root,
		ConfigRoot: configRoot,
	})
	if err != nil {
		t.Fatalf("read active mods: %v", err)
	}

	if len(result.Sources) != 1 || result.Sources[0] != defaultPath {
		t.Fatalf("expected only readable default config source, got %#v", result.Sources)
	}
	if len(result.ModIDs) != 0 {
		t.Fatalf("expected no imported mod ids, got %#v", result.ModIDs)
	}
	if len(result.Warnings) != 2 {
		t.Fatalf("expected missing and malformed warnings, got %#v", result.Warnings)
	}
	if result.Warnings[0].Code != "active_mods_config_missing" {
		t.Fatalf("expected missing warning first, got %#v", result.Warnings)
	}
	if result.Warnings[1].Code != "active_mods_config_malformed" {
		t.Fatalf("expected malformed warning second, got %#v", result.Warnings)
	}
}

func assertStringSliceEqual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("unexpected slice length: got %#v want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected slice: got %#v want %#v", got, want)
		}
	}
}
