package mods_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/mods"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestScannerScansFixtureRoots(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..", "testdata", "fixtures", "scan")
	scanner := mods.NewScanner(common.OSFS{})
	result, err := scanner.Scan(context.Background(), domain.DetectionResult{
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantXCOM2,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceLocal, Root: filepath.Join(root, "local")},
				{Kind: domain.ModSourceWorkshop, Root: filepath.Join(root, "workshop")},
			},
		}},
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.Mods) != 4 {
		t.Fatalf("expected 4 mods, got %d", len(result.Mods))
	}
	if len(result.Warnings) == 0 {
		t.Fatal("expected warnings from broken fixture")
	}
}

func TestScannerParsesAlternateMetadataFileShape(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	modRoot := filepath.Join(root, "local", "LegacyBravo")
	if err := os.MkdirAll(modRoot, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	fixture := filepath.Join("..", "..", "testdata", "fixtures", "mods", "variants", "LegacyMetadata.XComMod")
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(modRoot, "LegacyMetadata.XComMod"), data, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	scanner := mods.NewScanner(common.OSFS{})
	result, err := scanner.Scan(context.Background(), domain.DetectionResult{
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantXCOM2,
			Runtime: domain.RuntimeLinuxNative,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceLocal, Root: filepath.Join(root, "local")},
			},
		}},
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.Mods) != 1 {
		t.Fatalf("expected 1 mod, got %d", len(result.Mods))
	}
	if result.Mods[0].ID != "legacy.bravo" {
		t.Fatalf("unexpected parsed mod %#v", result.Mods[0])
	}
}

func TestScannerHydratesWorkshopMetadataFromSteamManifest(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	localModRoot := filepath.Join(root, "local", "HydratedAlpha")
	workshopRoot := filepath.Join(root, "steamapps", "workshop", "content", "268500")
	if err := os.MkdirAll(localModRoot, 0o755); err != nil {
		t.Fatalf("mkdir local: %v", err)
	}
	if err := os.MkdirAll(workshopRoot, 0o755); err != nil {
		t.Fatalf("mkdir workshop: %v", err)
	}

	metadata := "[mod]\nid=hydrated.alpha\npublishedfileid=555555555\n"
	if err := os.WriteFile(filepath.Join(localModRoot, "HydratedAlpha.XComMod"), []byte(metadata), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	manifest := `"AppWorkshop"
{
	"WorkshopItemDetails"
	{
		"555555555"
		{
			"title" "Hydrated Alpha"
			"description" "Recovered from Steam metadata"
			"children"
			{
				"0" "111111111"
			}
		}
	}
}`
	if err := os.WriteFile(filepath.Join(root, "steamapps", "workshop", "appworkshop_268500.acf"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	scanner := mods.NewScanner(common.OSFS{})
	result, err := scanner.Scan(context.Background(), domain.DetectionResult{
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantWOTC,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceLocal, Root: filepath.Join(root, "local")},
				{Kind: domain.ModSourceWorkshop, Root: workshopRoot},
			},
		}},
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.Mods) != 1 {
		t.Fatalf("expected 1 mod, got %d", len(result.Mods))
	}
	mod := result.Mods[0]
	if mod.DisplayName != "Hydrated Alpha" {
		t.Fatalf("expected hydrated title, got %#v", mod)
	}
	if mod.Description != "Recovered from Steam metadata" {
		t.Fatalf("expected hydrated description, got %#v", mod)
	}
	if len(mod.Dependencies) != 1 || mod.Dependencies[0].ID != "111111111" || mod.Dependencies[0].Reason != "steam_workshop" {
		t.Fatalf("expected hydrated dependency, got %#v", mod.Dependencies)
	}
	if len(result.WorkshopCatalog) != 1 || result.WorkshopCatalog[0].WorkshopID != "555555555" {
		t.Fatalf("expected workshop catalog, got %#v", result.WorkshopCatalog)
	}
}

func TestScannerInfersWorkshopIDFromDirectoryName(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	workshopModRoot := filepath.Join(root, "steamapps", "workshop", "content", "268500", "666666666")
	if err := os.MkdirAll(workshopModRoot, 0o755); err != nil {
		t.Fatalf("mkdir workshop mod: %v", err)
	}

	metadata := "[mod]\nid=inferred.alpha\n"
	if err := os.WriteFile(filepath.Join(workshopModRoot, "InferredAlpha.XComMod"), []byte(metadata), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	manifest := `"AppWorkshop"
{
	"WorkshopItemsInstalled"
	{
		"666666666"
		{
			"size" "123"
		}
	}
	"WorkshopItemDetails"
	{
		"666666666"
		{
			"title" "Inferred Alpha"
		}
	}
}`
	if err := os.WriteFile(filepath.Join(root, "steamapps", "workshop", "appworkshop_268500.acf"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	scanner := mods.NewScanner(common.OSFS{})
	result, err := scanner.Scan(context.Background(), domain.DetectionResult{
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantWOTC,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceWorkshop, Root: filepath.Join(root, "steamapps", "workshop", "content", "268500")},
			},
		}},
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.Mods) != 1 {
		t.Fatalf("expected 1 mod, got %d", len(result.Mods))
	}
	if result.Mods[0].WorkshopID != "666666666" {
		t.Fatalf("expected inferred workshop id, got %#v", result.Mods[0])
	}
	if result.Mods[0].DisplayName != "Inferred Alpha" {
		t.Fatalf("expected hydrated title, got %#v", result.Mods[0])
	}
}

