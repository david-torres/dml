package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/david-torres/dml/internal/app"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
	"github.com/david-torres/dml/internal/profiles"

	tea "github.com/charmbracelet/bubbletea"
)

type testDetector struct {
	result domain.DetectionResult
}

func (d testDetector) Detect(context.Context) (domain.DetectionResult, error) {
	return d.result, nil
}

type testScanner struct {
	result domain.ScanResult
}

func (s testScanner) Scan(context.Context, domain.DetectionResult) (domain.ScanResult, error) {
	return s.result, nil
}

type testPlanner struct{}

func (testPlanner) Plan(_ context.Context, install domain.GameInstall, profile domain.Profile, mods []domain.Mod, _ []domain.WorkshopMod, dryRun bool) (domain.LaunchPlan, error) {
	selectedIDs := selectedModIDs(&profile)
	selected := make([]domain.Mod, 0, len(profile.EnabledModIDs))
	for _, mod := range mods {
		if _, ok := selectedIDs[mod.ID]; !ok {
			continue
		}
		selected = append(selected, mod)
	}
	return domain.LaunchPlan{
		Profile:      profile,
		GameInstall:  install,
		SelectedMods: selected,
		DryRun:       dryRun,
	}, nil
}

type testImporter struct {
	result domain.ActiveModsReadResult
}

func (i testImporter) ReadActiveMods(context.Context, domain.GameInstall) (domain.ActiveModsReadResult, error) {
	return i.result, nil
}

type testConfigWriter struct {
	files     map[string][]domain.ModConfigFile
	disk      map[string]string
	overrides map[string]string
	manifest  int
}

func newTestConfigWriter(files []domain.ModConfigFile, disk map[string]string, overrides map[string]string) *testConfigWriter {
	return &testConfigWriter{
		files:     map[string][]domain.ModConfigFile{"local.alpha": append([]domain.ModConfigFile(nil), files...)},
		disk:      cloneStringMap(disk),
		overrides: cloneStringMap(overrides),
	}
}

func (w *testConfigWriter) Preview(context.Context, domain.GameInstall, domain.Profile, []domain.Mod) ([]domain.ConfigWritePreview, []domain.ScanWarning, error) {
	return nil, nil, nil
}

func (w *testConfigWriter) Apply(context.Context, domain.GameInstall, domain.Profile, []domain.Mod) (domain.ConfigApplyResult, error) {
	return domain.ConfigApplyResult{}, nil
}

func (w *testConfigWriter) Rollback(_ context.Context, manifestPath string) (domain.ConfigRollbackResult, error) {
	return domain.ConfigRollbackResult{ManifestPath: manifestPath}, nil
}

func (w *testConfigWriter) ListModConfigFiles(_ context.Context, mod domain.Mod) ([]domain.ModConfigFile, error) {
	files := append([]domain.ModConfigFile(nil), w.files[mod.ID]...)
	for i := range files {
		if _, ok := w.overrides[configKey(mod.ID, files[i].RelativePath)]; ok {
			files[i].HasOverride = true
		}
	}
	return files, nil
}

func (w *testConfigWriter) ReadModConfig(_ context.Context, mod domain.Mod, relativePath string) (domain.ModConfigReadResult, error) {
	file := w.findFile(mod.ID, relativePath)
	if file.RelativePath == "" {
		return domain.ModConfigReadResult{}, fmt.Errorf("missing config file %s", relativePath)
	}
	return domain.ModConfigReadResult{
		File:            file,
		DiskContent:     w.disk[configKey(mod.ID, relativePath)],
		OverrideContent: w.overrides[configKey(mod.ID, relativePath)],
	}, nil
}

func (w *testConfigWriter) SaveModConfigOverride(_ context.Context, mod domain.Mod, relativePath, content string) (domain.ModConfigWriteResult, error) {
	key := configKey(mod.ID, relativePath)
	w.overrides[key] = content
	file := w.findFile(mod.ID, relativePath)
	file.HasOverride = true
	return domain.ModConfigWriteResult{Action: "save", File: file, ManifestPath: w.nextManifest("save")}, nil
}

