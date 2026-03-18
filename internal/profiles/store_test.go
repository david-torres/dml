package profiles_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
	"github.com/david-torres/dml/internal/profiles"
)

func TestFileStoreLoadAndValidateFixture(t *testing.T) {
	t.Parallel()

	store := profiles.NewFileStore(common.OSFS{}, filepath.Join("..", "..", "testdata", "fixtures", "profiles"))
	profile, err := store.Load(context.Background(), filepath.Join("..", "..", "testdata", "fixtures", "profiles", "valid_profile.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	warnings := store.Validate(context.Background(), profile)
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestFileStoreValidateDuplicateMods(t *testing.T) {
	t.Parallel()

	store := profiles.NewFileStore(common.OSFS{}, filepath.Join("..", "..", "testdata", "fixtures", "profiles"))
	profile, err := store.Load(context.Background(), filepath.Join("..", "..", "testdata", "fixtures", "profiles", "duplicate_mods.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	warnings := store.Validate(context.Background(), profile)
	if len(warnings) == 0 {
		t.Fatal("expected duplicate-mod warning")
	}
}

func TestFileStoreValidateInvalidRuntime(t *testing.T) {
	t.Parallel()

	store := profiles.NewFileStore(common.OSFS{}, filepath.Join("..", "..", "testdata", "fixtures", "profiles"))
	profile, err := store.Load(context.Background(), filepath.Join("..", "..", "testdata", "fixtures", "profiles", "invalid_runtime.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	warnings := store.Validate(context.Background(), profile)
	if len(warnings) == 0 {
		t.Fatal("expected invalid-runtime warning")
	}
}

func TestFileStoreCreateAndDeleteProfile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := profiles.NewFileStore(common.OSFS{}, root)
	created, err := store.Create(context.Background(), domain.Profile{
		Name:             "Phase 2 Test",
		Game:             domain.GameVariantWOTC,
		PreferredRuntime: domain.RuntimeProton,
		EnabledModIDs:    []string{"local.alpha"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	expectedPath := filepath.Join(root, "phase-2-test.json")
	if created.Path != expectedPath {
		t.Fatalf("unexpected create path %q", created.Path)
	}
	if _, err := os.Stat(expectedPath); err != nil {
		t.Fatalf("expected written profile file: %v", err)
	}

	if err := store.Delete(context.Background(), expectedPath); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(expectedPath); !os.IsNotExist(err) {
		t.Fatalf("expected profile file to be removed, got %v", err)
	}
}

func TestFileStoreCreateRejectsExistingProfile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := profiles.NewFileStore(common.OSFS{}, root)
	profile := domain.Profile{
		Name:          "Existing",
		Game:          domain.GameVariantXCOM2,
		EnabledModIDs: []string{"local.alpha"},
	}
	if _, err := store.Create(context.Background(), profile); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if _, err := store.Create(context.Background(), profile); err == nil {
		t.Fatal("expected duplicate create to fail")
	}
}

func TestFileStorePersistsLaunchArgumentsAndPresets(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := profiles.NewFileStore(common.OSFS{}, root)
	created, err := store.Create(context.Background(), domain.Profile{
		Name:            "Launch Args",
		Game:            domain.GameVariantWOTC,
		EnabledModIDs:   []string{"local.alpha"},
		LaunchArguments: []string{"-language=int", "-review"},
		LaunchPresets:   []string{"allow-console", "regenerate-inis"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	loaded, err := store.Load(context.Background(), created.Path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.LaunchArguments) != 2 || loaded.LaunchArguments[0] != "-language=int" || loaded.LaunchArguments[1] != "-review" {
		t.Fatalf("unexpected launch arguments %#v", loaded.LaunchArguments)
	}
	if len(loaded.LaunchPresets) != 2 || loaded.LaunchPresets[0] != "allow-console" || loaded.LaunchPresets[1] != "regenerate-inis" {
		t.Fatalf("unexpected launch presets %#v", loaded.LaunchPresets)
	}
}

func TestFileStorePersistsDisabledModIDs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := profiles.NewFileStore(common.OSFS{}, root)
	created, err := store.Create(context.Background(), domain.Profile{
		Name:           "Overrides",
		Game:           domain.GameVariantWOTC,
		EnabledModIDs:  []string{"local.alpha"},
		DisabledModIDs: []string{"core.shared"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	loaded, err := store.Load(context.Background(), created.Path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DisabledModIDs) != 1 || loaded.DisabledModIDs[0] != "core.shared" {
		t.Fatalf("unexpected disabled mod ids %#v", loaded.DisabledModIDs)
	}
}

func TestFileStoreValidateRejectsUnknownLaunchPreset(t *testing.T) {
	t.Parallel()

	store := profiles.NewFileStore(common.OSFS{}, t.TempDir())
	warnings := store.Validate(context.Background(), domain.Profile{
		Name:            "Bad Preset",
		Game:            domain.GameVariantWOTC,
		EnabledModIDs:   []string{"local.alpha"},
		LaunchPresets:   []string{"unknown-preset"},
		LaunchArguments: []string{"-review"},
	})
	if len(warnings) == 0 {
		t.Fatal("expected unknown launch preset warning")
	}
}

func TestFileStoreValidateWarnsWhenEnabledAndDisabledOverlap(t *testing.T) {
	t.Parallel()

	store := profiles.NewFileStore(common.OSFS{}, t.TempDir())
	warnings := store.Validate(context.Background(), domain.Profile{
		Name:           "Overlap",
		Game:           domain.GameVariantWOTC,
		EnabledModIDs:  []string{"local.alpha"},
		DisabledModIDs: []string{"local.alpha"},
	})
	if len(warnings) == 0 {
		t.Fatal("expected overlap warning")
	}
	found := false
	for _, warning := range warnings {
		if warning.Code == "profile_mod_override_conflict" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected profile_mod_override_conflict warning, got %#v", warnings)
	}
}
