package configedit_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/david-torres/dml/internal/configedit"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestManagerPreviewBuildsIniContent(t *testing.T) {
	t.Parallel()

	manager := configedit.NewManager(common.OSFS{}, t.TempDir())
	previews, warnings, err := manager.Preview(context.Background(), domain.GameInstall{
		Variant: domain.GameVariantWOTC,
		Root:    "/games/XCOM 2",
	}, domain.Profile{
		Name:          "test-profile",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha", "core.shared"},
		Config:        map[string]string{"SkipIntro": "true"},
	}, []domain.Mod{{ID: "local.alpha"}, {ID: "core.shared"}})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
	if len(previews) != 2 {
		t.Fatalf("expected two previews, got %d", len(previews))
	}
	modOptions := previewByBaseName(previews, "XComModOptions.ini")
	if !strings.Contains(modOptions.Content, "ActiveMods=\"local.alpha\"") {
		t.Fatalf("missing active mod entry:\n%s", modOptions.Content)
	}
	if !strings.Contains(modOptions.Path, "XCom2-WarOfTheChosen") {
		t.Fatalf("unexpected preview path %q", modOptions.Path)
	}

	engine := previewByBaseName(previews, "XComEngine.ini")
	if !strings.Contains(engine.Content, "[Engine.DownloadableContentEnumerator]") {
		t.Fatalf("missing engine mod-root section:\n%s", engine.Content)
	}
}

