package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/mods"
	"github.com/david-torres/dml/internal/platform/common"
)

type Service struct {
	detector      PathDetector
	scanner       ModScanner
	profiles      ProfileStore
	configWriter  ConfigWriter
	activeMods    ActiveModImporter
	launchPlanner LaunchPlanner
	launchExec    LaunchExecutor
	workshopDeps  WorkshopDependencyResolver
	fs            common.FS
}

type ImportActiveModsRequest struct {
	ProfilePath      string
	Name             string
	Game             domain.GameVariant
	GameSet          bool
	PreferredRuntime domain.RuntimeKind
	RuntimeSet       bool
	Description      string
	OutputPath       string
}

func NewService(detector PathDetector, scanner ModScanner, profiles ProfileStore, configWriter ConfigWriter, activeMods ActiveModImporter, launchPlanner LaunchPlanner, launchExec LaunchExecutor) *Service {
	return &Service{
		detector:      detector,
		scanner:       scanner,
		profiles:      profiles,
		configWriter:  configWriter,
		activeMods:    activeMods,
		launchPlanner: launchPlanner,
		launchExec:    launchExec,
		workshopDeps:  mods.NewWorkshopDependencyHydrator(common.OSFS{}),
		fs:            common.OSFS{},
	}
}

func (s *Service) Detect(ctx context.Context) (domain.DetectionResult, error) {
	if s.detector == nil {
		return domain.DetectionResult{}, errors.New("path detector is not configured")
	}

	return s.detector.Detect(ctx)
}

func (s *Service) Scan(ctx context.Context) (domain.ScanResult, error) {
	if s.detector == nil || s.scanner == nil {
		return domain.ScanResult{}, errors.New("scan dependencies are not configured")
	}

	detected, err := s.detector.Detect(ctx)
	if err != nil {
		return domain.ScanResult{}, err
	}

	return s.scanner.Scan(ctx, detected)
}

func (s *Service) hydrateWorkshopDependencies(ctx context.Context, statePath string, selectedModIDs []string, mods []domain.Mod, catalog []domain.WorkshopMod) ([]domain.Mod, []domain.WorkshopMod, []domain.ScanWarning, error) {
	if s.workshopDeps == nil {
		return mods, catalog, nil, nil
	}
	return s.workshopDeps.Hydrate(ctx, statePath, selectedModIDs, mods, catalog)
}

func (s *Service) ListProfiles(ctx context.Context) ([]domain.Profile, error) {
	if s.profiles == nil {
		return nil, errors.New("profile store is not configured")
	}

	return s.profiles.List(ctx)
}

func (s *Service) ValidateProfile(ctx context.Context, path string) (domain.Profile, []domain.ScanWarning, error) {
	if s.profiles == nil {
		return domain.Profile{}, nil, errors.New("profile store is not configured")
	}

	profile, err := s.profiles.Load(ctx, path)
	if err != nil {
		return domain.Profile{}, nil, err
	}

	return profile, s.profiles.Validate(ctx, profile), nil
}

func (s *Service) CreateProfile(ctx context.Context, profile domain.Profile) (domain.Profile, []domain.ScanWarning, error) {
	if s.profiles == nil {
		return domain.Profile{}, nil, errors.New("profile store is not configured")
	}

	warnings := s.profiles.Validate(ctx, profile)
	if hasErrorWarnings(warnings) {
		return domain.Profile{}, warnings, errors.New("profile validation failed")
	}

	created, err := s.profiles.Create(ctx, profile)
	if err != nil {
		return domain.Profile{}, warnings, err
	}

	return created, warnings, nil
}

func (s *Service) DeleteProfile(ctx context.Context, path string) error {
	if s.profiles == nil {
		return errors.New("profile store is not configured")
	}

	return s.profiles.Delete(ctx, path)
}