func (w *testConfigWriter) ApplyModConfigOverride(_ context.Context, mod domain.Mod, relativePath string) (domain.ModConfigWriteResult, error) {
	key := configKey(mod.ID, relativePath)
	override, ok := w.overrides[key]
	if !ok {
		return domain.ModConfigWriteResult{}, fmt.Errorf("no saved override exists for %s", relativePath)
	}
	w.disk[key] = override
	file := w.findFile(mod.ID, relativePath)
	file.HasOverride = true
	return domain.ModConfigWriteResult{Action: "apply", File: file, ManifestPath: w.nextManifest("apply")}, nil
}

func (w *testConfigWriter) RemoveModConfigOverride(_ context.Context, mod domain.Mod, relativePath string) (domain.ModConfigWriteResult, error) {
	key := configKey(mod.ID, relativePath)
	if _, ok := w.overrides[key]; !ok {
		return domain.ModConfigWriteResult{}, fmt.Errorf("no saved override exists for %s", relativePath)
	}
	delete(w.overrides, key)
	file := w.findFile(mod.ID, relativePath)
	file.HasOverride = false
	return domain.ModConfigWriteResult{Action: "remove", File: file, ManifestPath: w.nextManifest("remove")}, nil
}

func (w *testConfigWriter) findFile(modID, relativePath string) domain.ModConfigFile {
	for _, file := range w.files[modID] {
		if file.RelativePath == relativePath {
			if _, ok := w.overrides[configKey(modID, relativePath)]; ok {
				file.HasOverride = true
			}
			return file
		}
	}
	return domain.ModConfigFile{}
}

func (w *testConfigWriter) nextManifest(prefix string) string {
	w.manifest++
	return fmt.Sprintf("/tmp/%s-%d.json", prefix, w.manifest)
}

func configKey(modID, relativePath string) string {
	return modID + "\x00" + relativePath
}

