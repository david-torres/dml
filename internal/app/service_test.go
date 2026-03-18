package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/david-torres/dml/internal/compat"
	"github.com/david-torres/dml/internal/configedit"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/launch"
	"github.com/david-torres/dml/internal/platform/common"
	"github.com/david-torres/dml/internal/profiles"
)

func TestSelectInstallPrefersNativeWhenRuntimeNotSpecified(t *testing.T) {
	t.Parallel()

	install, err := selectInstall([]domain.GameInstall{
		{Variant: domain.GameVariantWOTC, Runtime: domain.RuntimeProton, Root: "/proton"},
		{Variant: domain.GameVariantWOTC, Runtime: domain.RuntimeLinuxNative, Root: "/native"},
	}, domain.GameVariantWOTC, "")
	if err != nil {
		t.Fatalf("select install: %v", err)
	}
	if install.Runtime != domain.RuntimeLinuxNative {
		t.Fatalf("expected linux-native preference, got %s", install.Runtime)
	}
}

func TestSelectInstallHonorsPreferredRuntime(t *testing.T) {
	t.Parallel()

	install, err := selectInstall([]domain.GameInstall{
		{Variant: domain.GameVariantWOTC, Runtime: domain.RuntimeLinuxNative, Root: "/native"},
		{Variant: domain.GameVariantWOTC, Runtime: domain.RuntimeProton, Root: "/proton"},
	}, domain.GameVariantWOTC, domain.RuntimeProton)
	if err != nil {
		t.Fatalf("select install: %v", err)
	}
	if install.Runtime != domain.RuntimeProton {
		t.Fatalf("expected proton runtime, got %s", install.Runtime)
	}
}

func TestCreateProfileRejectsValidationErrors(t *testing.T) {
	t.Parallel()

	service := NewService(nil, nil, profiles.NewFileStore(common.OSFS{}, t.TempDir()), nil, nil, nil, nil)
	_, warnings, err := service.CreateProfile(context.Background(), domain.Profile{
		Name: "",
		Game: "broken",
	})
	if err == nil {
		t.Fatal("expected validation failure")
	}
	if len(warnings) == 0 {
		t.Fatal("expected validation warnings")
	}
}

func TestCreateProfileWritesFile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	service := NewService(nil, nil, profiles.NewFileStore(common.OSFS{}, root), nil, nil, nil, nil)
	profile, warnings, err := service.CreateProfile(context.Background(), domain.Profile{
		Name:          "Phase 2 Created",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
	if profile.Path != filepath.Join(root, "phase-2-created.json") {
		t.Fatalf("unexpected profile path %q", profile.Path)
	}
}

func TestApplyConfigWritesManifest(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	install := domain.GameInstall{
		Variant:    domain.GameVariantXCOM2,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       root,
		ConfigRoot: configRoot,
	}
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}}, Mods: []domain.Mod{{ID: "local.alpha"}}}},
		profiles.NewFileStore(common.OSFS{}, root),
		manager,
		nil,
		launch.NewPlanner(manager, compat.Analyzer{}),
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:          "Apply",
		Game:          domain.GameVariantXCOM2,
		EnabledModIDs: []string{"local.alpha"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	result, err := service.ApplyConfig(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("apply config: %v", err)
	}
	if result.ManifestPath == "" {
		t.Fatal("expected manifest path")
	}
}