func (s *Service) ImportActiveMods(ctx context.Context, req ImportActiveModsRequest) (domain.ActiveModsImportResult, error) {
	if s.detector == nil || s.profiles == nil || s.activeMods == nil {
		return domain.ActiveModsImportResult{}, errors.New("active mod import dependencies are not configured")
	}

	if req.ProfilePath == "" && req.Name == "" {
		return domain.ActiveModsImportResult{}, errors.New("import requires either a profile path to update or a profile name to create")
	}
	if req.ProfilePath != "" && req.Name != "" {
		return domain.ActiveModsImportResult{}, errors.New("import may update a profile or create one, but not both at once")
	}

	detected, err := s.detector.Detect(ctx)
	if err != nil {
		return domain.ActiveModsImportResult{}, err
	}
	if len(detected.Installs) == 0 {
		return domain.ActiveModsImportResult{}, errors.New("no game installs detected")
	}

	if req.ProfilePath != "" {
		profile, err := s.profiles.Load(ctx, req.ProfilePath)
		if err != nil {
			return domain.ActiveModsImportResult{}, err
		}
		if req.GameSet {
			profile.Game = req.Game
		}
		if req.RuntimeSet {
			profile.PreferredRuntime = req.PreferredRuntime
		}

		install, err := selectInstall(detected.Installs, profile.Game, profile.PreferredRuntime)
		if err != nil {
			return domain.ActiveModsImportResult{}, err
		}

		activeMods, err := s.activeMods.ReadActiveMods(ctx, install)
		if err != nil {
			return domain.ActiveModsImportResult{}, err
		}
		if len(activeMods.Sources) == 0 {
			return domain.ActiveModsImportResult{}, errors.New("no readable active mod config files were found")
		}

		profile.EnabledModIDs = activeMods.ModIDs
		saved, err := s.profiles.Save(ctx, profile)
		if err != nil {
			return domain.ActiveModsImportResult{}, err
		}

		return domain.ActiveModsImportResult{
			Mode:        "update",
			Profile:     saved,
			GameInstall: install,
			ActiveMods:  activeMods,
		}, nil
	}

	install, err := selectInstall(detected.Installs, req.Game, req.PreferredRuntime)
	if err != nil {
		return domain.ActiveModsImportResult{}, err
	}

	activeMods, err := s.activeMods.ReadActiveMods(ctx, install)
	if err != nil {
		return domain.ActiveModsImportResult{}, err
	}
	if len(activeMods.Sources) == 0 {
		return domain.ActiveModsImportResult{}, errors.New("no readable active mod config files were found")
	}

	profile, warnings, err := s.CreateProfile(ctx, domain.Profile{
		Name:             req.Name,
		Path:             req.OutputPath,
		Game:             install.Variant,
		PreferredRuntime: install.Runtime,
		EnabledModIDs:    activeMods.ModIDs,
		Description:      req.Description,
	})
	activeMods.Warnings = append(activeMods.Warnings, warnings...)
	if err != nil {
		return domain.ActiveModsImportResult{}, err
	}

	return domain.ActiveModsImportResult{
		Mode:        "create",
		Profile:     profile,
		GameInstall: install,
		ActiveMods:  activeMods,
	}, nil
}

func (s *Service) ListModConfigFiles(ctx context.Context, modID string) ([]domain.ModConfigFile, error) {
	if s.configWriter == nil {
		return nil, errors.New("config writer is not configured")
	}

	mod, err := s.resolveMod(ctx, modID)
	if err != nil {
		return nil, err
	}

	return s.configWriter.ListModConfigFiles(ctx, mod)
}

func (s *Service) ReadModConfig(ctx context.Context, modID, relativePath string) (domain.ModConfigReadResult, error) {
	if s.configWriter == nil {
		return domain.ModConfigReadResult{}, errors.New("config writer is not configured")
	}

	mod, err := s.resolveMod(ctx, modID)
	if err != nil {
		return domain.ModConfigReadResult{}, err
	}

	return s.configWriter.ReadModConfig(ctx, mod, relativePath)
}

func (s *Service) SaveModConfigOverride(ctx context.Context, modID, relativePath, content string) (domain.ModConfigWriteResult, error) {
	if s.configWriter == nil {
		return domain.ModConfigWriteResult{}, errors.New("config writer is not configured")
	}

	mod, err := s.resolveMod(ctx, modID)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	return s.configWriter.SaveModConfigOverride(ctx, mod, relativePath, content)
}

