package compat_test

import (
	"testing"

	"github.com/david-torres/dml/internal/compat"
	"github.com/david-torres/dml/internal/domain"
)

func TestAnalyzerResolveIncludesRequiredDependenciesInOrder(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "phase1",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	}
	inventory := []domain.Mod{
		{ID: "base.shared"},
		{
			ID:           "core.shared",
			Dependencies: []domain.ModDependency{{ID: "base.shared"}},
		},
		{
			ID:           "local.alpha",
			Dependencies: []domain.ModDependency{{ID: "core.shared"}},
		},
	}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if got := modIDs(selected); !equalStrings(got, []string{"base.shared", "core.shared", "local.alpha"}) {
		t.Fatalf("unexpected selected mods %#v", got)
	}
	if len(missing) != 0 {
		t.Fatalf("expected no missing mods, got %#v", missing)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestAnalyzerResolveWarnsForMissingDependenciesAndConflicts(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "phase1",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha", "ui.breaker"},
	}
	inventory := []domain.Mod{
		{
			ID: "local.alpha",
			Dependencies: []domain.ModDependency{
				{ID: "core.shared"},
				{ID: "optional.cosmetic", Optional: true},
			},
			Conflicts: []domain.ModConflict{{ID: "ui.breaker"}},
		},
		{
			ID:           "core.shared",
			Dependencies: []domain.ModDependency{{ID: "missing.base"}},
		},
		{ID: "ui.breaker"},
	}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if got := modIDs(selected); !equalStrings(got, []string{"core.shared", "local.alpha", "ui.breaker"}) {
		t.Fatalf("unexpected selected mods %#v", got)
	}
	if got := missingIDs(missing); !equalStrings(got, []string{"missing.base"}) {
		t.Fatalf("unexpected missing mods %#v", missing)
	}
	if len(warnings) != 2 {
		t.Fatalf("expected 2 warnings, got %#v", warnings)
	}
	if warnings[0].Code != "missing_dependency" {
		t.Fatalf("expected missing_dependency warning first, got %#v", warnings)
	}
	if warnings[1].Code != "declared_conflict" {
		t.Fatalf("expected declared_conflict warning second, got %#v", warnings)
	}
}

func TestAnalyzerResolveMatchesDependenciesByPublishedFileID(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "mixed-sources",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	}
	inventory := []domain.Mod{
		{
			ID:         "nexus.core",
			WorkshopID: "111111111",
			Source:     domain.ModSource{Kind: domain.ModSourceLocal},
		},
		{
			ID:           "local.alpha",
			Source:       domain.ModSource{Kind: domain.ModSourceWorkshop},
			Dependencies: []domain.ModDependency{{ID: "111111111"}},
		},
	}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if got := modIDs(selected); !equalStrings(got, []string{"nexus.core", "local.alpha"}) {
		t.Fatalf("unexpected selected mods %#v", got)
	}
	if len(missing) != 0 {
		t.Fatalf("expected no missing mods, got %#v", missing)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestAnalyzerResolvePrefersExplicitCandidateForPublishedFileIDDependency(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "mixed-sources",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha", "nexus.core"},
	}
	inventory := []domain.Mod{
		{
			ID:         "workshop.core",
			WorkshopID: "111111111",
			Source:     domain.ModSource{Kind: domain.ModSourceWorkshop},
		},
		{
			ID:         "nexus.core",
			WorkshopID: "111111111",
			Source:     domain.ModSource{Kind: domain.ModSourceLocal},
		},
		{
			ID:           "local.alpha",
			Dependencies: []domain.ModDependency{{ID: "111111111"}},
		},
	}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if got := modIDs(selected); !equalStrings(got, []string{"nexus.core", "local.alpha"}) {
		t.Fatalf("unexpected selected mods %#v", got)
	}
	if len(missing) != 0 {
		t.Fatalf("expected no missing mods, got %#v", missing)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestAnalyzerResolvePreservesExplicitOrderAcrossSiblingDependencies(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "ordered-siblings",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha", "core.shared", "base.shared"},
	}
	inventory := []domain.Mod{
		{ID: "base.shared"},
		{ID: "core.shared"},
		{
			ID: "local.alpha",
			Dependencies: []domain.ModDependency{
				{ID: "base.shared"},
				{ID: "core.shared"},
			},
		},
	}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if got := modIDs(selected); !equalStrings(got, []string{"core.shared", "base.shared", "local.alpha"}) {
		t.Fatalf("unexpected selected mods %#v", got)
	}
	if len(missing) != 0 {
		t.Fatalf("expected no missing mods, got %#v", missing)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
}

func TestAnalyzerResolveMarksKnownMissingWorkshopDependencies(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "workshop-missing",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	}
	inventory := []domain.Mod{
		{
			ID:           "local.alpha",
			WorkshopID:   "999999999",
			Dependencies: []domain.ModDependency{{ID: "111111111"}},
		},
	}
	catalog := []domain.WorkshopMod{
		{
			WorkshopID:   "111111111",
			Title:        "Workshop Core",
			Dependencies: []string{"222222222"},
		},
		{
			WorkshopID: "222222222",
			Title:      "Shared Library",
		},
	}

	_, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, catalog)
	if got := missingIDs(missing); !equalStrings(got, []string{"111111111", "222222222"}) {
		t.Fatalf("unexpected missing mods %#v", missing)
	}
	if !missing[0].Known || !missing[0].Recoverable || missing[0].WorkshopID != "111111111" {
		t.Fatalf("expected recoverable workshop metadata, got %#v", missing[0])
	}
	if len(warnings) != 1 || warnings[0].Code != "missing_workshop_dependency" {
		t.Fatalf("expected missing_workshop_dependency warning, got %#v", warnings)
	}
}

