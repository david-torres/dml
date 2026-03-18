package launch_test

import (
	"context"
	"strings"
	"testing"

	"github.com/david-torres/dml/internal/compat"
	"github.com/david-torres/dml/internal/configedit"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/launch"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestPlannerBuildsProtonDryRun(t *testing.T) {
	t.Parallel()

	planner := launch.NewPlanner(configedit.NewManager(common.OSFS{}, t.TempDir()), compat.Analyzer{})
	plan, err := planner.Plan(context.Background(), domain.GameInstall{
		Variant:        domain.GameVariantWOTC,
		Runtime:        domain.RuntimeProton,
		Root:           "/games/XCOM 2",
		ExecutablePath: "/games/XCOM 2/XCom2-WarOfTheChosen/Binaries/Win64/XCom2-WarOfTheChosen.exe",
		ConfigRoot:     "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config",
		Proton: &domain.ProtonState{
			CompatDataPath:    "/compatdata/268500",
			PrefixPath:        "/compatdata/268500/pfx",
			ProtonPath:        "/steam/steamapps/common/Proton 9.0/proton",
			ClientInstallPath: "/steam",
		},
	}, domain.Profile{
		Name:          "wotc-proton",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"core.shared"},
	}, []domain.Mod{{ID: "core.shared"}}, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if got := plan.Environment["STEAM_COMPAT_DATA_PATH"]; got != "/compatdata/268500" {
		t.Fatalf("unexpected compatdata env %q", got)
	}
	if got := plan.Environment["STEAM_COMPAT_CLIENT_INSTALL_PATH"]; got != "/steam" {
		t.Fatalf("unexpected steam client env %q", got)
	}
	if got := plan.Environment["STEAM_COMPAT_APP_ID"]; got != "" {
		t.Fatalf("unexpected compat app env %q without steam app id", got)
	}
	if got := plan.WorkingDir; got != "/games/XCOM 2/XCom2-WarOfTheChosen/Binaries/Win64" {
		t.Fatalf("unexpected workdir %q", got)
	}
	if len(plan.Command) != 3 {
		t.Fatalf("unexpected command %#v", plan.Command)
	}
}

func TestPlannerAddsSteamAppEnvironmentForProtonInstall(t *testing.T) {
	t.Parallel()

	planner := launch.NewPlanner(configedit.NewManager(common.OSFS{}, t.TempDir()), compat.Analyzer{})
	plan, err := planner.Plan(context.Background(), domain.GameInstall{
		Variant:        domain.GameVariantWOTC,
		Runtime:        domain.RuntimeProton,
		Root:           "/games/XCOM 2",
		ExecutablePath: "/games/XCOM 2/XCom2-WarOfTheChosen/Binaries/Win64/XCom2.exe",
		ConfigRoot:     "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config",
		SteamAppID:     "268500",
		Proton: &domain.ProtonState{
			CompatDataPath:    "/compatdata/268500",
			PrefixPath:        "/compatdata/268500/pfx",
			ProtonPath:        "/steam/steamapps/common/Proton 9.0/proton",
			ClientInstallPath: "/steam",
		},
	}, domain.Profile{
		Name:          "wotc-proton",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"core.shared"},
	}, []domain.Mod{{ID: "core.shared"}}, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if got := plan.Environment["STEAM_COMPAT_APP_ID"]; got != "268500" {
		t.Fatalf("unexpected compat app env %q", got)
	}
	if got := plan.Environment["SteamAppId"]; got != "268500" {
		t.Fatalf("unexpected SteamAppId env %q", got)
	}
	if got := plan.Environment["SteamGameId"]; got != "268500" {
		t.Fatalf("unexpected SteamGameId env %q", got)
	}
}