func (s *Service) ApplyModConfigOverride(ctx context.Context, modID, relativePath string) (domain.ModConfigWriteResult, error) {
	if s.configWriter == nil {
		return domain.ModConfigWriteResult{}, errors.New("config writer is not configured")
	}

	mod, err := s.resolveMod(ctx, modID)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	return s.configWriter.ApplyModConfigOverride(ctx, mod, relativePath)
}

func (s *Service) RemoveModConfigOverride(ctx context.Context, modID, relativePath string) (domain.ModConfigWriteResult, error) {
	if s.configWriter == nil {
		return domain.ModConfigWriteResult{}, errors.New("config writer is not configured")
	}

	mod, err := s.resolveMod(ctx, modID)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	return s.configWriter.RemoveModConfigOverride(ctx, mod, relativePath)
}

func (s *Service) ApplyConfig(ctx context.Context, profilePath string) (domain.ConfigApplyResult, error) {
	if s.configWriter == nil {
		return domain.ConfigApplyResult{}, errors.New("config writer is not configured")
	}

	plan, err := s.Plan(ctx, profilePath, true)
	if err != nil {
		return domain.ConfigApplyResult{}, err
	}

	result, err := s.configWriter.Apply(ctx, plan.GameInstall, plan.Profile, plan.SelectedMods)
	if err != nil {
		return domain.ConfigApplyResult{}, err
	}
	result.Warnings = append(result.Warnings, plan.Warnings...)
	return result, nil
}

func (s *Service) RollbackConfig(ctx context.Context, manifestPath string) (domain.ConfigRollbackResult, error) {
	if s.configWriter == nil {
		return domain.ConfigRollbackResult{}, errors.New("config writer is not configured")
	}

	return s.configWriter.Rollback(ctx, manifestPath)
}

func (s *Service) Launch(ctx context.Context, profilePath string) (domain.LaunchExecutionResult, error) {
	if s.launchPlanner == nil || s.launchExec == nil || s.configWriter == nil {
		return domain.LaunchExecutionResult{}, errors.New("launch dependencies are not configured")
	}

	plan, err := s.Plan(ctx, profilePath, false)
	if err != nil {
		return domain.LaunchExecutionResult{}, err
	}
	if len(plan.Command) == 0 {
		return domain.LaunchExecutionResult{}, errors.New("launch plan did not resolve an executable command")
	}

	applyResult, err := s.configWriter.Apply(ctx, plan.GameInstall, plan.Profile, plan.SelectedMods)
	if err != nil {
		return domain.LaunchExecutionResult{}, err
	}

	result, err := s.launchExec.Execute(ctx, plan)
	if len(result.Plan.Command) == 0 {
		result.Plan = plan
	}
	result.AppliedConfig = &applyResult
	result.Plan.Warnings = append(result.Plan.Warnings, applyResult.Warnings...)
	return result, err
}

func (s *Service) Plan(ctx context.Context, profilePath string, dryRun bool) (domain.LaunchPlan, error) {
	if s.profiles == nil || s.launchPlanner == nil {
		return domain.LaunchPlan{}, errors.New("planning dependencies are not configured")
	}

	scan, err := s.Scan(ctx)
	if err != nil {
		return domain.LaunchPlan{}, err
	}

	if len(scan.Detected.Installs) == 0 {
		return domain.LaunchPlan{}, errors.New("no game installs detected")
	}

	profile, err := s.profiles.Load(ctx, profilePath)
	if err != nil {
		return domain.LaunchPlan{}, err
	}

	install, err := selectInstall(scan.Detected.Installs, profile.Game, profile.PreferredRuntime)
	if err != nil {
		return domain.LaunchPlan{}, err
	}

	mods, catalog, depWarnings, err := s.hydrateWorkshopDependencies(ctx, scan.Detected.StatePath, profile.EnabledModIDs, scan.Mods, scan.WorkshopCatalog)
	if err != nil {
		return domain.LaunchPlan{}, err
	}

	plan, err := s.launchPlanner.Plan(ctx, install, profile, mods, catalog, dryRun)
	if err != nil {
		return domain.LaunchPlan{}, err
	}
	plan.Warnings = append(depWarnings, plan.Warnings...)
	return plan, nil
}

