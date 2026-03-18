package main

import (
	"strings"
	"testing"

	"github.com/david-torres/dml/internal/domain"
)

func TestFormatInstallSummaryGroupsTargetsByPhysicalRoot(t *testing.T) {
	t.Parallel()

	installs := []domain.GameInstall{
		{Root: "/games/XCOM 2", Variant: domain.GameVariantWOTC, Runtime: domain.RuntimeLinuxNative},
		{Root: "/games/XCOM 2", Variant: domain.GameVariantWOTC, Runtime: domain.RuntimeProton},
		{Root: "/other/XCOM 2", Variant: domain.GameVariantXCOM2, Runtime: domain.RuntimeLinuxNative},
	}

	if got := formatInstallSummary(installs); got != "2 physical, 3 launch targets" {
		t.Fatalf("unexpected summary %q", got)
	}
}

func TestRenderDetectGroupsTargetsUnderSingleInstall(t *testing.T) {
	t.Parallel()

	result := domain.DetectionResult{
		ConfigPath: "/config",
		StatePath:  "/state",
		CachePath:  "/cache",
		Installs: []domain.GameInstall{
			{
				Root:           "/games/XCOM 2",
				Variant:        domain.GameVariantWOTC,
				Runtime:        domain.RuntimeProton,
				ExecutablePath: "/games/XCOM 2/XCom2-WarOfTheChosen/Binaries/Win64/XCom2.exe",
				ConfigRoot:     "/compat/wotc/Config",
				ModRoots: []domain.ModSource{
					{Kind: domain.ModSourceWorkshop, Root: "/workshop"},
				},
				Proton: &domain.ProtonState{
					PrefixPath: "/compat/pfx",
					ProtonPath: "/steam/Proton/proton",
				},
			},
			{
				Root:           "/games/XCOM 2",
				Variant:        domain.GameVariantXCOM2,
				Runtime:        domain.RuntimeLinuxNative,
				ExecutablePath: "/games/XCOM 2/Binaries/Linux/XCOM2",
				ConfigRoot:     "/games/XCOM 2/XComGame/Config",
				ModRoots: []domain.ModSource{
					{Kind: domain.ModSourceLocal, Root: "/games/XCOM 2/XComGame/Mods"},
					{Kind: domain.ModSourceWorkshop, Root: "/workshop"},
				},
			},
		},
	}

	rendered := renderDetect(result)

	if strings.Count(rendered, "Install 1\t/games/XCOM 2") != 1 {
		t.Fatalf("expected one grouped install, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Detected installs: 1 physical, 2 launch targets") {
		t.Fatalf("expected grouped summary, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "  - xcom2\tlinux-native") {
		t.Fatalf("expected xcom2 target, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "  - wotc\tproton") {
		t.Fatalf("expected wotc proton target, got:\n%s", rendered)
	}
	if strings.Count(rendered, "  - workshop\t/workshop") != 1 {
		t.Fatalf("expected deduped workshop mod root, got:\n%s", rendered)
	}
}

func TestRenderDoctorIncludesBrokenEntriesAndWarnings(t *testing.T) {
	t.Parallel()

	rendered := renderDoctor(domain.DoctorResult{
		Profile: domain.Profile{
			Name: "Doctor",
			Game: domain.GameVariantWOTC,
		},
		GameInstall: domain.GameInstall{
			Runtime: domain.RuntimeProton,
		},
		EnabledMods: 2,
		ScannedMods: 1,
		Healthy:     false,
		Command:     []string{"/games/XCOM2.exe", "-review"},
		Environment: map[string]string{
			"STEAM_COMPAT_DATA_PATH": "/compatdata/268500",
		},
		WorkingDir: "/games",
		Diagnoses: []domain.DoctorDiagnosis{{
			Code:     "community_highlander_runtime_mismatch",
			Severity: domain.WarningSeverityError,
			Title:    "Community Highlander failed to provide AddEntryStatic at runtime",
			Summary:  "The likely fault is the Highlander install or load order rather than the consumer mods.",
			LikelyMods: []domain.DoctorDiagnosisMod{{
				ID:          "X2WOTCCommunityHighlander",
				DisplayName: "X2WOTC Community Highlander",
				WorkshopID:  "1134256495",
			}},
			AffectedMods: []domain.DoctorDiagnosisMod{{
				ID:          "XCOM2RPGOverhaul",
				DisplayName: "RPG Overhaul",
			}},
			Evidence: []string{
				"Failed to find function AddEntryStatic in X2LootTableManager",
			},
			Suggestions: []string{
				"Reinstall or verify X2WOTCCommunityHighlander.",
			},
		}},
		Checks: []domain.DoctorCheck{{
			Name:     "executable",
			Severity: domain.WarningSeverityInfo,
			Message:  "game executable exists",
			Path:     "/games/XCOM2.exe",
		}},
		Logs: []domain.DoctorLog{{
			Kind:       "crash-log",
			Path:       "/logs/crash.log",
			Highlights: []string{"Critical: appError called: Assertion failed"},
		}},
		BrokenEntries: []domain.DoctorEntry{
			{
				ID:          "recoverable.alpha",
				DisplayName: "Recoverable Alpha",
				Summary:     "enabled entry is missing from the current scan but matches a recoverable Workshop item",
				WorkshopID:  "777777777",
				Enabled:     true,
				Missing:     true,
				Recoverable: true,
				Warnings: []domain.ScanWarning{{
					Code:    "missing_enabled_workshop_mod",
					Message: "enabled profile mod \"recoverable.alpha\" was not found in scan inventory",
				}},
			},
		},
		Warnings: []domain.ScanWarning{{
			Code:    "missing_executable",
			Message: "detected install does not include a resolved executable path",
		}},
	})

	if !strings.Contains(rendered, "Status: issues found") {
		t.Fatalf("expected issue status, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Diagnoses:\n- [error] Community Highlander failed to provide AddEntryStatic at runtime") {
		t.Fatalf("expected diagnoses block, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "likely culprit: X2WOTC Community Highlander (X2WOTCCommunityHighlander) [workshop:1134256495]") {
		t.Fatalf("expected likely culprit detail, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "affected mods: RPG Overhaul (XCOM2RPGOverhaul)") {
		t.Fatalf("expected affected mods detail, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Recoverable Alpha (recoverable.alpha) [enabled, missing, recoverable, workshop:777777777]") {
		t.Fatalf("expected rendered broken entry, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "[missing_enabled_workshop_mod] enabled profile mod") {
		t.Fatalf("expected rendered entry warning, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Launch debug:\n- working dir: /games\n- command: /games/XCOM2.exe -review\n- env STEAM_COMPAT_DATA_PATH=/compatdata/268500") {
		t.Fatalf("expected launch debug block, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Checks:\n- [info] executable: game executable exists (/games/XCOM2.exe)") {
		t.Fatalf("expected checks block, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Recent logs:\n- crash-log: /logs/crash.log\n  Critical: appError called: Assertion failed") {
		t.Fatalf("expected logs block, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Warnings:\n- [missing_executable] detected install does not include a resolved executable path") {
		t.Fatalf("expected rendered general warnings, got:\n%s", rendered)
	}
}

func TestRenderUsageIncludesTopLevelCommands(t *testing.T) {
	t.Parallel()

	rendered := renderUsage()

	for _, expected := range []string{
		"Usage: dml <command> [flags]",
		"help",
		"version",
		"detect",
		"scan [--json]",
		"profiles <subcommand>",
		"modconfig <subcommand>",
		"doctor --profile <path>",
		"launch --profile <path>",
		"steam <subcommand>",
	} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("expected usage output to contain %q, got:\n%s", expected, rendered)
		}
	}
}

func TestRenderVersionIncludesBuildMetadata(t *testing.T) {
	t.Parallel()

	rendered := renderVersion(versionInfo{
		Version:    "v0.4.0",
		Commit:     "abc123def456",
		BuildDate:  "2026-03-17T18:00:00Z",
		GoVersion:  "go1.22.2",
		ModulePath: "example.com/dml",
	})

	for _, expected := range []string{
		"Version: v0.4.0",
		"Commit: abc123def456",
		"Build date: 2026-03-17T18:00:00Z",
		"Go: go1.22.2",
		"Module: example.com/dml",
	} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("expected version output to contain %q, got:\n%s", expected, rendered)
		}
	}
}