func TestAnalyzerResolveMarksMissingEnabledWorkshopModFromKnownCatalog(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "recoverable-workshop",
		Path:          "/profiles/recoverable.json",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"recoverable.alpha"},
	}
	catalog := []domain.WorkshopMod{
		{
			WorkshopID:   "777777777",
			Title:        "Recoverable Alpha",
			Installed:    true,
			Dependencies: []string{"111111111"},
			KnownMods: []domain.KnownWorkshopMod{{
				ID:          "recoverable.alpha",
				DisplayName: "Recoverable Alpha",
			}},
		},
		{
			WorkshopID: "111111111",
			Title:      "Workshop Core",
		},
	}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, nil, catalog)
	if len(selected) != 0 {
		t.Fatalf("expected no selected mods, got %#v", selected)
	}
	if got := missingIDs(missing); !equalStrings(got, []string{"recoverable.alpha", "111111111"}) {
		t.Fatalf("unexpected missing mods %#v", missing)
	}
	if !missing[0].Known || missing[0].WorkshopID != "777777777" || !missing[0].Recoverable {
		t.Fatalf("expected recoverable workshop match, got %#v", missing[0])
	}
	if len(warnings) != 1 || warnings[0].Code != "missing_enabled_workshop_mod" {
		t.Fatalf("expected missing_enabled_workshop_mod warning, got %#v", warnings)
	}
}

func TestAnalyzerResolveBlocksDependenciesDisabledByProfileOverride(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:           "blocked-dependency",
		Game:           domain.GameVariantWOTC,
		EnabledModIDs:  []string{"local.alpha"},
		DisabledModIDs: []string{"core.shared"},
	}
	inventory := []domain.Mod{
		{ID: "core.shared"},
		{
			ID:           "local.alpha",
			Dependencies: []domain.ModDependency{{ID: "core.shared"}},
		},
	}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if got := modIDs(selected); !equalStrings(got, []string{"local.alpha"}) {
		t.Fatalf("unexpected selected mods %#v", got)
	}
	if got := missingIDs(missing); !equalStrings(got, []string{"core.shared"}) {
		t.Fatalf("unexpected missing mods %#v", missing)
	}
	if len(warnings) != 1 || warnings[0].Code != "dependency_blocked_by_profile_override" {
		t.Fatalf("expected dependency_blocked_by_profile_override warning, got %#v", warnings)
	}
}

func TestAnalyzerResolveSkipsEnabledModsBlockedByProfileOverride(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:           "blocked-explicit",
		Path:           "/profiles/blocked.json",
		Game:           domain.GameVariantWOTC,
		EnabledModIDs:  []string{"core.shared"},
		DisabledModIDs: []string{"core.shared"},
	}
	inventory := []domain.Mod{{ID: "core.shared"}}

	selected, missing, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if len(selected) != 0 {
		t.Fatalf("expected no selected mods, got %#v", selected)
	}
	if len(missing) != 0 {
		t.Fatalf("expected no missing mods, got %#v", missing)
	}
	if len(warnings) != 1 || warnings[0].Code != "profile_mod_disabled_override" {
		t.Fatalf("expected profile_mod_disabled_override warning, got %#v", warnings)
	}
}