func (s *Service) Doctor(ctx context.Context, profilePath string) (domain.DoctorResult, error) {
	if s.profiles == nil || s.launchPlanner == nil {
		return domain.DoctorResult{}, errors.New("doctor dependencies are not configured")
	}

	scan, err := s.Scan(ctx)
	if err != nil {
		return domain.DoctorResult{}, err
	}
	if len(scan.Detected.Installs) == 0 {
		return domain.DoctorResult{}, errors.New("no game installs detected")
	}

	profile, err := s.profiles.Load(ctx, profilePath)
	if err != nil {
		return domain.DoctorResult{}, err
	}
	validationWarnings := s.profiles.Validate(ctx, profile)

	install, err := selectInstall(scan.Detected.Installs, profile.Game, profile.PreferredRuntime)
	if err != nil {
		return domain.DoctorResult{}, err
	}

	mods, catalog, depWarnings, err := s.hydrateWorkshopDependencies(ctx, scan.Detected.StatePath, profile.EnabledModIDs, scan.Mods, scan.WorkshopCatalog)
	if err != nil {
		return domain.DoctorResult{}, err
	}

	plan, err := s.launchPlanner.Plan(ctx, install, profile, mods, catalog, true)
	if err != nil {
		return domain.DoctorResult{}, err
	}
	plan.Warnings = append(depWarnings, plan.Warnings...)

	return buildDoctorResult(s.fs, profile, install, scan, plan, validationWarnings), nil
}

func selectInstall(installs []domain.GameInstall, variant domain.GameVariant, preferredRuntime domain.RuntimeKind) (domain.GameInstall, error) {
	var matches []domain.GameInstall
	for _, install := range installs {
		if install.Variant == variant {
			matches = append(matches, install)
		}
	}

	if len(matches) == 0 {
		if len(installs) == 1 {
			return installs[0], nil
		}
		return domain.GameInstall{}, fmt.Errorf("no detected install matches profile game %q", variant)
	}

	if preferredRuntime != "" {
		for _, install := range matches {
			if install.Runtime == preferredRuntime {
				return install, nil
			}
		}
		return domain.GameInstall{}, fmt.Errorf("no detected install matches profile game %q with runtime %q", variant, preferredRuntime)
	}

	for _, install := range matches {
		if install.Runtime == domain.RuntimeLinuxNative {
			return install, nil
		}
	}

	return matches[0], nil
}

func hasErrorWarnings(warnings []domain.ScanWarning) bool {
	return slices.ContainsFunc(warnings, func(warning domain.ScanWarning) bool {
		return warning.Severity == domain.WarningSeverityError
	})
}

func (s *Service) resolveMod(ctx context.Context, modID string) (domain.Mod, error) {
	if s.detector == nil || s.scanner == nil {
		return domain.Mod{}, errors.New("scan dependencies are not configured")
	}
	if strings.TrimSpace(modID) == "" {
		return domain.Mod{}, errors.New("mod id is required")
	}

	scan, err := s.Scan(ctx)
	if err != nil {
		return domain.Mod{}, err
	}

	for _, mod := range scan.Mods {
		if mod.ID == modID {
			return mod, nil
		}
	}

	return domain.Mod{}, fmt.Errorf("mod %q was not found in scan inventory", modID)
}