func TestDoctorHighlightsBrokenEntriesBeforeLaunch(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	install := domain.GameInstall{
		Variant:        domain.GameVariantWOTC,
		Runtime:        domain.RuntimeLinuxNative,
		Root:           root,
		ConfigRoot:     configRoot,
		ExecutablePath: "/games/XCOM2-WOTC",
	}
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{
			Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}},
			Mods: []domain.Mod{{
				ID:          "local.alpha",
				DisplayName: "Local Alpha",
				Path:        "/mods/local.alpha",
				Source:      domain.ModSource{Kind: domain.ModSourceLocal},
				Dependencies: []domain.ModDependency{{
					ID: "core.shared",
				}},
				ParseWarnings: []domain.ScanWarning{{
					Code:     "missing_mod_id",
					Severity: domain.WarningSeverityWarning,
					Message:  "metadata did not declare a mod id; using file name fallback",
					Path:     "/mods/local.alpha/LocalAlpha.XComMod",
					ModID:    "local.alpha",
				}},
			}},
			WorkshopCatalog: []domain.WorkshopMod{{
				WorkshopID: "777777777",
				Title:      "Recoverable Alpha",
				Installed:  true,
				KnownMods: []domain.KnownWorkshopMod{{
					ID:          "recoverable.alpha",
					DisplayName: "Recoverable Alpha",
				}},
			}},
		}},
		profiles.NewFileStore(common.OSFS{}, root),
		manager,
		nil,
		launch.NewPlanner(manager, compat.Analyzer{}),
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:          "Doctor",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha", "recoverable.alpha"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.Doctor(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}

	if result.Healthy {
		t.Fatalf("expected unhealthy doctor result, got %#v", result)
	}
	if result.EnabledMods != 2 || result.ScannedMods != 1 {
		t.Fatalf("unexpected summary counts %#v", result)
	}
	if result.WorkingDir != "/games" {
		t.Fatalf("expected working dir %q, got %#v", "/games", result.WorkingDir)
	}
	if len(result.Command) == 0 || result.Command[0] != "/games/XCOM2-WOTC" {
		t.Fatalf("expected resolved command, got %#v", result.Command)
	}
	if len(result.Checks) == 0 {
		t.Fatalf("expected doctor checks, got %#v", result)
	}
	if got := len(result.BrokenEntries); got != 3 {
		t.Fatalf("expected 3 broken entries, got %#v", result.BrokenEntries)
	}

	local := result.BrokenEntries[0]
	if local.ID != "local.alpha" || local.Path != "/mods/local.alpha" {
		t.Fatalf("expected local.alpha entry, got %#v", local)
	}
	if len(local.Warnings) != 1 || local.Warnings[0].Code != "missing_dependency" {
		t.Fatalf("expected missing dependency warning, got %#v", local.Warnings)
	}

	recoverable := result.BrokenEntries[1]
	if recoverable.ID != "recoverable.alpha" || !recoverable.Missing || !recoverable.Recoverable {
		t.Fatalf("expected recoverable missing entry, got %#v", recoverable)
	}

	missingDep := result.BrokenEntries[2]
	if missingDep.ID != "core.shared" || !missingDep.Missing || missingDep.Enabled {
		t.Fatalf("expected missing dependency entry, got %#v", missingDep)
	}
}