func TestPlannerIncludesResolvedDependenciesInConfigPreview(t *testing.T) {
	t.Parallel()

	planner := launch.NewPlanner(configedit.NewManager(common.OSFS{}, t.TempDir()), compat.Analyzer{})
	plan, err := planner.Plan(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       "/games/XCOM 2",
		ConfigRoot: "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Config",
		ModRoots: []domain.ModSource{
			{Kind: domain.ModSourceLocal, Root: "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Mods"},
		},
	}, domain.Profile{
		Name:          "resolved-deps",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	}, []domain.Mod{
		{ID: "core.shared"},
		{
			ID:           "local.alpha",
			Dependencies: []domain.ModDependency{{ID: "core.shared"}},
		},
	}, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if got := len(plan.SelectedMods); got != 2 {
		t.Fatalf("expected 2 selected mods, got %d", got)
	}
	if plan.SelectedMods[0].ID != "core.shared" || plan.SelectedMods[1].ID != "local.alpha" {
		t.Fatalf("unexpected selected mods %#v", plan.SelectedMods)
	}
	if len(plan.ConfigPreview) != 2 {
		t.Fatalf("expected two config previews, got %#v", plan.ConfigPreview)
	}
	modOptions := previewByBaseName(plan.ConfigPreview, "XComModOptions.ini")
	if !strings.Contains(modOptions.Content, "ActiveMods=\"core.shared\"") {
		t.Fatalf("missing resolved dependency in config preview:\n%s", modOptions.Content)
	}
	if !strings.Contains(modOptions.Content, "ActiveMods=\"local.alpha\"") {
		t.Fatalf("missing selected mod in config preview:\n%s", modOptions.Content)
	}
	if strings.Index(modOptions.Content, "ActiveMods=\"core.shared\"") > strings.Index(modOptions.Content, "ActiveMods=\"local.alpha\"") {
		t.Fatalf("expected dependency to be written before dependent mod:\n%s", modOptions.Content)
	}
	engine := previewByBaseName(plan.ConfigPreview, "XComEngine.ini")
	if !strings.Contains(engine.Content, "ModRootDirs=/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Mods/") {
		t.Fatalf("missing engine mod roots in config preview:\n%s", engine.Content)
	}
}

func TestPlannerUsesProfileOrderToBreakDependencyTies(t *testing.T) {
	t.Parallel()

	planner := launch.NewPlanner(configedit.NewManager(common.OSFS{}, t.TempDir()), compat.Analyzer{})
	plan, err := planner.Plan(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       "/games/XCOM 2",
		ConfigRoot: "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Config",
	}, domain.Profile{
		Name:          "stable-order",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha", "core.shared", "base.shared"},
	}, []domain.Mod{
		{ID: "base.shared"},
		{ID: "core.shared"},
		{
			ID: "local.alpha",
			Dependencies: []domain.ModDependency{
				{ID: "base.shared"},
				{ID: "core.shared"},
			},
		},
	}, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if got := len(plan.SelectedMods); got != 3 {
		t.Fatalf("expected 3 selected mods, got %d", got)
	}
	if plan.SelectedMods[0].ID != "core.shared" || plan.SelectedMods[1].ID != "base.shared" || plan.SelectedMods[2].ID != "local.alpha" {
		t.Fatalf("unexpected selected mods %#v", plan.SelectedMods)
	}
	modOptions := previewByBaseName(plan.ConfigPreview, "XComModOptions.ini")
	coreIndex := strings.Index(modOptions.Content, "ActiveMods=\"core.shared\"")
	baseIndex := strings.Index(modOptions.Content, "ActiveMods=\"base.shared\"")
	localIndex := strings.Index(modOptions.Content, "ActiveMods=\"local.alpha\"")
	if coreIndex == -1 || baseIndex == -1 || localIndex == -1 {
		t.Fatalf("missing expected mod entries:\n%s", modOptions.Content)
	}
	if !(coreIndex < baseIndex && baseIndex < localIndex) {
		t.Fatalf("expected explicit dependency sibling order to be preserved:\n%s", modOptions.Content)
	}
}