func buildDoctorResult(fs common.FS, profile domain.Profile, install domain.GameInstall, scan domain.ScanResult, plan domain.LaunchPlan, validationWarnings []domain.ScanWarning) domain.DoctorResult {
	inventoryByID := make(map[string]domain.Mod, len(scan.Mods))
	for _, mod := range scan.Mods {
		inventoryByID[mod.ID] = mod
	}

	entryWarnings := map[string][]domain.ScanWarning{}
	addWarningsByModID(entryWarnings, validationWarnings)
	addWarningsByModID(entryWarnings, scan.Warnings)
	addWarningsByModID(entryWarnings, plan.Warnings)
	logs := doctorLogs(fs, install)
	runtimeWarnings, runtimeChecks, runtimeDiagnoses := doctorRuntimeCorrelation(fs, plan.SelectedMods, logs)
	addWarningsByModID(entryWarnings, runtimeWarnings)

	var brokenEntries []domain.DoctorEntry
	seenEntries := map[string]struct{}{}
	for _, modID := range profile.EnabledModIDs {
		mod, ok := inventoryByID[modID]
		entry := doctorEntryForEnabledMod(modID, ok, mod, plan.MissingDetails, entryWarnings[modID])
		if !doctorEntryBroken(entry) {
			continue
		}
		key := doctorEntryKey(entry)
		if _, seen := seenEntries[key]; seen {
			continue
		}
		seenEntries[key] = struct{}{}
		brokenEntries = append(brokenEntries, entry)
	}

	for _, missing := range plan.MissingDetails {
		if containsString(profile.EnabledModIDs, missing.ID) {
			continue
		}
		entry := doctorEntryForMissingDependency(missing)
		key := doctorEntryKey(entry)
		if _, seen := seenEntries[key]; seen {
			continue
		}
		seenEntries[key] = struct{}{}
		brokenEntries = append(brokenEntries, entry)
	}

	generalWarnings := append([]domain.ScanWarning(nil), scan.Detected.Warnings...)
	generalWarnings = append(generalWarnings, warningsWithoutModID(validationWarnings)...)
	generalWarnings = append(generalWarnings, filterGeneralDoctorWarnings(scan.Mods, warningsWithoutModID(scan.Warnings))...)
	generalWarnings = append(generalWarnings, warningsWithoutModID(plan.Warnings)...)
	generalWarnings = append(generalWarnings, warningsWithoutModID(runtimeWarnings)...)
	generalWarnings = dedupeWarnings(generalWarnings)
	checks := doctorChecks(fs, install, plan)
	checks = append(checks, doctorChecksFromLogs(logs)...)
	checks = append(checks, runtimeChecks...)
	checks = dedupeDoctorChecks(checks)

	return domain.DoctorResult{
		Profile:       profile,
		GameInstall:   install,
		EnabledMods:   len(profile.EnabledModIDs),
		ScannedMods:   len(scan.Mods),
		Healthy:       len(brokenEntries) == 0 && len(generalWarnings) == 0 && !hasErrorChecks(checks),
		Command:       plan.Command,
		Environment:   plan.Environment,
		WorkingDir:    plan.WorkingDir,
		Diagnoses:     runtimeDiagnoses,
		Checks:        checks,
		Logs:          logs,
		BrokenEntries: brokenEntries,
		Warnings:      generalWarnings,
	}
}

func addWarningsByModID(index map[string][]domain.ScanWarning, warnings []domain.ScanWarning) {
	for _, warning := range warnings {
		if warning.ModID == "" {
			continue
		}
		index[warning.ModID] = append(index[warning.ModID], warning)
	}
}

func warningsWithoutModID(warnings []domain.ScanWarning) []domain.ScanWarning {
	filtered := make([]domain.ScanWarning, 0, len(warnings))
	for _, warning := range warnings {
		if warning.ModID != "" {
			continue
		}
		filtered = append(filtered, warning)
	}
	return filtered
}

func doctorEntryForEnabledMod(modID string, loaded bool, mod domain.Mod, missing []domain.MissingMod, warnings []domain.ScanWarning) domain.DoctorEntry {
	entry := domain.DoctorEntry{
		ID:      modID,
		Enabled: true,
	}

	if loaded {
		entry.DisplayName = mod.DisplayName
		entry.Path = mod.Path
		entry.SourceKind = mod.Source.Kind
		entry.WorkshopID = mod.WorkshopID
		entry.Warnings = append(entry.Warnings, filterDoctorEntryWarnings(mod.ParseWarnings)...)
	}
	entry.Warnings = append(entry.Warnings, filterDoctorEntryWarnings(warnings)...)
	entry.Warnings = dedupeWarnings(entry.Warnings)

	for _, item := range missing {
		if item.ID != modID {
			continue
		}
		entry.Missing = true
		entry.Recoverable = item.Recoverable
		if entry.DisplayName == "" {
			entry.DisplayName = item.DisplayName
		}
		if entry.WorkshopID == "" {
			entry.WorkshopID = item.WorkshopID
		}
		break
	}

	switch {
	case entry.Missing && entry.Recoverable:
		entry.Summary = "enabled entry is missing from the current scan but matches a recoverable Workshop item"
	case entry.Missing:
		entry.Summary = "enabled entry is missing from the current scan inventory"
	case len(entry.Warnings) > 0:
		entry.Summary = "enabled entry has scan or dependency warnings"
	}

	return entry
}

