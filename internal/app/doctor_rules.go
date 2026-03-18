package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

const (
	communityHighlanderModID      = "X2WOTCCommunityHighlander"
	communityHighlanderWorkshopID = "1134256495"
	addEntryStaticNeedle          = "AddEntryStatic("
	addEntryStaticCrashNeedle     = "Failed to find function AddEntryStatic in X2LootTableManager"
)

func doctorRuntimeCorrelation(fs common.FS, selected []domain.Mod, logs []domain.DoctorLog) ([]domain.ScanWarning, []domain.DoctorCheck, []domain.DoctorDiagnosis) {
	addEntryConsumers := doctorModsUsingNeedle(fs, selected, addEntryStaticNeedle)
	if len(addEntryConsumers) == 0 {
		return nil, nil, nil
	}

	provider, providerLoaded := findCommunityHighlander(selected)
	crashDetected := logsContainHighlight(logs, addEntryStaticCrashNeedle)

	var warnings []domain.ScanWarning
	var checks []domain.DoctorCheck
	var diagnoses []domain.DoctorDiagnosis

	if !providerLoaded {
		checks = append(checks, domain.DoctorCheck{
			Name:     "community_highlander_addentrystatic",
			Severity: domain.WarningSeverityError,
			Message:  "enabled mods call Community Highlander AddEntryStatic but X2WOTCCommunityHighlander is not selected",
		})
		for _, consumer := range addEntryConsumers {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "community_highlander_required",
				Severity: domain.WarningSeverityError,
				Message:  fmt.Sprintf("mod %q calls Community Highlander AddEntryStatic but X2WOTCCommunityHighlander is not selected", consumer.ID),
				Path:     consumer.Path,
				ModID:    consumer.ID,
			})
		}
		diagnoses = append(diagnoses, domain.DoctorDiagnosis{
			Code:         "community_highlander_required",
			Severity:     domain.WarningSeverityError,
			Title:        "Community Highlander is required but not selected",
			Summary:      "Enabled mods call Community Highlander AddEntryStatic, but X2WOTCCommunityHighlander is not in the launch set.",
			AffectedMods: doctorDiagnosisMods(addEntryConsumers),
			Evidence: []string{
				"source scan found AddEntryStatic calls in enabled mods",
			},
			Suggestions: []string{
				"Enable X2WOTCCommunityHighlander in the profile and run doctor again.",
				"If it should already be installed, verify Workshop item 1134256495 is present in the scan inventory.",
			},
		})
		return warnings, checks, diagnoses
	}

	if !crashDetected {
		return nil, nil, nil
	}

	checks = append(checks, domain.DoctorCheck{
		Name:     "community_highlander_addentrystatic",
		Severity: domain.WarningSeverityError,
		Message:  "recent logs show AddEntryStatic missing at runtime; Community Highlander likely failed to load or was overridden",
		Path:     provider.Path,
	})
	warnings = append(warnings, domain.ScanWarning{
		Code:     "community_highlander_runtime_mismatch",
		Severity: domain.WarningSeverityError,
		Message:  "recent logs show AddEntryStatic missing at runtime even though X2WOTCCommunityHighlander is selected; verify Highlander loaded correctly and is not overridden",
		Path:     provider.Path,
		ModID:    provider.ID,
	})
	for _, consumer := range addEntryConsumers {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "community_highlander_runtime_mismatch",
			Severity: domain.WarningSeverityError,
			Message:  fmt.Sprintf("mod %q calls Community Highlander AddEntryStatic and recent logs show that function missing at runtime", consumer.ID),
			Path:     consumer.Path,
			ModID:    consumer.ID,
		})
	}

	diagnoses = append(diagnoses, domain.DoctorDiagnosis{
		Code:         "community_highlander_runtime_mismatch",
		Severity:     domain.WarningSeverityError,
		Title:        "Community Highlander failed to provide AddEntryStatic at runtime",
		Summary:      "The logs show AddEntryStatic missing even though Community Highlander is selected, so the likely fault is the Highlander install or load order rather than the consumer mods.",
		LikelyMods:   doctorDiagnosisMods([]domain.Mod{provider}),
		AffectedMods: doctorDiagnosisMods(addEntryConsumers),
		Evidence: []string{
			addEntryStaticCrashNeedle,
		},
		Suggestions: []string{
			"Reinstall or verify X2WOTCCommunityHighlander and make sure only one copy is present.",
			"Launch once with only X2WOTCCommunityHighlander enabled from this group to confirm the provider loads cleanly.",
			"If that succeeds, re-enable the affected mods one at a time to find the conflict.",
		},
	})

	return warnings, checks, diagnoses
}

func doctorModsUsingNeedle(fs common.FS, mods []domain.Mod, needle string) []domain.Mod {
	matches := make([]domain.Mod, 0)
	for _, mod := range mods {
		if isCommunityHighlander(mod) || mod.Path == "" {
			continue
		}
		if modPathContainsNeedle(fs, filepath.Join(mod.Path, "Src"), needle) {
			matches = append(matches, mod)
		}
	}
	return matches
}

func findCommunityHighlander(mods []domain.Mod) (domain.Mod, bool) {
	for _, mod := range mods {
		if isCommunityHighlander(mod) {
			return mod, true
		}
	}
	return domain.Mod{}, false
}

func isCommunityHighlander(mod domain.Mod) bool {
	return mod.ID == communityHighlanderModID || mod.WorkshopID == communityHighlanderWorkshopID
}

func doctorDiagnosisMods(mods []domain.Mod) []domain.DoctorDiagnosisMod {
	items := make([]domain.DoctorDiagnosisMod, 0, len(mods))
	for _, mod := range mods {
		if mod.ID == "" {
			continue
		}
		items = append(items, domain.DoctorDiagnosisMod{
			ID:          mod.ID,
			DisplayName: mod.DisplayName,
			WorkshopID:  mod.WorkshopID,
		})
	}
	return items
}

func logsContainHighlight(logs []domain.DoctorLog, needle string) bool {
	for _, log := range logs {
		for _, highlight := range log.Highlights {
			if strings.Contains(highlight, needle) {
				return true
			}
		}
	}
	return false
}

func modPathContainsNeedle(fs common.FS, root, needle string) bool {
	if fs == nil || strings.TrimSpace(root) == "" {
		return false
	}
	info, err := fs.Stat(root)
	if err != nil || !info.IsDir() {
		return false
	}

	entries, err := fs.ReadDir(root)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		if entry.IsDir() {
			if modPathContainsNeedle(fs, path, needle) {
				return true
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".uc" && ext != ".ini" {
			continue
		}
		data, err := fs.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.Contains(string(data), needle) {
			return true
		}
	}
	return false
}
