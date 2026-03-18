package mods_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/mods"
)

func TestParserParsesFixture(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "..", "testdata", "fixtures", "mods", "good", "LocalModAlpha.XComMod")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	mod, warnings := (mods.Parser{}).ParseFile(path, data, domain.ModSource{
		Kind: domain.ModSourceLocal,
		Root: filepath.Dir(path),
	})

	if mod.ID != "local.alpha" {
		t.Fatalf("unexpected id %q", mod.ID)
	}
	if mod.DisplayName != "Local Alpha" {
		t.Fatalf("unexpected title %q", mod.DisplayName)
	}
	if len(mod.Dependencies) != 1 || mod.Dependencies[0].ID != "core.shared" {
		t.Fatalf("unexpected dependencies %#v", mod.Dependencies)
	}
	if len(mod.Conflicts) != 1 || mod.Conflicts[0].ID != "ui.breaker" {
		t.Fatalf("unexpected conflicts %#v", mod.Conflicts)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestParserWarnsOnMalformedFixture(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "..", "testdata", "fixtures", "mods", "broken", "BrokenMod.XComMod")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	mod, warnings := (mods.Parser{}).ParseFile(path, data, domain.ModSource{
		Kind: domain.ModSourceLocal,
		Root: filepath.Dir(path),
	})

	if mod.ID != "BrokenMod" {
		t.Fatalf("expected filename fallback id, got %q", mod.ID)
	}
	if len(warnings) == 0 {
		t.Fatal("expected warnings for malformed metadata")
	}
}

func TestParserSupportsLegacyMetadataVariants(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "..", "testdata", "fixtures", "mods", "variants", "LegacyMetadata.XComMod")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	mod, warnings := (mods.Parser{}).ParseFile(path, data, domain.ModSource{
		Kind: domain.ModSourceWorkshop,
		Root: filepath.Dir(path),
	})

	if mod.ID != "legacy.bravo" {
		t.Fatalf("unexpected id %q", mod.ID)
	}
	if mod.WorkshopID != "333333333" {
		t.Fatalf("unexpected workshop id %q", mod.WorkshopID)
	}
	if mod.Version != "2.4" {
		t.Fatalf("unexpected version %q", mod.Version)
	}
	if len(mod.Dependencies) != 3 {
		t.Fatalf("unexpected dependencies %#v", mod.Dependencies)
	}
	if !mod.Dependencies[1].Optional || !mod.Dependencies[2].Optional {
		t.Fatalf("expected optional dependencies, got %#v", mod.Dependencies)
	}
	if len(mod.Tags) != 3 {
		t.Fatalf("unexpected tags %#v", mod.Tags)
	}
	if len(mod.Conflicts) != 1 || mod.Conflicts[0].ID != "ui.breaker" {
		t.Fatalf("unexpected conflicts %#v", mod.Conflicts)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestParserIgnoresNonModSectionsAndInlineComments(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "..", "testdata", "fixtures", "mods", "variants", "SectionedMetadata.XComMod")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	mod, warnings := (mods.Parser{}).ParseFile(path, data, domain.ModSource{
		Kind: domain.ModSourceLocal,
		Root: filepath.Dir(path),
	})

	if mod.ID != "sectioned.charlie" {
		t.Fatalf("unexpected id %q", mod.ID)
	}
	if mod.DisplayName != "Sectioned Charlie" {
		t.Fatalf("unexpected display name %q", mod.DisplayName)
	}
	if len(mod.Dependencies) != 2 {
		t.Fatalf("unexpected dependencies %#v", mod.Dependencies)
	}
	if !mod.Dependencies[1].Optional {
		t.Fatalf("expected optional dependency, got %#v", mod.Dependencies)
	}
	if len(mod.Tags) != 2 {
		t.Fatalf("unexpected tags %#v", mod.Tags)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestParserIgnoresBOMAndRequiresXPackFlag(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "..", "testdata", "fixtures", "mods", "variants", "BOMMetadata.XComMod")
	data := []byte("\uFEFF[mod]\nID=stormrider.class\nTitle=Stormrider\nRequiresXPACK=true\nRequiredMods=core.shared\n")

	mod, warnings := (mods.Parser{}).ParseFile(path, data, domain.ModSource{
		Kind: domain.ModSourceWorkshop,
		Root: filepath.Dir(path),
	})

	if mod.ID != "stormrider.class" {
		t.Fatalf("unexpected id %q", mod.ID)
	}
	if mod.DisplayName != "Stormrider" {
		t.Fatalf("unexpected display name %q", mod.DisplayName)
	}
	if len(mod.Dependencies) != 1 || mod.Dependencies[0].ID != "core.shared" {
		t.Fatalf("unexpected dependencies %#v", mod.Dependencies)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestParserTreatsMultilineDescriptionAsDescriptionBody(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "..", "testdata", "fixtures", "mods", "variants", "NarrativeMetadata.XComMod")
	data := []byte("[mod]\nTitle=GTA- Niko Bellic voicepack\nDescription=Opening line.\n\nThis mod adds the voice of Niko Bellic.\nMod Summary:\nName: Niko Bellic\ntags=voice,accent,gta\n")

	mod, warnings := (mods.Parser{}).ParseFile(path, data, domain.ModSource{
		Kind: domain.ModSourceWorkshop,
		Root: filepath.Dir(path),
	})

	if mod.ID != "NarrativeMetadata" {
		t.Fatalf("expected filename fallback id, got %q", mod.ID)
	}
	if !strings.Contains(mod.Description, "This mod adds the voice of Niko Bellic.") {
		t.Fatalf("expected multiline description, got %q", mod.Description)
	}
	if !strings.Contains(mod.Description, "Name: Niko Bellic") {
		t.Fatalf("expected description body to preserve narrative lines, got %q", mod.Description)
	}
	if len(mod.Tags) != 3 {
		t.Fatalf("unexpected tags %#v", mod.Tags)
	}
	if len(warnings) != 1 || warnings[0].Code != "missing_mod_id" {
		t.Fatalf("expected only missing_mod_id warning, got %#v", warnings)
	}
}