func TestImportActiveModsUpdatesExistingProfile(t *testing.T) {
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
				"ActiveMods=\"core.shared\"\n",
		},
		{
			path: filepath.Join(configRoot, "DefaultModOptions.ini"),
			content: "[Engine.XComModOptions]\n" +
				"ActiveMods=\"workshop.alpha\"\n",
		},
	} {
		if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", file.path, err)
		}
		if err := os.WriteFile(file.path, []byte(file.content), 0o644); err != nil {
			t.Fatalf("write %s: %v", file.path, err)
		}
	}

	install := domain.GameInstall{
		Variant:    domain.GameVariantXCOM2,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       root,
		ConfigRoot: configRoot,
	}
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		nil,
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		manager,
		nil,
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:            "Imported",
		Game:            domain.GameVariantXCOM2,
		EnabledModIDs:   []string{"stale.mod"},
		LaunchArguments: []string{"-review"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.ImportActiveMods(context.Background(), ImportActiveModsRequest{
		ProfilePath: profile.Path,
	})
	if err != nil {
		t.Fatalf("import active mods: %v", err)
	}

	assertStringSliceEqual(t, result.ActiveMods.ModIDs, []string{"core.shared", "workshop.alpha"})
	if result.Mode != "update" {
		t.Fatalf("expected update mode, got %#v", result)
	}

	reloaded, err := service.profiles.Load(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	assertStringSliceEqual(t, reloaded.EnabledModIDs, []string{"core.shared", "workshop.alpha"})
	assertStringSliceEqual(t, reloaded.LaunchArguments, []string{"-review"})
}

func TestImportActiveModsUpdatesExistingProfileRuntimeWhenRequested(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	protonConfigRoot := filepath.Join(root, "compatdata", "268500", "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2 War of the Chosen", "XComGame", "Config")
	installDefaultRoot := filepath.Join(root, "XCom2-WarOfTheChosen", "XComGame", "Config")
	for _, file := range []struct {
		path    string
		content string
	}{
		{
			path: filepath.Join(protonConfigRoot, "XComModOptions.ini"),
			content: "[Engine.XComModOptions]\n" +
				"ActiveMods=\"workshop.one\"\n",
		},
		{
			path: filepath.Join(installDefaultRoot, "DefaultModOptions.ini"),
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

	installs := []domain.GameInstall{
		{
			Variant:    domain.GameVariantWOTC,
			Runtime:    domain.RuntimeLinuxNative,
			Root:       root,
			ConfigRoot: filepath.Join(root, "XCom2-WarOfTheChosen", "XComGame", "Config"),
		},
		{
			Variant:    domain.GameVariantWOTC,
			Runtime:    domain.RuntimeProton,
			Root:       root,
			ConfigRoot: protonConfigRoot,
		},
	}
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: installs}},
		nil,
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		manager,
		nil,
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:             "Imported",
		Game:             domain.GameVariantWOTC,
		PreferredRuntime: domain.RuntimeLinuxNative,
		EnabledModIDs:    []string{"stale.mod"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.ImportActiveMods(context.Background(), ImportActiveModsRequest{
		ProfilePath:      profile.Path,
		PreferredRuntime: domain.RuntimeProton,
		RuntimeSet:       true,
	})
	if err != nil {
		t.Fatalf("import active mods: %v", err)
	}

	assertStringSliceEqual(t, result.ActiveMods.ModIDs, []string{"workshop.one", "workshop.two"})
	if result.GameInstall.Runtime != domain.RuntimeProton {
		t.Fatalf("expected proton install, got %#v", result.GameInstall)
	}

	reloaded, err := service.profiles.Load(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	if reloaded.PreferredRuntime != domain.RuntimeProton {
		t.Fatalf("expected proton profile runtime, got %#v", reloaded)
	}
}

func TestImportActiveModsCreatesProfileFromProtonConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	userConfigRoot := filepath.Join(root, "compatdata", "268500", "pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2 War of the Chosen", "XComGame", "Config")
	installDefaultRoot := filepath.Join(root, "XCom2-WarOfTheChosen", "XComGame", "Config")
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
			path: filepath.Join(installDefaultRoot, "DefaultModOptions.ini"),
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

	install := domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeProton,
		Root:       root,
		ConfigRoot: userConfigRoot,
	}
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		nil,
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		manager,
		nil,
		nil,
	)

	result, err := service.ImportActiveMods(context.Background(), ImportActiveModsRequest{
		Name:             "Imported WOTC",
		Game:             domain.GameVariantWOTC,
		PreferredRuntime: domain.RuntimeProton,
		Description:      "seeded from game config",
	})
	if err != nil {
		t.Fatalf("import active mods: %v", err)
	}

	if result.Mode != "create" {
		t.Fatalf("expected create mode, got %#v", result)
	}
	if result.Profile.PreferredRuntime != domain.RuntimeProton {
		t.Fatalf("expected proton profile runtime, got %#v", result.Profile)
	}
	assertStringSliceEqual(t, result.Profile.EnabledModIDs, []string{"workshop.one", "workshop.two"})
	if result.Profile.Description != "seeded from game config" {
		t.Fatalf("expected description to be preserved, got %#v", result.Profile)
	}
}