func TestScannerFallsBackToDirectoryWorkshopIDWhenMetadataUsesZero(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	workshopModRoot := filepath.Join(root, "steamapps", "workshop", "content", "268500", "2247101104")
	if err := os.MkdirAll(workshopModRoot, 0o755); err != nil {
		t.Fatalf("mkdir workshop mod: %v", err)
	}

	metadata := "[mod]\nid=reaper.banshee\npublishedfileid=0\n"
	if err := os.WriteFile(filepath.Join(workshopModRoot, "ReaperBanshee.XComMod"), []byte(metadata), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	manifest := `"AppWorkshop"
{
	"WorkshopItemsInstalled"
	{
		"2247101104"
		{
			"size" "123"
		}
	}
	"WorkshopItemDetails"
	{
		"2247101104"
		{
			"title" "Reaper Banshee"
		}
	}
}`
	if err := os.WriteFile(filepath.Join(root, "steamapps", "workshop", "appworkshop_268500.acf"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	scanner := mods.NewScanner(common.OSFS{})
	result, err := scanner.Scan(context.Background(), domain.DetectionResult{
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantWOTC,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceWorkshop, Root: filepath.Join(root, "steamapps", "workshop", "content", "268500")},
			},
		}},
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.Mods) != 1 {
		t.Fatalf("expected 1 mod, got %d", len(result.Mods))
	}
	if result.Mods[0].WorkshopID != "2247101104" {
		t.Fatalf("expected fallback workshop id, got %#v", result.Mods[0])
	}
	if result.Mods[0].DisplayName != "Reaper Banshee" {
		t.Fatalf("expected hydrated title, got %#v", result.Mods[0])
	}
}

func TestScannerDiscoversRuntimeOverridesFromFixtureModContent(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..", "testdata", "fixtures", "scan", "conflicts")
	scanner := mods.NewScanner(common.OSFS{})
	result, err := scanner.Scan(context.Background(), domain.DetectionResult{
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantWOTC,
			Runtime: domain.RuntimeLinuxNative,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceLocal, Root: filepath.Join(root, "local")},
			},
		}},
	})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}

	if len(result.Mods) != 2 {
		t.Fatalf("expected 2 mods, got %d", len(result.Mods))
	}

	overrideAlpha := modByID(result.Mods, "override.alpha")
	if len(overrideAlpha.RuntimeOverrides) != 2 {
		t.Fatalf("expected 2 runtime overrides for override.alpha, got %#v", overrideAlpha.RuntimeOverrides)
	}
	alphaClass := overrideByBaseClass(overrideAlpha.RuntimeOverrides, "UIShell")
	if alphaClass.BaseClass != "UIShell" || alphaClass.Kind != domain.ModRuntimeOverrideClass {
		t.Fatalf("expected UIShell class override, got %#v", alphaClass)
	}
	alphaListener := overrideByBaseClass(overrideAlpha.RuntimeOverrides, "UIArmory")
	if alphaListener.BaseClass != "UIArmory" || alphaListener.Kind != domain.ModRuntimeOverrideUIScreenListener {
		t.Fatalf("expected UIArmory listener override, got %#v", alphaListener)
	}

	listenerBeta := modByID(result.Mods, "listener.beta")
	if len(listenerBeta.RuntimeOverrides) != 1 {
		t.Fatalf("expected 1 runtime override for listener.beta, got %#v", listenerBeta.RuntimeOverrides)
	}
	if listenerBeta.RuntimeOverrides[0].BaseClass != "UIShell" || listenerBeta.RuntimeOverrides[0].Kind != domain.ModRuntimeOverrideUIScreenListener {
		t.Fatalf("unexpected listener override %#v", listenerBeta.RuntimeOverrides[0])
	}
}

