package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/david-torres/dml/internal/compat"
	"github.com/david-torres/dml/internal/domain"
)

func (s *Service) EditProfileModTree(ctx context.Context, profilePath, modID, mode string) (domain.ProfileModTreeEditResult, error) {
	if s.detector == nil || s.scanner == nil || s.profiles == nil {
		return domain.ProfileModTreeEditResult{}, errors.New("profile tree edit dependencies are not configured")
	}
	if profilePath == "" {
		return domain.ProfileModTreeEditResult{}, errors.New("profile path is required")
	}
	if modID == "" {
		return domain.ProfileModTreeEditResult{}, errors.New("mod id is required")
	}
	if mode != "enable" && mode != "disable" {
		return domain.ProfileModTreeEditResult{}, fmt.Errorf("unsupported tree mode %q", mode)
	}

	profile, err := s.profiles.Load(ctx, profilePath)
	if err != nil {
		return domain.ProfileModTreeEditResult{}, err
	}

	detected, err := s.detector.Detect(ctx)
	if err != nil {
		return domain.ProfileModTreeEditResult{}, err
	}
	scan, err := s.scanner.Scan(ctx, detected)
	if err != nil {
		return domain.ProfileModTreeEditResult{}, err
	}

	result := domain.ProfileModTreeEditResult{
		Profile:        profile,
		RequestedModID: modID,
		Mode:           mode,
	}

	selectedModIDs := []string{modID}
	if mode == "disable" {
		selectedModIDs = append([]string(nil), profile.EnabledModIDs...)
	}
	mods, catalog, depWarnings, err := s.hydrateWorkshopDependencies(ctx, scan.Detected.StatePath, selectedModIDs, scan.Mods, scan.WorkshopCatalog)
	if err != nil {
		return result, err
	}
	result.Warnings = append(result.Warnings, depWarnings...)

	switch mode {
	case "enable":
		disabledOverrideRemoved := containsString(profile.DisabledModIDs, modID)
		profile.DisabledModIDs = filterModIDs(profile.DisabledModIDs, []string{modID})
		added, warnings, err := enableProfileModTree(profile, modID, mods, catalog)
		if err != nil {
			return result, err
		}
		result.AddedModIDs = added
		result.Warnings = append(result.Warnings, warnings...)
		if len(added) == 0 && !disabledOverrideRemoved {
			return result, nil
		}
		profile.EnabledModIDs = append(append([]string(nil), profile.EnabledModIDs...), added...)
	case "disable":
		removed, warnings, err := disableProfileModTree(profile, modID, mods, catalog)
		if err != nil {
			return result, err
		}
		result.RemovedModIDs = removed
		result.Warnings = append(result.Warnings, warnings...)
		disabledOverrideAdded := !containsString(profile.DisabledModIDs, modID)
		if len(removed) == 0 && !disabledOverrideAdded {
			return result, nil
		}
		profile.EnabledModIDs = filterModIDs(profile.EnabledModIDs, removed)
		if disabledOverrideAdded {
			profile.DisabledModIDs = append(append([]string(nil), profile.DisabledModIDs...), modID)
		}
	}

	saved, err := s.profiles.Save(ctx, profile)
	if err != nil {
		return domain.ProfileModTreeEditResult{}, err
	}
	result.Profile = saved
	result.Changed = true
	return result, nil
}

func enableProfileModTree(profile domain.Profile, modID string, mods []domain.Mod, catalog []domain.WorkshopMod) ([]string, []domain.ScanWarning, error) {
	if !modsContainID(mods, modID) {
		return nil, nil, fmt.Errorf("mod %q was not found in the current scan inventory", modID)
	}

	selected, _, warnings := compat.Analyzer{}.Resolve(domain.Profile{
		EnabledModIDs:  []string{modID},
		DisabledModIDs: profile.DisabledModIDs,
	}, mods, catalog)

	existing := make(map[string]struct{}, len(profile.EnabledModIDs))
	for _, item := range profile.EnabledModIDs {
		existing[item] = struct{}{}
	}

	added := make([]string, 0, len(selected))
	for _, mod := range selected {
		if _, ok := existing[mod.ID]; ok {
			continue
		}
		existing[mod.ID] = struct{}{}
		added = append(added, mod.ID)
	}
	return added, warnings, nil
}

func disableProfileModTree(profile domain.Profile, modID string, mods []domain.Mod, catalog []domain.WorkshopMod) ([]string, []domain.ScanWarning, error) {
	selected, _, warnings := compat.Analyzer{}.Resolve(profile, mods, catalog)
	if !containsString(profile.EnabledModIDs, modID) && !modsContainID(selected, modID) {
		return nil, warnings, fmt.Errorf("mod %q is not currently enabled in the profile or selected dependency set", modID)
	}

	removedSet := map[string]struct{}{modID: struct{}{}}
	queue := []string{modID}
	for len(queue) > 0 {
		currentID := queue[0]
		queue = queue[1:]
		currentMod, _ := findModByID(selected, currentID)

		for _, mod := range selected {
			if _, alreadyRemoved := removedSet[mod.ID]; alreadyRemoved {
				continue
			}
			if !modDependsOnID(mod, currentID, currentMod) {
				continue
			}
			removedSet[mod.ID] = struct{}{}
			queue = append(queue, mod.ID)
		}
	}

	removed := make([]string, 0, len(profile.EnabledModIDs))
	for _, item := range profile.EnabledModIDs {
		if _, ok := removedSet[item]; !ok {
			continue
		}
		removed = append(removed, item)
	}
	if len(removed) == 1 && removed[0] == modID {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "profile_tree_no_dependents_detected",
			Severity: domain.WarningSeverityWarning,
			Message:  fmt.Sprintf("no enabled mods in the current scan declared a required dependency on %q; only the requested mod was removed", modID),
			ModID:    modID,
		})
	}
	return removed, warnings, nil
}

func modsContainID(mods []domain.Mod, modID string) bool {
	for _, mod := range mods {
		if mod.ID == modID {
			return true
		}
	}
	return false
}

func findModByID(mods []domain.Mod, modID string) (domain.Mod, bool) {
	for _, mod := range mods {
		if mod.ID == modID {
			return mod, true
		}
	}
	return domain.Mod{}, false
}

func modDependsOnID(mod domain.Mod, targetID string, target domain.Mod) bool {
	for _, dep := range mod.Dependencies {
		if dep.Optional {
			continue
		}
		if dep.ID == targetID {
			return true
		}
		if target.WorkshopID != "" && dep.ID == target.WorkshopID {
			return true
		}
	}
	return false
}

func filterModIDs(enabled, removed []string) []string {
	removedSet := make(map[string]struct{}, len(removed))
	for _, modID := range removed {
		removedSet[modID] = struct{}{}
	}

	filtered := make([]string, 0, len(enabled))
	for _, modID := range enabled {
		if _, ok := removedSet[modID]; ok {
			continue
		}
		filtered = append(filtered, modID)
	}
	return filtered
}