func cloneStringMap(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

type testTUIFixture struct {
	service *app.Service
	profile domain.Profile
	config  *testConfigWriter
}

func newTestTUIFixture(t *testing.T, mods []domain.Mod, enabled []string, importer app.ActiveModImporter, configWriter *testConfigWriter) testTUIFixture {
	t.Helper()

	if configWriter == nil {
		configWriter = newTestConfigWriter(nil, nil, nil)
	}

	root := t.TempDir()
	install := domain.GameInstall{
		ID:      "linux-wotc",
		Variant: domain.GameVariantWOTC,
		Runtime: domain.RuntimeLinuxNative,
		Root:    root,
	}
	detected := domain.DetectionResult{
		ConfigPath: root,
		StatePath:  root,
		Installs:   []domain.GameInstall{install},
	}
	scan := domain.ScanResult{
		Detected: detected,
		Mods:     mods,
	}
	service := app.NewService(
		testDetector{result: detected},
		testScanner{result: scan},
		profiles.NewFileStore(common.OSFS{}, root),
		configWriter,
		importer,
		testPlanner{},
		nil,
	)
	profile, _, err := service.CreateProfile(context.Background(), domain.Profile{
		Name:          "TUI Edit",
		Game:          domain.GameVariantWOTC,
		EnabledModIDs: enabled,
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	return testTUIFixture{
		service: service,
		profile: profile,
		config:  configWriter,
	}
}

func loadTestModel(t *testing.T, fixture testTUIFixture, focus focusArea) Model {
	t.Helper()

	data, err := fixture.service.Dashboard(context.Background(), fixture.profile.Path)
	if err != nil {
		t.Fatalf("load dashboard: %v", err)
	}

	model := NewModel(context.Background(), fixture.service, data)
	model.focus = focus
	model.ensureWorkspaceForFocus()
	model.syncLayout()
	return drainModelCmd(t, model, model.Init())
}

func moveModelSelection(t *testing.T, model Model, modID string) Model {
	t.Helper()

	model.modCursorID = modID
	model.syncLayout()
	model = drainModelCmd(t, model, model.loadCurrentModConfigCmd())
	current := model.currentFilteredMod()
	if current == nil || current.ID != modID {
		t.Fatalf("expected current mod %q, got %#v", modID, current)
	}
	return model
}

func runModelCmd(t *testing.T, model Model, msg tea.KeyMsg) Model {
	t.Helper()

	next, cmd := model.Update(msg)
	return drainModelCmd(t, next.(Model), cmd)
}

func drainModelCmd(t *testing.T, model Model, cmd tea.Cmd) Model {
	t.Helper()

	queue := []tea.Cmd{}
	if cmd != nil {
		queue = append(queue, cmd)
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		msg := current()
		switch batch := msg.(type) {
		case tea.BatchMsg:
			queue = append(queue, batch...)
			continue
		}
		next, nextCmd := model.Update(msg)
		model = next.(Model)
		if nextCmd != nil {
			queue = append(queue, nextCmd)
		}
	}
	return model
}

func TestSelectedProfileIndexMatchesDashboardSelection(t *testing.T) {
	t.Parallel()

	index := selectedProfileIndex(app.Dashboard{
		Profiles: []domain.Profile{
			{Name: "One", Path: "/profiles/one.json"},
			{Name: "Two", Path: "/profiles/two.json"},
		},
		SelectedProfile: "/profiles/two.json",
	})
	if index != 1 {
		t.Fatalf("expected selected profile index 1, got %d", index)
	}
}

func TestSelectedModIDsBuildsLookupSet(t *testing.T) {
	t.Parallel()

	ids := selectedModIDs(&domain.Profile{
		EnabledModIDs: []string{"local.alpha", "core.shared"},
	})
	if _, ok := ids["local.alpha"]; !ok {
		t.Fatal("expected local.alpha in selected set")
	}
	if _, ok := ids["core.shared"]; !ok {
		t.Fatal("expected core.shared in selected set")
	}
}

func TestFilterModsSupportsQueryAndMode(t *testing.T) {
	t.Parallel()

	data := app.Dashboard{
		Profile: &domain.Profile{EnabledModIDs: []string{"workshop.bravo"}},
		Scan: domain.ScanResult{
			Mods: []domain.Mod{
				{ID: "local.alpha", DisplayName: "Local Alpha", Source: domain.ModSource{Kind: domain.ModSourceLocal}, Tags: []string{"utility"}},
				{ID: "workshop.bravo", DisplayName: "Workshop Bravo", Source: domain.ModSource{Kind: domain.ModSourceWorkshop}, Tags: []string{"soldier"}},
				{ID: "conflict.charlie", DisplayName: "Conflict Charlie", Source: domain.ModSource{Kind: domain.ModSourceLocal}, Conflicts: []domain.ModConflict{{ID: "ui.breaker"}}},
			},
			Warnings: []domain.ScanWarning{{
				Code:     "missing_dependency",
				Severity: domain.WarningSeverityWarning,
				Message:  "selected mod local.alpha requires missing mod core.shared",
				ModID:    "local.alpha",
			}},
		},
	}

	queryMatches := filterMods(data, "bravo", modFilterAll)
	if len(queryMatches) != 1 || queryMatches[0].ID != "workshop.bravo" {
		t.Fatalf("expected query filter to match workshop.bravo, got %#v", queryMatches)
	}

	enabledMatches := filterMods(data, "", modFilterEnabled)
	if len(enabledMatches) != 1 || enabledMatches[0].ID != "workshop.bravo" {
		t.Fatalf("expected enabled filter to match workshop.bravo, got %#v", enabledMatches)
	}

	issueMatches := filterMods(data, "", modFilterIssues)
	if len(issueMatches) != 1 || issueMatches[0].ID != "local.alpha" {
		t.Fatalf("expected issues filter to match local.alpha, got %#v", issueMatches)
	}

	conflictMatches := filterMods(data, "", modFilterConflicts)
	if len(conflictMatches) != 1 || conflictMatches[0].ID != "conflict.charlie" {
		t.Fatalf("expected conflicts filter to match conflict.charlie, got %#v", conflictMatches)
	}
}

func TestModInspectorViewIncludesDependencyConflictAndWarningContext(t *testing.T) {
	t.Parallel()

	mod := domain.Mod{
		ID:          "local.alpha",
		DisplayName: "Local Alpha",
		Description: "A useful local mod.",
		Path:        "/mods/local.alpha",
		Source:      domain.ModSource{Kind: domain.ModSourceLocal},
		Tags:        []string{"utility", "squad"},
		Dependencies: []domain.ModDependency{{
			ID: "core.shared",
		}},
		Conflicts: []domain.ModConflict{{
			ID: "ui.breaker",
		}},
		RuntimeOverrides: []domain.ModRuntimeOverride{{
			BaseClass: "XComShellPresentationLayer",
			Kind:      domain.ModRuntimeOverrideClass,
		}},
	}

	data := app.Dashboard{
		Profile: &domain.Profile{EnabledModIDs: []string{"local.alpha"}},
		Plan: &domain.LaunchPlan{
			SelectedMods: []domain.Mod{mod},
		},
		Scan: domain.ScanResult{
			Mods: []domain.Mod{
				mod,
				{ID: "core.shared", DisplayName: "Core Shared", Path: "/mods/core.shared", Source: domain.ModSource{Kind: domain.ModSourceLocal}},
			},
			Warnings: []domain.ScanWarning{{
				Code:     "missing_dependency",
				Severity: domain.WarningSeverityWarning,
				Message:  "selected mod local.alpha requires missing mod ui.breaker",
				ModID:    "local.alpha",
				Path:     "/mods/local.alpha",
			}},
		},
	}

	rendered := modInspectorView(&mod, data, true, inspectorDetails, nil, nil, nil, "", "")
	for _, needle := range []string{
		"Enabled in profile: yes",
		"Included in plan: yes",
		"Dependencies:",
		"core.shared [present]",
		"Declared conflicts:",
		"ui.breaker",
		"Runtime overrides: 1",
	} {
		if !strings.Contains(rendered, needle) {
			t.Fatalf("expected inspector output to contain %q, got:\n%s", needle, rendered)
		}
	}

	warningsRendered := modInspectorView(&mod, data, true, inspectorWarnings, nil, nil, nil, "", "")
	for _, needle := range []string{
		"Warning context:",
		"[missing_dependency]",
	} {
		if !strings.Contains(warningsRendered, needle) {
			t.Fatalf("expected warning inspector output to contain %q, got:\n%s", needle, warningsRendered)
		}
	}
}

func TestDiagnosticsViewHighlightsDiagnosesAndRecoverableWorkshopHints(t *testing.T) {
	t.Parallel()

	rendered := diagnosticsView(&domain.DoctorResult{
		Healthy: false,
		Diagnoses: []domain.DoctorDiagnosis{{
			Severity: domain.WarningSeverityError,
			Title:    "Community Highlander failed to provide AddEntryStatic at runtime",
			Summary:  "A selected mod expects a Highlander entry point that is unavailable.",
			LikelyMods: []domain.DoctorDiagnosisMod{{
				ID:          "X2WOTCCommunityHighlander",
				DisplayName: "Community Highlander",
				WorkshopID:  "1134256495",
			}},
			AffectedMods: []domain.DoctorDiagnosisMod{{
				ID:          "local.alpha",
				DisplayName: "Local Alpha",
			}},
			Suggestions: []string{"Enable X2WOTCCommunityHighlander in the profile and run doctor again."},
		}},
		BrokenEntries: []domain.DoctorEntry{
			{
				ID:          "recoverable.alpha",
				DisplayName: "Recoverable Alpha",
				Missing:     true,
				Recoverable: true,
				WorkshopID:  "777777777",
				Summary:     "enabled entry is missing from the current scan but matches a recoverable Workshop item",
			},
			{
				ID:      "unknown.bravo",
				Missing: true,
				Summary: "enabled entry is missing from the current scan and has no recoverable Workshop match",
			},
		},
		Warnings: []domain.ScanWarning{{
			Code:    "missing_executable",
			Message: "detected install does not include a resolved executable path",
		}},
	}, "", app.Dashboard{
		Profile: &domain.Profile{Name: "Diag", Game: domain.GameVariantWOTC},
	})

	for _, needle := range []string{
		"Diagnoses:",
		"Community Highlander failed to provide AddEntryStatic at runtime",
		"likely: Community Highlander (X2WOTCCommunityHighlander) [workshop:1134256495]",
		"Recoverable Alpha (recoverable.alpha) [missing, recoverable, workshop:777777777]",
		"unknown.bravo [missing]",
		"General warnings:",
		"[missing_executable] detected install does not include a resolved executable path",
	} {
		if !strings.Contains(rendered, needle) {
			t.Fatalf("expected diagnostics output to contain %q, got:\n%s", needle, rendered)
		}
	}
}

func TestToggleSelectedModEnablesDependencyClosureAndRefreshesPlan(t *testing.T) {
	t.Parallel()

	fixture := newTestTUIFixture(t, []domain.Mod{
		{ID: "core.shared", DisplayName: "Core Shared", Path: "/mods/core.shared", Source: domain.ModSource{Kind: domain.ModSourceLocal}},
		{
			ID:          "local.alpha",
			DisplayName: "Local Alpha",
			Path:        "/mods/local.alpha",
			Source:      domain.ModSource{Kind: domain.ModSourceLocal},
			Dependencies: []domain.ModDependency{{
				ID: "core.shared",
			}},
		},
	}, nil, nil, nil)

	model := moveModelSelection(t, loadTestModel(t, fixture, focusMods), "local.alpha")
	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeySpace})

	if model.data.Profile == nil {
		t.Fatal("expected loaded profile after toggle")
	}
	if !modEnabledInProfile(model.data.Profile, "local.alpha") || !modEnabledInProfile(model.data.Profile, "core.shared") {
		t.Fatalf("expected dependency closure to be enabled, got %#v", model.data.Profile.EnabledModIDs)
	}
	if model.data.Plan == nil || len(model.data.Plan.SelectedMods) != 2 {
		t.Fatalf("expected refreshed plan with two selected mods, got %#v", model.data.Plan)
	}
	if !strings.Contains(model.status, "enabled local.alpha") {
		t.Fatalf("expected status to describe enable action, got %q", model.status)
	}
}

func TestDisableSelectedModRemovesDependentsAndRefreshesPlan(t *testing.T) {
	t.Parallel()

	fixture := newTestTUIFixture(t, []domain.Mod{
		{ID: "X2WOTCCommunityHighlander", DisplayName: "CHL", Path: "/mods/chl", Source: domain.ModSource{Kind: domain.ModSourceLocal}},
		{
			ID:          "XCOM2RPGOverhaul",
			DisplayName: "RPGO",
			Path:        "/mods/rpgo",
			Source:      domain.ModSource{Kind: domain.ModSourceLocal},
			Dependencies: []domain.ModDependency{{
				ID: "X2WOTCCommunityHighlander",
			}},
		},
		{
			ID:          "rpgo.plugin.alpha",
			DisplayName: "RPGO Plugin",
			Path:        "/mods/rpgo-plugin",
			Source:      domain.ModSource{Kind: domain.ModSourceLocal},
			Dependencies: []domain.ModDependency{{
				ID: "XCOM2RPGOverhaul",
			}},
		},
	}, []string{"X2WOTCCommunityHighlander", "XCOM2RPGOverhaul", "rpgo.plugin.alpha"}, nil, nil)

	model := moveModelSelection(t, loadTestModel(t, fixture, focusMods), "XCOM2RPGOverhaul")
	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})

	if model.data.Profile == nil {
		t.Fatal("expected loaded profile after disable")
	}
	if modEnabledInProfile(model.data.Profile, "XCOM2RPGOverhaul") || modEnabledInProfile(model.data.Profile, "rpgo.plugin.alpha") {
		t.Fatalf("expected dependent mods to be removed, got %#v", model.data.Profile.EnabledModIDs)
	}
	if !modEnabledInProfile(model.data.Profile, "X2WOTCCommunityHighlander") {
		t.Fatalf("expected dependency to remain enabled, got %#v", model.data.Profile.EnabledModIDs)
	}
	if model.data.Plan == nil || len(model.data.Plan.SelectedMods) != 1 {
		t.Fatalf("expected refreshed plan with one selected mod, got %#v", model.data.Plan)
	}
	if !strings.Contains(model.status, "disabled XCOM2RPGOverhaul") {
		t.Fatalf("expected status to describe disable action, got %q", model.status)
	}
}