func TestEditProfileModTreeEnableAddsDependencyClosure(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	install := domain.GameInstall{
		Variant: domain.GameVariantWOTC,
		Runtime: domain.RuntimeLinuxNative,
		Root:    root,
	}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{
			Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}},
			Mods: []domain.Mod{
				{ID: "core.shared"},
				{
					ID: "local.alpha",
					Dependencies: []domain.ModDependency{{
						ID: "core.shared",
					}},
				},
			},
		}},
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		nil,
		nil,
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:          "TreeEnable",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"existing.mod"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.EditProfileModTree(context.Background(), profile.Path, "local.alpha", "enable")
	if err != nil {
		t.Fatalf("enable tree: %v", err)
	}

	if !result.Changed {
		t.Fatalf("expected profile change, got %#v", result)
	}
	assertStringSliceEqual(t, result.AddedModIDs, []string{"core.shared", "local.alpha"})

	reloaded, err := service.profiles.Load(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	assertStringSliceEqual(t, reloaded.EnabledModIDs, []string{"existing.mod", "core.shared", "local.alpha"})
}

func TestEditProfileModTreeEnableUsesWorkshopDependencyHydrator(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	install := domain.GameInstall{
		Variant: domain.GameVariantWOTC,
		Runtime: domain.RuntimeLinuxNative,
		Root:    root,
	}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{
			Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}, StatePath: filepath.Join(root, "state")},
			Mods: []domain.Mod{
				{ID: "reaper.cannibal"},
				{ID: "raider.collectors"},
			},
		}},
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		nil,
		nil,
		nil,
	)
	service.workshopDeps = staticWorkshopDependencyResolver{
		mods: []domain.Mod{
			{ID: "reaper.cannibal"},
			{
				ID: "raider.collectors",
				Dependencies: []domain.ModDependency{{
					ID: "reaper.cannibal",
				}},
			},
		},
	}
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:          "TreeEnableWorkshopDeps",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"existing.mod"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.EditProfileModTree(context.Background(), profile.Path, "raider.collectors", "enable")
	if err != nil {
		t.Fatalf("enable tree: %v", err)
	}

	assertStringSliceEqual(t, result.AddedModIDs, []string{"reaper.cannibal", "raider.collectors"})

	reloaded, err := service.profiles.Load(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	assertStringSliceEqual(t, reloaded.EnabledModIDs, []string{"existing.mod", "reaper.cannibal", "raider.collectors"})
}

func TestEditProfileModTreeDisableRemovesDependents(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	install := domain.GameInstall{
		Variant: domain.GameVariantWOTC,
		Runtime: domain.RuntimeLinuxNative,
		Root:    root,
	}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{
			Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}},
			Mods: []domain.Mod{
				{ID: "X2WOTCCommunityHighlander"},
				{
					ID: "XCOM2RPGOverhaul",
					Dependencies: []domain.ModDependency{{
						ID: "X2WOTCCommunityHighlander",
					}},
				},
				{
					ID: "rpgo.plugin.alpha",
					Dependencies: []domain.ModDependency{{
						ID: "XCOM2RPGOverhaul",
					}},
				},
				{
					ID: "rpgo.plugin.beta",
					Dependencies: []domain.ModDependency{{
						ID: "rpgo.plugin.alpha",
					}},
				},
				{ID: "standalone.mod"},
			},
		}},
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		nil,
		nil,
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name: "TreeDisable",
		Game: domain.GameVariantWOTC,
		EnabledModIDs: []string{
			"X2WOTCCommunityHighlander",
			"XCOM2RPGOverhaul",
			"rpgo.plugin.alpha",
			"rpgo.plugin.beta",
			"standalone.mod",
		},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.EditProfileModTree(context.Background(), profile.Path, "XCOM2RPGOverhaul", "disable")
	if err != nil {
		t.Fatalf("disable tree: %v", err)
	}

	if !result.Changed {
		t.Fatalf("expected profile change, got %#v", result)
	}
	assertStringSliceEqual(t, result.RemovedModIDs, []string{"XCOM2RPGOverhaul", "rpgo.plugin.alpha", "rpgo.plugin.beta"})

	reloaded, err := service.profiles.Load(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	assertStringSliceEqual(t, reloaded.EnabledModIDs, []string{"X2WOTCCommunityHighlander", "standalone.mod"})
}