func TestAnalyzerResolveWarnsForRuntimeOverrideConflicts(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "override-conflicts",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"listener.alpha", "override.beta"},
	}
	inventory := []domain.Mod{
		{
			ID: "listener.alpha",
			RuntimeOverrides: []domain.ModRuntimeOverride{{
				BaseClass:   "UIShell",
				ModClass:    "AlphaListener",
				Kind:        domain.ModRuntimeOverrideUIScreenListener,
				Declaration: "ScreenClass = UIShell",
				SourceFile:  "/mods/listener.alpha/Src/AlphaListener.uc",
			}},
		},
		{
			ID: "override.beta",
			RuntimeOverrides: []domain.ModRuntimeOverride{{
				BaseClass:   "UIShell",
				ModClass:    "BetaOverride",
				Kind:        domain.ModRuntimeOverrideClass,
				Declaration: "+ModClassOverrides=(BaseGameClass=\"UIShell\",ModClass=\"BetaOverride\")",
				SourceFile:  "/mods/override.beta/Config/XComEngine.ini",
			}},
		},
	}

	_, _, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if len(warnings) != 1 {
		t.Fatalf("expected one warning, got %#v", warnings)
	}
	if warnings[0].Code != "runtime_override_conflict" {
		t.Fatalf("expected runtime_override_conflict warning, got %#v", warnings)
	}
	if warnings[0].Path != "/mods/listener.alpha/Src/AlphaListener.uc" {
		t.Fatalf("expected warning path to point at first override, got %#v", warnings[0])
	}
}

func TestAnalyzerResolveSuppressesListenerOnlyOverlap(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "listener-only",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"listener.alpha", "listener.beta"},
	}
	inventory := []domain.Mod{
		{
			ID: "listener.alpha",
			RuntimeOverrides: []domain.ModRuntimeOverride{{
				BaseClass:   "UIShell",
				ModClass:    "AlphaListener",
				Kind:        domain.ModRuntimeOverrideUIScreenListener,
				Declaration: "ScreenClass = UIShell",
			}},
		},
		{
			ID: "listener.beta",
			RuntimeOverrides: []domain.ModRuntimeOverride{{
				BaseClass:   "UIShell",
				ModClass:    "BetaListener",
				Kind:        domain.ModRuntimeOverrideUIScreenListener,
				Declaration: "ScreenClass = UIShell",
			}},
		},
	}

	_, _, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if len(warnings) != 0 {
		t.Fatalf("expected listener-only overlap to be ignored, got %#v", warnings)
	}
}

func TestAnalyzerResolveSuppressesIdenticalRuntimeOverrideDeclarations(t *testing.T) {
	t.Parallel()

	profile := domain.Profile{
		Name:          "identical-override",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"override.alpha", "override.beta"},
	}
	inventory := []domain.Mod{
		{
			ID: "override.alpha",
			RuntimeOverrides: []domain.ModRuntimeOverride{{
				BaseClass:   "X2DownloadableContentInfo",
				ModClass:    "SharedOverride",
				Kind:        domain.ModRuntimeOverrideClass,
				Declaration: "+ModClassOverrides=(BaseGameClass=\"X2DownloadableContentInfo\",ModClass=\"SharedOverride\")",
			}},
		},
		{
			ID: "override.beta",
			RuntimeOverrides: []domain.ModRuntimeOverride{{
				BaseClass:   "X2DownloadableContentInfo",
				ModClass:    "SharedOverride",
				Kind:        domain.ModRuntimeOverrideClass,
				Declaration: "+ModClassOverrides=(BaseGameClass=\"X2DownloadableContentInfo\",ModClass=\"SharedOverride\")",
			}},
		},
	}

	_, _, warnings := (compat.Analyzer{}).Resolve(profile, inventory, nil)
	if len(warnings) != 0 {
		t.Fatalf("expected identical declarations to be ignored, got %#v", warnings)
	}
}

func modIDs(mods []domain.Mod) []string {
	ids := make([]string, 0, len(mods))
	for _, mod := range mods {
		ids = append(ids, mod.ID)
	}
	return ids
}

func missingIDs(mods []domain.MissingMod) []string {
	ids := make([]string, 0, len(mods))
	for _, mod := range mods {
		ids = append(ids, mod.ID)
	}
	return ids
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