func TestProfilesPanelCanCreateProfileFromPrompt(t *testing.T) {
	t.Parallel()

	fixture := newTestTUIFixture(t, []domain.Mod{{ID: "local.alpha", DisplayName: "Local Alpha", Path: "/mods/local.alpha", Source: domain.ModSource{Kind: domain.ModSourceLocal}}}, nil, nil, nil)
	model := loadTestModel(t, fixture, focusProfiles)

	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	for _, ch := range []rune("Fresh Profile") {
		keyType := tea.KeyRunes
		if ch == ' ' {
			keyType = tea.KeySpace
		}
		model = runModelCmd(t, model, tea.KeyMsg{Type: keyType, Runes: []rune{ch}})
	}
	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyEnter})

	if model.data.Profile == nil || model.data.Profile.Name != "Fresh Profile" {
		t.Fatalf("expected new selected profile, got %#v", model.data.Profile)
	}
	if len(model.data.Profiles) != 2 {
		t.Fatalf("expected two profiles after create, got %#v", model.data.Profiles)
	}
	if !strings.Contains(model.status, "created profile Fresh Profile") {
		t.Fatalf("expected create status, got %q", model.status)
	}
}

func TestProfilesPanelCanDeleteSelectedProfile(t *testing.T) {
	t.Parallel()

	fixture := newTestTUIFixture(t, []domain.Mod{{ID: "local.alpha", DisplayName: "Local Alpha", Path: "/mods/local.alpha", Source: domain.ModSource{Kind: domain.ModSourceLocal}}}, nil, nil, nil)
	_, _, err := fixture.service.CreateProfile(context.Background(), domain.Profile{
		Name: "Delete Me",
		Game: domain.GameVariantWOTC,
	})
	if err != nil {
		t.Fatalf("create extra profile: %v", err)
	}

	model := loadTestModel(t, fixture, focusProfiles)
	model.profileIndex = 0
	for i, profile := range model.data.Profiles {
		if profile.Name == "Delete Me" {
			model.profileIndex = i
		}
	}
	model.syncLayout()

	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if model.deleteConfirmPath == "" {
		t.Fatal("expected delete confirmation to arm")
	}
	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})

	for _, profile := range model.data.Profiles {
		if profile.Name == "Delete Me" {
			t.Fatalf("expected profile to be deleted, got %#v", model.data.Profiles)
		}
	}
	if !strings.Contains(model.status, "deleted profile") {
		t.Fatalf("expected delete status, got %q", model.status)
	}
}