func TestEditProfileModTreeDisableWarnsWhenNoDependentsAreDeclared(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	install := domain.GameInstall{
		Variant: domain.GameVariantWOTC,
		Runtime: domain.RuntimeLinuxNative,
		Root:    root,
	}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{
			Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}},
			Mods: []domain.Mod{
				{ID: "XCOM2RPGOverhaul"},
				{ID: "addon.without.dependency.metadata"},
			},
		}},
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		nil,
		nil,
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:          "TreeDisableWarn",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"XCOM2RPGOverhaul", "addon.without.dependency.metadata"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.EditProfileModTree(context.Background(), profile.Path, "XCOM2RPGOverhaul", "disable")
	if err != nil {
		t.Fatalf("disable tree: %v", err)
	}

	assertStringSliceEqual(t, result.RemovedModIDs, []string{"XCOM2RPGOverhaul"})
	if len(result.Warnings) != 1 || result.Warnings[0].Code != "profile_tree_no_dependents_detected" {
		t.Fatalf("expected no-dependents warning, got %#v", result.Warnings)
	}
}

func TestEditProfileModTreeDisableAddsProfileOverride(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	install := domain.GameInstall{
		Variant: domain.GameVariantWOTC,
		Runtime: domain.RuntimeLinuxNative,
		Root:    root,
	}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{
			Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}},
			Mods: []domain.Mod{
				{ID: "core.shared"},
				{
					ID:           "local.alpha",
					Dependencies: []domain.ModDependency{{ID: "core.shared"}},
				},
			},
		}},
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		nil,
		nil,
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:          "TreeDisableOverride",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"core.shared", "local.alpha"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.EditProfileModTree(context.Background(), profile.Path, "core.shared", "disable")
	if err != nil {
		t.Fatalf("disable tree: %v", err)
	}
	if !result.Changed {
		t.Fatalf("expected profile change, got %#v", result)
	}

	reloaded, err := service.profiles.Load(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	assertStringSliceEqual(t, reloaded.EnabledModIDs, nil)
	assertStringSliceEqual(t, reloaded.DisabledModIDs, []string{"core.shared"})
}

func TestEditProfileModTreeEnableClearsProfileOverride(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	install := domain.GameInstall{
		Variant: domain.GameVariantWOTC,
		Runtime: domain.RuntimeLinuxNative,
		Root:    root,
	}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{
			Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}},
			Mods: []domain.Mod{
				{ID: "core.shared"},
				{
					ID:           "local.alpha",
					Dependencies: []domain.ModDependency{{ID: "core.shared"}},
				},
			},
		}},
		profiles.NewFileStore(common.OSFS{}, root),
		nil,
		nil,
		nil,
		nil,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:           "TreeEnableOverride",
		Game:           domain.GameVariantWOTC,
		EnabledModIDs:  []string{"local.alpha"},
		DisabledModIDs: []string{"core.shared"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.EditProfileModTree(context.Background(), profile.Path, "core.shared", "enable")
	if err != nil {
		t.Fatalf("enable tree: %v", err)
	}
	if !result.Changed {
		t.Fatalf("expected profile change, got %#v", result)
	}

	reloaded, err := service.profiles.Load(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("reload profile: %v", err)
	}
	assertStringSliceEqual(t, reloaded.EnabledModIDs, []string{"local.alpha", "core.shared"})
	assertStringSliceEqual(t, reloaded.DisabledModIDs, nil)
}

type staticDetector struct {
	result domain.DetectionResult
	err    error
}

func (d staticDetector) Detect(context.Context) (domain.DetectionResult, error) {
	return d.result, d.err
}

type staticScanner struct {
	result domain.ScanResult
	err    error
}

func (s staticScanner) Scan(context.Context, domain.DetectionResult) (domain.ScanResult, error) {
	return s.result, s.err
}

type staticWorkshopDependencyResolver struct {
	mods     []domain.Mod
	catalog  []domain.WorkshopMod
	warnings []domain.ScanWarning
	err      error
}