func TestPlannerSurfacesKnownMissingWorkshopDependencies(t *testing.T) {
	t.Parallel()

	planner := launch.NewPlanner(configedit.NewManager(common.OSFS{}, t.TempDir()), compat.Analyzer{})
	plan, err := planner.Plan(context.Background(), domain.GameInstall{
		Variant:    domain.GameVariantWOTC,
		Runtime:    domain.RuntimeLinuxNative,
		Root:       "/games/XCOM 2",
		ConfigRoot: "/games/XCOM 2/XCom2-WarOfTheChosen/XComGame/Config",
	}, domain.Profile{
		Name:          "workshop-missing",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: []string{"local.alpha"},
	}, []domain.Mod{
		{
			ID:           "local.alpha",
			Dependencies: []domain.ModDependency{{ID: "111111111"}},
		},
	}, []domain.WorkshopMod{{
		WorkshopID: "111111111",
		Title:      "Workshop Core",
	}}, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if got := plan.MissingMods; len(got) != 1 || got[0] != "111111111" {
		t.Fatalf("unexpected missing mods %#v", got)
	}
	if len(plan.MissingDetails) != 1 {
		t.Fatalf("expected one missing detail, got %#v", plan.MissingDetails)
	}
	if !plan.MissingDetails[0].Known || !plan.MissingDetails[0].Recoverable {
		t.Fatalf("expected recoverable workshop detail, got %#v", plan.MissingDetails[0])
	}
	if len(plan.Warnings) == 0 || plan.Warnings[0].Code != "missing_workshop_dependency" {
		t.Fatalf("expected missing_workshop_dependency warning, got %#v", plan.Warnings)
	}
}

func TestPlannerResolvesLaunchArgumentsIntoCommand(t *testing.T) {
	t.Parallel()

	planner := launch.NewPlanner(configedit.NewManager(common.OSFS{}, t.TempDir()), compat.Analyzer{})
	plan, err := planner.Plan(context.Background(), domain.GameInstall{
		Variant:        domain.GameVariantWOTC,
		Runtime:        domain.RuntimeProton,
		Root:           "/games/XCOM 2",
		ExecutablePath: "/games/XCOM 2/Binaries/Win64/XCom2.exe",
		ConfigRoot:     "/compatdata/268500/pfx/drive_c/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config",
		Proton: &domain.ProtonState{
			CompatDataPath:    "/compatdata/268500",
			PrefixPath:        "/compatdata/268500/pfx",
			ProtonPath:        "/steam/steamapps/common/Proton 9.0/proton",
			ClientInstallPath: "/steam",
		},
	}, domain.Profile{
		Name:            "argged",
		Game:            domain.GameVariantWOTC,
		EnabledModIDs:   []string{"core.shared"},
		LaunchPresets:   []string{"review", "allow-console"},
		LaunchArguments: []string{"-language=int", "-review"},
	}, []domain.Mod{{ID: "core.shared"}}, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if got := plan.Arguments; len(got) != 3 || got[0] != "-review" || got[1] != "-allowConsole" || got[2] != "-language=int" {
		t.Fatalf("unexpected resolved arguments %#v", got)
	}
	if got := plan.Command; len(got) != 6 || got[3] != "-review" || got[4] != "-allowConsole" || got[5] != "-language=int" {
		t.Fatalf("unexpected command %#v", got)
	}
}

func TestPlannerWarnsForUnknownLaunchPreset(t *testing.T) {
	t.Parallel()

	planner := launch.NewPlanner(configedit.NewManager(common.OSFS{}, t.TempDir()), compat.Analyzer{})
	plan, err := planner.Plan(context.Background(), domain.GameInstall{
		Variant:        domain.GameVariantXCOM2,
		Runtime:        domain.RuntimeLinuxNative,
		Root:           "/games/XCOM 2",
		ExecutablePath: "/games/XCOM2",
		ConfigRoot:     "/games/XCOM 2/XComGame/Config",
	}, domain.Profile{
		Name:          "bad-preset",
		Game:          domain.GameVariantXCOM2,
		EnabledModIDs: []string{"core.shared"},
		LaunchPresets: []string{"unknown"},
	}, []domain.Mod{{ID: "core.shared"}}, nil, true)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if len(plan.Warnings) == 0 || plan.Warnings[0].Code != "unknown_launch_preset" {
		t.Fatalf("expected unknown_launch_preset warning, got %#v", plan.Warnings)
	}
}

func previewByBaseName(previews []domain.ConfigWritePreview, base string) domain.ConfigWritePreview {
	for _, preview := range previews {
		if strings.HasSuffix(preview.Path, "/"+base) || preview.Path == base {
			return preview
		}
	}
	return domain.ConfigWritePreview{}
}