func TestProfilesPanelCanImportActiveModsIntoSelectedProfile(t *testing.T) {
	t.Parallel()

	fixture := newTestTUIFixture(t, []domain.Mod{
		{ID: "live.alpha", DisplayName: "Live Alpha", Path: "/mods/live.alpha", Source: domain.ModSource{Kind: domain.ModSourceLocal}},
		{ID: "live.bravo", DisplayName: "Live Bravo", Path: "/mods/live.bravo", Source: domain.ModSource{Kind: domain.ModSourceLocal}},
	}, []string{"stale.mod"}, testImporter{result: domain.ActiveModsReadResult{
		ModIDs:  []string{"live.alpha", "live.bravo"},
		Sources: []string{"/config/XComModOptions.ini", "/game/DefaultModOptions.ini"},
	}}, nil)

	model := loadTestModel(t, fixture, focusProfiles)
	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})

	if model.data.Profile == nil {
		t.Fatal("expected profile after import refresh")
	}
	if !modEnabledInProfile(model.data.Profile, "live.alpha") || !modEnabledInProfile(model.data.Profile, "live.bravo") {
		t.Fatalf("expected imported active mods, got %#v", model.data.Profile.EnabledModIDs)
	}
	if strings.Contains(strings.Join(model.data.Profile.EnabledModIDs, ","), "stale.mod") {
		t.Fatalf("expected stale mod to be replaced, got %#v", model.data.Profile.EnabledModIDs)
	}
	if !strings.Contains(model.status, "refreshed ActiveMods into") {
		t.Fatalf("expected import status, got %q", model.status)
	}
}