func doctorEntryForMissingDependency(missing domain.MissingMod) domain.DoctorEntry {
	summary := "required dependency is missing from the current scan inventory"
	if missing.Recoverable {
		summary = "required dependency is missing from the current scan but looks recoverable from Workshop metadata"
	}
	return domain.DoctorEntry{
		ID:          missing.ID,
		DisplayName: missing.DisplayName,
		Summary:     summary,
		WorkshopID:  missing.WorkshopID,
		Missing:     true,
		Recoverable: missing.Recoverable,
	}
}

func doctorEntryBroken(entry domain.DoctorEntry) bool {
	return entry.Missing || len(entry.Warnings) > 0
}

func filterDoctorEntryWarnings(warnings []domain.ScanWarning) []domain.ScanWarning {
	filtered := make([]domain.ScanWarning, 0, len(warnings))
	for _, warning := range warnings {
		if !doctorEntryWarningActionable(warning) {
			continue
		}
		filtered = append(filtered, warning)
	}
	return filtered
}

func doctorEntryWarningActionable(warning domain.ScanWarning) bool {
	switch warning.Code {
	case "missing_enabled_mod",
		"missing_enabled_workshop_mod",
		"missing_dependency",
		"missing_workshop_dependency",
		"declared_conflict",
		"runtime_override_conflict",
		"duplicate_mod_id",
		"profile_mod_duplicate",
		"profile_mod_id_empty":
		return true
	default:
		return warning.Severity == domain.WarningSeverityError
	}
}

func filterGeneralDoctorWarnings(mods []domain.Mod, warnings []domain.ScanWarning) []domain.ScanWarning {
	filtered := make([]domain.ScanWarning, 0, len(warnings))
	for _, warning := range warnings {
		if warningBelongsToScannedMod(mods, warning) {
			continue
		}
		filtered = append(filtered, warning)
	}
	return filtered
}