func TestManagerPreviewUsesExplicitConfigRoot(t *testing.T) {
	t.Parallel()

	manager := configedit.NewManager(common.OSFS{}, t.TempDir())
	previews, _, err := manager.Preview(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeProton,
		Root:       "/games/XCOM 2",
		ConfigRoot: "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config",
	}, domain.Profile{
		Name:          "proton-profile",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	}, []domain.Mod{{
		ID: "local.alpha",
		Source: domain.ModSource{
			Kind: domain.ModSourceWorkshop,
			Root: "/steam/library/steamapps/workshop/content/268500",
		},
	}})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(previews) != 4 {
		t.Fatalf("expected four proton previews, got %#v", previews)
	}
	userModOptions := previewByPath(previews, "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config/XComModOptions.ini")
	if got := userModOptions.Path; got != "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config/XComModOptions.ini" {
		t.Fatalf("unexpected proton user preview path %q", got)
	}
	installModOptions := previewByPath(previews, "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Config/XComModOptions.ini")
	if got := installModOptions.Path; got != "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Config/XComModOptions.ini" {
		t.Fatalf("unexpected proton install preview path %q", got)
	}
	defaultModOptions := previewByPath(previews, "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Config/DefaultModOptions.ini")
	if got := defaultModOptions.Path; got != "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Config/DefaultModOptions.ini" {
		t.Fatalf("unexpected proton default preview path %q", got)
	}
	for _, preview := range []domain.ConfigWritePreview{userModOptions, installModOptions, defaultModOptions} {
		if !strings.Contains(preview.Content, "ActiveMods=\"local.alpha\"") {
			t.Fatalf("expected selected mod in proton active-mod preview:\n%s", preview.Content)
		}
	}
	engine := previewByPath(previews, "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config/XComEngine.ini")
	if got := engine.Path; got != "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config/XComEngine.ini" {
		t.Fatalf("unexpected proton engine path %q", got)
	}
	if !strings.Contains(engine.Content, `ModRootDirs=Z:\steam\library\steamapps\workshop\content\268500\`) {
		t.Fatalf("expected proton engine mod root in preview:\n%s", engine.Content)
	}
}

func TestManagerPreviewRewritesEngineConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	enginePath := filepath.Join(configRoot, "XComEngine.ini")
	if err := os.MkdirAll(configRoot, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(enginePath, []byte(strings.Join([]string{
		"[Engine.Engine]",
		"+ModClassOverrides=(BaseGameClass=\"X\",ModClass=\"Y\")",
		"SomeOtherSetting=true",
		"",
		"[Engine.DownloadableContentEnumerator]",
		"ModRootDirs=/old/root/",
		"",
		"[SystemSettings]",
		"Gamma=50.0",
		"",
	}, "\n")), 0o644); err != nil {
		t.Fatalf("seed engine file: %v", err)
	}

	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	previews, _, err := manager.Preview(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       root,
		ConfigRoot: configRoot,
		ModRoots: []domain.ModSource{
			{Kind: domain.ModSourceLocal, Root: filepath.Join(root, "XCom2-WarOfTheChosen", "XComGame", "Mods")},
			{Kind: domain.ModSourceWorkshop, Root: filepath.Join(root, "steamapps", "workshop", "content", "268500")},
		},
	}, domain.Profile{
		Name: "engine-rewrite",
		Game: domain.GameVariantWOTC,
	}, nil)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}

	engine := previewByBaseName(previews, "XComEngine.ini")
	if strings.Contains(engine.Content, "ModClassOverrides") {
		t.Fatalf("expected stale ModClassOverrides removal:\n%s", engine.Content)
	}
	if !strings.Contains(engine.Content, "SomeOtherSetting=true") || !strings.Contains(engine.Content, "Gamma=50.0") {
		t.Fatalf("expected unrelated engine settings preserved:\n%s", engine.Content)
	}
	if strings.Contains(engine.Content, "ModRootDirs=/old/root/") {
		t.Fatalf("expected old mod root removal:\n%s", engine.Content)
	}
	if !strings.Contains(engine.Content, "ModRootDirs="+filepath.Join(root, "XCom2-WarOfTheChosen", "XComGame", "Mods")+"/") {
		t.Fatalf("expected rewritten local mod root:\n%s", engine.Content)
	}
	if !strings.Contains(engine.Content, "ModRootDirs="+filepath.Join(root, "steamapps", "workshop", "content", "268500")+"/") {
		t.Fatalf("expected rewritten workshop mod root:\n%s", engine.Content)
	}
}

func TestManagerApplyAndRollback(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	modOptionsPath := filepath.Join(configRoot, "XComModOptions.ini")
	enginePath := filepath.Join(configRoot, "XComEngine.ini")
	if err := os.MkdirAll(configRoot, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(modOptionsPath, []byte("old-config\n"), 0o644); err != nil {
		t.Fatalf("seed mod options: %v", err)
	}
	if err := os.WriteFile(enginePath, []byte("[Engine.Engine]\n+ModClassOverrides=(BaseGameClass=\"X\",ModClass=\"Y\")\n"), 0o644); err != nil {
		t.Fatalf("seed engine file: %v", err)
	}

	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	applied, err := manager.Apply(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantXCOM2,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       root,
		ConfigRoot: configRoot,
		ModRoots: []domain.ModSource{
			{Kind: domain.ModSourceLocal, Root: filepath.Join(root, "XComGame", "Mods")},
		},
	}, domain.Profile{
		Name:          "apply-test",
		Game:          domain.GameVariantXCOM2,
		EnabledModIDs: []string{"local.alpha"},
	}, []domain.Mod{{ID: "local.alpha"}})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	body, err := os.ReadFile(modOptionsPath)
	if err != nil {
		t.Fatalf("read applied file: %v", err)
	}
	if !strings.Contains(string(body), "ActiveMods=\"local.alpha\"") {
		t.Fatalf("unexpected applied content:\n%s", string(body))
	}
	engineBody, err := os.ReadFile(enginePath)
	if err != nil {
		t.Fatalf("read applied engine file: %v", err)
	}
	if strings.Contains(string(engineBody), "ModClassOverrides") {
		t.Fatalf("expected stale engine overrides removed:\n%s", string(engineBody))
	}
	if !strings.Contains(string(engineBody), "ModRootDirs="+filepath.Join(root, "XComGame", "Mods")+"/") {
		t.Fatalf("expected local mod root in engine config:\n%s", string(engineBody))
	}
	if applied.ManifestPath == "" || len(applied.Backups) != 2 {
		t.Fatalf("unexpected apply result %#v", applied)
	}
	for _, backup := range applied.Backups {
		if !backup.Existed {
			t.Fatalf("expected existing file backup, got %#v", applied.Backups)
		}
	}

	rolledBack, err := manager.Rollback(context.Background(), applied.ManifestPath)
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if rolledBack.ManifestPath != applied.ManifestPath {
		t.Fatalf("unexpected rollback result %#v", rolledBack)
	}

	restored, err := os.ReadFile(modOptionsPath)
	if err != nil {
		t.Fatalf("read restored file: %v", err)
	}
	if string(restored) != "old-config\n" {
		t.Fatalf("unexpected restored content %q", string(restored))
	}
	restoredEngine, err := os.ReadFile(enginePath)
	if err != nil {
		t.Fatalf("read restored engine file: %v", err)
	}
	if string(restoredEngine) != "[Engine.Engine]\n+ModClassOverrides=(BaseGameClass=\"X\",ModClass=\"Y\")\n" {
		t.Fatalf("unexpected restored engine content %q", string(restoredEngine))
	}
}

func TestManagerRollbackRemovesNewConfigFile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	applied, err := manager.Apply(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantXCOM2,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       root,
		ConfigRoot: configRoot,
		ModRoots: []domain.ModSource{
			{Kind: domain.ModSourceLocal, Root: filepath.Join(root, "XComGame", "Mods")},
		},
	}, domain.Profile{
		Name:          "new-file-test",
		Game:          domain.GameVariantXCOM2,
		EnabledModIDs: []string{"local.alpha"},
	}, []domain.Mod{{ID: "local.alpha"}})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	modOptionsPath := filepath.Join(configRoot, "XComModOptions.ini")
	if _, err := os.Stat(modOptionsPath); err != nil {
		t.Fatalf("expected config file after apply: %v", err)
	}
	enginePath := filepath.Join(configRoot, "XComEngine.ini")
	if _, err := os.Stat(enginePath); err != nil {
		t.Fatalf("expected engine config file after apply: %v", err)
	}

	if _, err := manager.Rollback(context.Background(), applied.ManifestPath); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if _, err := os.Stat(modOptionsPath); !os.IsNotExist(err) {
		t.Fatalf("expected config file removal after rollback, got %v", err)
	}
	if _, err := os.Stat(enginePath); !os.IsNotExist(err) {
		t.Fatalf("expected engine file removal after rollback, got %v", err)
	}
}

func TestManagerApplyForProtonRewritesInstallAndDefaultModOptions(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	userConfigRoot := filepath.Join(root, "compatdata", "268500", "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2 War of the Chosen", "XComGame", "Config")
	installConfigRoot := filepath.Join(root, "XCom2-WarOfTheChosen", "XComGame", "Config")
	userModOptionsPath := filepath.Join(userConfigRoot, "XComModOptions.ini")
	installModOptionsPath := filepath.Join(installConfigRoot, "XComModOptions.ini")
	defaultModOptionsPath := filepath.Join(installConfigRoot, "DefaultModOptions.ini")
	enginePath := filepath.Join(userConfigRoot, "XComEngine.ini")

	for path, content := range map[string]string{
		userModOptionsPath:    "[Engine.XComModOptions]\nActiveMods=stale.user\n",
		installModOptionsPath: "[Engine.XComModOptions]\nActiveMods=stale.install\n",
		defaultModOptionsPath: "[Engine.XComModOptions]\nActiveMods=stale.default\n",
		enginePath:            "[Engine.Engine]\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("seed %s: %v", path, err)
		}
	}

	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	applied, err := manager.Apply(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeProton,
		Root:       root,
		ConfigRoot: userConfigRoot,
	}, domain.Profile{
		Name:          "proton-apply",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	}, []domain.Mod{{ID: "local.alpha"}})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}

	for _, path := range []string{userModOptionsPath, installModOptionsPath, defaultModOptionsPath} {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(body)
		if !strings.Contains(text, "ActiveMods=\"local.alpha\"") {
			t.Fatalf("expected rewritten active mods in %s:\n%s", path, text)
		}
		if strings.Contains(text, "stale.") {
			t.Fatalf("expected stale entries removed in %s:\n%s", path, text)
		}
		if !strings.Contains(text, "[DML]") {
			t.Fatalf("expected dml marker in %s:\n%s", path, text)
		}
	}

	if got := len(applied.Backups); got != 4 {
		t.Fatalf("expected 4 backups for proton apply, got %#v", applied.Backups)
	}
}

func previewByBaseName(previews []domain.ConfigWritePreview, base string) domain.ConfigWritePreview {
	for _, preview := range previews {
		if filepath.Base(preview.Path) == base {
			return preview
		}
	}
	return domain.ConfigWritePreview{}
}

func previewByPath(previews []domain.ConfigWritePreview, path string) domain.ConfigWritePreview {
	for _, preview := range previews {
		if preview.Path == path {
			return preview
		}
	}
	return domain.ConfigWritePreview{}
}