func TestScannerPersistsKnownWorkshopModsForRecovery(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	statePath := filepath.Join(root, "state")
	workshopRoot := filepath.Join(root, "steamapps", "workshop", "content", "268500")
	workshopModRoot := filepath.Join(workshopRoot, "777777777")
	if err := os.MkdirAll(workshopModRoot, 0o755); err != nil {
		t.Fatalf("mkdir workshop mod: %v", err)
	}

	metadata := "[mod]\nid=recoverable.alpha\ntitle=Recoverable Alpha\n"
	if err := os.WriteFile(filepath.Join(workshopModRoot, "RecoverableAlpha.XComMod"), []byte(metadata), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "steamapps", "workshop", "appworkshop_268500.acf"), []byte(installedWorkshopManifest("777777777", "Recoverable Alpha")), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	scanner := mods.NewScanner(common.OSFS{})
	detected := domain.DetectionResult{
		StatePath: statePath,
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantWOTC,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceWorkshop, Root: workshopRoot},
			},
		}},
	}

	first, err := scanner.Scan(context.Background(), detected)
	if err != nil {
		t.Fatalf("first scan: %v", err)
	}
	if len(first.RecoverableMods) != 0 {
		t.Fatalf("expected no recoverable mods on initial scan, got %#v", first.RecoverableMods)
	}
	if len(first.WorkshopCatalog) != 1 || len(first.WorkshopCatalog[0].KnownMods) != 1 {
		t.Fatalf("expected persisted workshop identity, got %#v", first.WorkshopCatalog)
	}

	if err := os.RemoveAll(workshopModRoot); err != nil {
		t.Fatalf("remove workshop mod: %v", err)
	}

	second, err := scanner.Scan(context.Background(), detected)
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if len(second.Mods) != 0 {
		t.Fatalf("expected no loaded mods after removal, got %#v", second.Mods)
	}
	if len(second.RecoverableMods) != 1 {
		t.Fatalf("expected one recoverable mod, got %#v", second.RecoverableMods)
	}
	recoverable := second.RecoverableMods[0]
	if recoverable.ID != "recoverable.alpha" || recoverable.WorkshopID != "777777777" {
		t.Fatalf("unexpected recoverable mod %#v", recoverable)
	}
	if !recoverable.Installed || !recoverable.Recoverable || recoverable.Loaded {
		t.Fatalf("expected installed-but-unloaded recoverable mod, got %#v", recoverable)
	}
	if recoverable.LastSeenAt.IsZero() {
		t.Fatalf("expected last seen timestamp, got %#v", recoverable)
	}

	data, err := os.ReadFile(filepath.Join(statePath, "workshop_inventory.json"))
	if err != nil {
		t.Fatalf("read workshop inventory: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("expected persisted workshop inventory state")
	}
}

func TestScannerRecoversWorkshopModsFromStateWhenManifestIsMissing(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	statePath := filepath.Join(root, "state")
	workshopRoot := filepath.Join(root, "steamapps", "workshop", "content", "268500")
	workshopModRoot := filepath.Join(workshopRoot, "888888888")
	if err := os.MkdirAll(workshopModRoot, 0o755); err != nil {
		t.Fatalf("mkdir workshop mod: %v", err)
	}

	metadata := "[mod]\nid=missing.manifest\n"
	if err := os.WriteFile(filepath.Join(workshopModRoot, "MissingManifest.XComMod"), []byte(metadata), 0o644); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	manifestPath := filepath.Join(root, "steamapps", "workshop", "appworkshop_268500.acf")
	if err := os.WriteFile(manifestPath, []byte(installedWorkshopManifest("888888888", "Manifest Missing")), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	scanner := mods.NewScanner(common.OSFS{})
	detected := domain.DetectionResult{
		StatePath: statePath,
		Installs: []domain.GameInstall{{
			ID:      "fixture",
			Variant: domain.GameVariantWOTC,
			Root:    root,
			ModRoots: []domain.ModSource{
				{Kind: domain.ModSourceWorkshop, Root: workshopRoot},
			},
		}},
	}

	if _, err := scanner.Scan(context.Background(), detected); err != nil {
		t.Fatalf("seed scan: %v", err)
	}

	if err := os.RemoveAll(workshopModRoot); err != nil {
		t.Fatalf("remove workshop mod: %v", err)
	}
	if err := os.Remove(manifestPath); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}

	result, err := scanner.Scan(context.Background(), detected)
	if err != nil {
		t.Fatalf("recovery scan: %v", err)
	}
	if len(result.RecoverableMods) != 1 {
		t.Fatalf("expected recoverable mod from state snapshot, got %#v", result.RecoverableMods)
	}
	if result.RecoverableMods[0].Installed {
		t.Fatalf("expected missing manifest to mark item as not installed, got %#v", result.RecoverableMods[0])
	}
	if !hasWarningCode(result.Warnings, "workshop_metadata_unavailable") {
		t.Fatalf("expected workshop metadata warning, got %#v", result.Warnings)
	}
}

func modByID(mods []domain.Mod, id string) domain.Mod {
	for _, mod := range mods {
		if mod.ID == id {
			return mod
		}
	}
	return domain.Mod{}
}

func overrideByBaseClass(overrides []domain.ModRuntimeOverride, baseClass string) domain.ModRuntimeOverride {
	for _, override := range overrides {
		if override.BaseClass == baseClass {
			return override
		}
	}
	return domain.ModRuntimeOverride{}
}

func installedWorkshopManifest(workshopID, title string) string {
	return `"AppWorkshop"
{
	"WorkshopItemsInstalled"
	{
		"` + workshopID + `"
		{
			"size" "123"
		}
	}
	"WorkshopItemDetails"
	{
		"` + workshopID + `"
		{
			"title" "` + title + `"
		}
	}
}`
}

func hasWarningCode(warnings []domain.ScanWarning, code string) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}