func warningBelongsToScannedMod(mods []domain.Mod, warning domain.ScanWarning) bool {
	if warning.Path == "" {
		return false
	}
	cleanWarningPath := filepath.Clean(warning.Path)
	for _, mod := range mods {
		if mod.Path == "" {
			continue
		}
		cleanModPath := filepath.Clean(mod.Path)
		if cleanWarningPath == cleanModPath {
			return true
		}
		if rel, err := filepath.Rel(cleanModPath, cleanWarningPath); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func dedupeWarnings(warnings []domain.ScanWarning) []domain.ScanWarning {
	if len(warnings) < 2 {
		return warnings
	}
	seen := make(map[string]struct{}, len(warnings))
	deduped := make([]domain.ScanWarning, 0, len(warnings))
	for _, warning := range warnings {
		key := warning.Code + "\x00" + string(warning.Severity) + "\x00" + warning.Message + "\x00" + warning.Path + "\x00" + warning.ModID
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		deduped = append(deduped, warning)
	}
	return deduped
}

func hasErrorChecks(checks []domain.DoctorCheck) bool {
	for _, check := range checks {
		if check.Severity == domain.WarningSeverityError {
			return true
		}
	}
	return false
}

func dedupeDoctorChecks(checks []domain.DoctorCheck) []domain.DoctorCheck {
	if len(checks) < 2 {
		return checks
	}

	seen := make(map[string]struct{}, len(checks))
	out := make([]domain.DoctorCheck, 0, len(checks))
	for _, check := range checks {
		key := check.Name + "\x00" + string(check.Severity) + "\x00" + check.Message + "\x00" + check.Path
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, check)
	}
	return out
}

func doctorChecks(fs common.FS, install domain.GameInstall, plan domain.LaunchPlan) []domain.DoctorCheck {
	checks := []domain.DoctorCheck{
		pathCheck(fs, "working_dir", plan.WorkingDir, domain.WarningSeverityError, "working directory is missing", "working directory exists"),
		pathCheck(fs, "game_root", install.Root, domain.WarningSeverityError, "game root is missing", "game root exists"),
		pathCheck(fs, "executable", install.ExecutablePath, domain.WarningSeverityError, "game executable is missing", "game executable exists"),
		pathCheck(fs, "config_root", install.ConfigRoot, domain.WarningSeverityWarning, "config root is missing", "config root exists"),
		pathCheck(fs, "xcom_mod_options_ini", doctorModOptionsPath(install), domain.WarningSeverityWarning, "XComModOptions.ini is missing", "XComModOptions.ini exists"),
		pathCheck(fs, "xcom_engine_ini", doctorEnginePath(install), domain.WarningSeverityWarning, "XComEngine.ini is missing", "XComEngine.ini exists"),
	}

	for _, root := range install.ModRoots {
		checks = append(checks, pathCheck(fs, "mod_root_"+string(root.Kind), root.Root, domain.WarningSeverityWarning, fmt.Sprintf("%s mod root is missing", root.Kind), fmt.Sprintf("%s mod root exists", root.Kind)))
	}

	if install.Runtime == domain.RuntimeProton {
		if install.Proton == nil {
			checks = append(checks, domain.DoctorCheck{
				Name:     "proton_state",
				Severity: domain.WarningSeverityError,
				Message:  "proton runtime is selected but compatdata metadata is missing",
			})
		} else {
			checks = append(checks,
				pathCheck(fs, "proton_prefix", install.Proton.PrefixPath, domain.WarningSeverityWarning, "proton prefix is missing", "proton prefix exists"),
				pathCheck(fs, "proton_compatdata", install.Proton.CompatDataPath, domain.WarningSeverityWarning, "proton compatdata path is missing", "proton compatdata path exists"),
				pathCheck(fs, "steam_client_install", install.Proton.ClientInstallPath, domain.WarningSeverityWarning, "Steam client install path is missing", "Steam client install path exists"),
				pathCheck(fs, "proton_binary", install.Proton.ProtonPath, domain.WarningSeverityWarning, "proton binary is missing", "proton binary exists"),
			)
		}
	}

	if len(plan.Command) == 0 {
		checks = append(checks, domain.DoctorCheck{
			Name:     "launch_command",
			Severity: domain.WarningSeverityError,
			Message:  "launch command could not be resolved",
		})
	} else {
		checks = append(checks, domain.DoctorCheck{
			Name:     "launch_command",
			Severity: domain.WarningSeverityInfo,
			Message:  fmt.Sprintf("launch command resolved with %d arguments", len(plan.Command)-1),
			Path:     plan.Command[0],
		})
	}

	return checks
}

func pathCheck(fs common.FS, name, path string, missingSeverity domain.WarningSeverity, missingMessage, okMessage string) domain.DoctorCheck {
	if strings.TrimSpace(path) == "" {
		return domain.DoctorCheck{
			Name:     name,
			Severity: missingSeverity,
			Message:  missingMessage,
		}
	}
	if fs == nil {
		return domain.DoctorCheck{
			Name:     name,
			Severity: domain.WarningSeverityInfo,
			Message:  okMessage,
			Path:     path,
		}
	}
	if _, err := fs.Stat(path); err != nil {
		return domain.DoctorCheck{
			Name:     name,
			Severity: missingSeverity,
			Message:  fmt.Sprintf("%s: %v", missingMessage, err),
			Path:     path,
		}
	}
	return domain.DoctorCheck{
		Name:     name,
		Severity: domain.WarningSeverityInfo,
		Message:  okMessage,
		Path:     path,
	}
}

func doctorModOptionsPath(install domain.GameInstall) string {
	if install.ConfigRoot == "" {
		return ""
	}
	return filepath.Join(install.ConfigRoot, "XComModOptions.ini")
}

func doctorEnginePath(install domain.GameInstall) string {
	if install.ConfigRoot == "" {
		return ""
	}
	return filepath.Join(install.ConfigRoot, "XComEngine.ini")
}

func doctorEntryKey(entry domain.DoctorEntry) string {
	return entry.ID + "\x00" + entry.WorkshopID
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