func (r staticWorkshopDependencyResolver) Hydrate(_ context.Context, _ string, _ []string, mods []domain.Mod, catalog []domain.WorkshopMod) ([]domain.Mod, []domain.WorkshopMod, []domain.ScanWarning, error) {
	if r.err != nil {
		return nil, nil, nil, r.err
	}
	if r.mods == nil {
		r.mods = mods
	}
	if r.catalog == nil {
		r.catalog = catalog
	}
	return r.mods, r.catalog, r.warnings, nil
}

func TestLaunchAppliesConfigAndExecutes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	install := domain.GameInstall{
		Variant:        domain.GameVariantXCOM2,
		Runtime:        domain.RuntimeLinuxNative,
		Root:           root,
		ConfigRoot:     configRoot,
		ExecutablePath: "/games/XCOM2",
	}
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	executor := &stubExecutor{}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}}, Mods: []domain.Mod{{ID: "local.alpha"}}}},
		profiles.NewFileStore(common.OSFS{}, root),
		manager,
		nil,
		launch.NewPlanner(manager, compat.Analyzer{}),
		executor,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:            "Launch",
		Game:            domain.GameVariantXCOM2,
		EnabledModIDs:   []string{"local.alpha"},
		LaunchPresets:   []string{"review"},
		LaunchArguments: []string{"-allowConsole"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.Launch(context.Background(), profile.Path)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if result.AppliedConfig == nil || result.AppliedConfig.ManifestPath == "" {
		t.Fatalf("expected applied config manifest, got %#v", result)
	}
	if executor.plan.Command[0] != "/games/XCOM2" {
		t.Fatalf("unexpected executed command %#v", executor.plan.Command)
	}
	if len(executor.plan.Arguments) != 2 || executor.plan.Arguments[0] != "-review" || executor.plan.Arguments[1] != "-allowConsole" {
		t.Fatalf("unexpected resolved arguments %#v", executor.plan.Arguments)
	}
	if len(executor.plan.Command) != 3 || executor.plan.Command[1] != "-review" || executor.plan.Command[2] != "-allowConsole" {
		t.Fatalf("unexpected executed command %#v", executor.plan.Command)
	}
}

func TestLaunchReturnsExecutorError(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	install := domain.GameInstall{
		Variant:        domain.GameVariantXCOM2,
		Runtime:        domain.RuntimeLinuxNative,
		Root:           root,
		ConfigRoot:     filepath.Join(root, "XComGame", "Config"),
		ExecutablePath: "/games/XCOM2",
	}
	manager := configedit.NewManager(common.OSFS{}, filepath.Join(root, ".dml", "backups"))
	executor := &stubExecutor{err: errors.New("exec failed")}
	service := NewService(
		staticDetector{result: domain.DetectionResult{Installs: []domain.GameInstall{install}}},
		staticScanner{result: domain.ScanResult{Detected: domain.DetectionResult{Installs: []domain.GameInstall{install}}, Mods: []domain.Mod{{ID: "local.alpha"}}}},
		profiles.NewFileStore(common.OSFS{}, root),
		manager,
		nil,
		launch.NewPlanner(manager, compat.Analyzer{}),
		executor,
	)
	profile, err := service.profiles.Create(context.Background(), domain.Profile{
		Name:          "LaunchError",
		Game:          domain.GameVariantXCOM2,
		EnabledModIDs: []string{"local.alpha"},
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}

	result, err := service.Launch(context.Background(), profile.Path)
	if err == nil {
		t.Fatal("expected executor error")
	}
	if result.AppliedConfig == nil {
		t.Fatalf("expected applied config result even on executor failure, got %#v", result)
	}
}

type stubExecutor struct {
	plan domain.LaunchPlan
	err  error
}

func (e *stubExecutor) Execute(_ context.Context, plan domain.LaunchPlan) (domain.LaunchExecutionResult, error) {
	e.plan = plan
	return domain.LaunchExecutionResult{
		Plan:     plan,
		ExitCode: 0,
	}, e.err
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