func TestInspectorLoadsModConfigFilesAndOverridePreview(t *testing.T) {
	t.Parallel()

	writer := newTestConfigWriter([]domain.ModConfigFile{
		{
			ModID:        "local.alpha",
			ModName:      "Local Alpha",
			ModPath:      "/mods/local.alpha",
			RelativePath: "Config/XComGame.ini",
			Path:         "/mods/local.alpha/Config/XComGame.ini",
			OverridePath: "/state/mod-overrides/local.alpha/Config/XComGame.ini",
		},
	}, map[string]string{
		configKey("local.alpha", "Config/XComGame.ini"): "disk-body\n",
	}, map[string]string{
		configKey("local.alpha", "Config/XComGame.ini"): "saved-body\n",
	})

	fixture := newTestTUIFixture(t, []domain.Mod{
		{ID: "local.alpha", DisplayName: "Local Alpha", Path: "/mods/local.alpha", Source: domain.ModSource{Kind: domain.ModSourceLocal}},
	}, nil, nil, writer)

	model := moveModelSelection(t, loadTestModel(t, fixture, focusInspector), "local.alpha")
	if len(model.configFiles) != 1 || model.configRead == nil {
		t.Fatalf("expected loaded config state, got files=%#v read=%#v", model.configFiles, model.configRead)
	}

	rendered := modInspectorView(model.currentFilteredMod(), model.data, true, inspectorConfig, model.configFiles, model.currentConfigFile(), model.configRead, model.configErr, model.lastConfigManifest)
	for _, needle := range []string{
		"Mod config files:",
		"Config/XComGame.ini [override saved]",
		"Disk content:",
		"disk-body",
		"Saved override:",
		"saved-body",
	} {
		if !strings.Contains(rendered, needle) {
			t.Fatalf("expected inspector config output to contain %q, got:\n%s", needle, rendered)
		}
	}
}

func TestComputeLayoutSwitchesBetweenWideAndStackedModes(t *testing.T) {
	t.Parallel()

	wide := computeLayout(160, 40)
	if !wide.wide {
		t.Fatalf("expected wide layout for 160x40, got %#v", wide)
	}
	if wide.modListWidth() >= wide.bodyWidth {
		t.Fatalf("expected split mod widths in wide layout, got %#v", wide)
	}

	narrow := computeLayout(90, 32)
	if narrow.wide {
		t.Fatalf("expected stacked layout for 90x32, got %#v", narrow)
	}
	if narrow.modListWidth() != narrow.bodyWidth || narrow.inspectorWidth() != narrow.bodyWidth {
		t.Fatalf("expected stacked panels to use full width, got %#v", narrow)
	}
}

func TestWorkspaceSwitchKeysRetainContextualFocus(t *testing.T) {
	t.Parallel()

	fixture := newTestTUIFixture(t, []domain.Mod{{ID: "local.alpha", DisplayName: "Local Alpha", Path: "/mods/local.alpha", Source: domain.ModSource{Kind: domain.ModSourceLocal}}}, nil, nil, nil)
	model := loadTestModel(t, fixture, focusMods)

	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	if model.workspace != workspaceDiagnostics || model.focus != focusWarnings {
		t.Fatalf("expected diagnostics workspace focus, got workspace=%v focus=%v", model.workspace, model.focus)
	}

	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	if model.workspace != workspaceProfiles || model.focus != focusProfiles {
		t.Fatalf("expected profiles workspace focus, got workspace=%v focus=%v", model.workspace, model.focus)
	}

	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyTab})
	if model.focus != focusPlan {
		t.Fatalf("expected tab to move to plan within profiles workspace, got %v", model.focus)
	}
}

func TestInspectorCanSaveApplyRemoveAndRollbackModOverrides(t *testing.T) {
	t.Parallel()

	writer := newTestConfigWriter([]domain.ModConfigFile{
		{
			ModID:        "local.alpha",
			ModName:      "Local Alpha",
			ModPath:      "/mods/local.alpha",
			RelativePath: "Config/XComGame.ini",
			Path:         "/mods/local.alpha/Config/XComGame.ini",
			OverridePath: "/state/mod-overrides/local.alpha/Config/XComGame.ini",
		},
	}, map[string]string{
		configKey("local.alpha", "Config/XComGame.ini"): "disk-original\n",
	}, nil)

	fixture := newTestTUIFixture(t, []domain.Mod{
		{ID: "local.alpha", DisplayName: "Local Alpha", Path: "/mods/local.alpha", Source: domain.ModSource{Kind: domain.ModSourceLocal}},
	}, nil, nil, writer)

	model := moveModelSelection(t, loadTestModel(t, fixture, focusInspector), "local.alpha")
	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	if !model.currentConfigFile().HasOverride {
		t.Fatalf("expected save to create override, got %#v", model.configFiles)
	}
	if model.lastConfigManifest == "" {
		t.Fatal("expected save manifest")
	}

	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	if got := writer.disk[configKey("local.alpha", "Config/XComGame.ini")]; got != "disk-original\n" {
		t.Fatalf("expected apply to write saved disk snapshot, got %q", got)
	}

	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	if model.currentConfigFile().HasOverride {
		t.Fatalf("expected remove to clear override, got %#v", model.configFiles)
	}

	lastManifest := model.lastConfigManifest
	model = runModelCmd(t, model, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	if !strings.Contains(model.status, lastManifest) {
		t.Fatalf("expected rollback status to mention manifest, got %q", model.status)
	}
}
