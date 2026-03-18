package compat

import (
	"fmt"
	"slices"
	"strings"

	"github.com/david-torres/dml/internal/domain"
)

type Analyzer struct{}

func (Analyzer) Resolve(profile domain.Profile, inventory []domain.Mod, catalog []domain.WorkshopMod) ([]domain.Mod, []domain.MissingMod, []domain.ScanWarning) {
	state := analyzerState{
		indexByID:        make(map[string]domain.Mod, len(inventory)),
		indexByWorkshop:  map[string][]domain.Mod{},
		knownByID:        map[string]knownWorkshopMatch{},
		workshopCatalog:  make(map[string]domain.WorkshopMod, len(catalog)),
		profile:          profile,
		explicitIndex:    make(map[string]int, len(profile.EnabledModIDs)),
		selectedByID:     make(map[string]domain.Mod, len(profile.EnabledModIDs)),
		selectedSet:      make(map[string]struct{}, len(profile.EnabledModIDs)),
		explicitSet:      make(map[string]struct{}, len(profile.EnabledModIDs)),
		disabledSet:      make(map[string]struct{}, len(profile.DisabledModIDs)),
		missingSet:       map[string]struct{}{},
		dependencyWarned: map[string]struct{}{},
		conflictWarned:   map[string]struct{}{},
		visiting:         map[string]struct{}{},
		missingVisiting:  map[string]struct{}{},
	}
	for index, modID := range profile.EnabledModIDs {
		state.explicitSet[modID] = struct{}{}
		if _, ok := state.explicitIndex[modID]; !ok {
			state.explicitIndex[modID] = index
		}
	}
	for _, modID := range profile.DisabledModIDs {
		state.disabledSet[modID] = struct{}{}
	}
	for _, mod := range inventory {
		if _, ok := state.indexByID[mod.ID]; !ok {
			state.indexByID[mod.ID] = mod
		}
		if mod.WorkshopID != "" {
			state.indexByWorkshop[mod.WorkshopID] = append(state.indexByWorkshop[mod.WorkshopID], mod)
		}
	}
	for _, item := range catalog {
		state.workshopCatalog[item.WorkshopID] = item
		for _, known := range item.KnownMods {
			if known.ID == "" {
				continue
			}
			match := knownWorkshopMatch{item: item, known: known}
			existing, ok := state.knownByID[known.ID]
			if !ok || preferKnownWorkshopMatch(match, existing) {
				state.knownByID[known.ID] = match
			}
		}
	}

	for _, modID := range profile.EnabledModIDs {
		if _, blocked := state.disabledSet[modID]; blocked {
			state.warnings = append(state.warnings, domain.ScanWarning{
				Code:     "profile_mod_disabled_override",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("enabled profile mod %q is blocked by disabledModIds and will be skipped", modID),
				ModID:    modID,
				Path:     profile.Path,
			})
			continue
		}
		mod, ok := state.indexByID[modID]
		if !ok {
			if state.addMissingEnabledMod(modID) {
				continue
			}
			continue
		}
		state.resolve(mod)
	}
	state.selected = state.orderSelected()

	for _, mod := range state.selected {
		for _, conflict := range mod.Conflicts {
			if _, ok := state.selectedSet[conflict.ID]; !ok {
				continue
			}
			key := mod.ID + "\x00" + conflict.ID
			if _, ok := state.conflictWarned[key]; ok {
				continue
			}
			state.conflictWarned[key] = struct{}{}
			state.warnings = append(state.warnings, domain.ScanWarning{
				Code:     "declared_conflict",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("selected mod %q conflicts with %q", mod.ID, conflict.ID),
				ModID:    mod.ID,
				Path:     mod.Path,
			})
		}
	}

	state.addRuntimeOverrideWarnings()

	return state.selected, state.missing, state.warnings
}

type analyzerState struct {
	indexByID        map[string]domain.Mod
	indexByWorkshop  map[string][]domain.Mod
	knownByID        map[string]knownWorkshopMatch
	workshopCatalog  map[string]domain.WorkshopMod
	profile          domain.Profile
	selected         []domain.Mod
	selectedByID     map[string]domain.Mod
	selectedSet      map[string]struct{}
	explicitSet      map[string]struct{}
	disabledSet      map[string]struct{}
	explicitIndex    map[string]int
	missing          []domain.MissingMod
	missingSet       map[string]struct{}
	warnings         []domain.ScanWarning
	dependencyWarned map[string]struct{}
	conflictWarned   map[string]struct{}
	visiting         map[string]struct{}
	missingVisiting  map[string]struct{}
}

type knownWorkshopMatch struct {
	item  domain.WorkshopMod
	known domain.KnownWorkshopMod
}

type overrideConflictEntry struct {
	mod      domain.Mod
	override domain.ModRuntimeOverride
}

func (s *analyzerState) resolve(mod domain.Mod) {
	if _, ok := s.selectedSet[mod.ID]; ok {
		return
	}
	if _, ok := s.visiting[mod.ID]; ok {
		return
	}

	s.visiting[mod.ID] = struct{}{}
	for _, dep := range mod.Dependencies {
		if dep.Optional {
			continue
		}

		required, ok, blocked := s.matchDependency(dep.ID)
		if !ok {
			if blocked {
				s.addBlockedDependency(mod, dep.ID)
				continue
			}
			s.addMissingDependency(mod, dep.ID)
			continue
		}

		s.resolve(required)
	}
	delete(s.visiting, mod.ID)

	if _, ok := s.selectedSet[mod.ID]; ok {
		return
	}
	s.selectedByID[mod.ID] = mod
	s.selectedSet[mod.ID] = struct{}{}
}

func (s *analyzerState) orderSelected() []domain.Mod {
	ordered := make([]domain.Mod, 0, len(s.selectedByID))
	emitted := make(map[string]struct{}, len(s.selectedByID))
	visiting := make(map[string]struct{}, len(s.selectedByID))

	var emit func(domain.Mod)
	emit = func(mod domain.Mod) {
		if _, ok := emitted[mod.ID]; ok {
			return
		}
		if _, ok := visiting[mod.ID]; ok {
			return
		}

		visiting[mod.ID] = struct{}{}
		for _, dep := range s.orderedRequiredMods(mod) {
			emit(dep)
		}
		delete(visiting, mod.ID)

		if _, ok := emitted[mod.ID]; ok {
			return
		}
		emitted[mod.ID] = struct{}{}
		ordered = append(ordered, mod)
	}

	for _, modID := range s.profile.EnabledModIDs {
		mod, ok := s.selectedByID[modID]
		if !ok {
			continue
		}
		emit(mod)
	}

	remaining := make([]domain.Mod, 0, len(s.selectedByID)-len(ordered))
	for _, mod := range s.selectedByID {
		if _, ok := emitted[mod.ID]; ok {
			continue
		}
		remaining = append(remaining, mod)
	}
	slices.SortFunc(remaining, s.compareDependencyOrder)
	for _, mod := range remaining {
		emit(mod)
	}

	return ordered
}

func (s *analyzerState) orderedRequiredMods(mod domain.Mod) []domain.Mod {
	type dependencyCandidate struct {
		mod domain.Mod
		pos int
	}

	candidates := make([]dependencyCandidate, 0, len(mod.Dependencies))
	seen := make(map[string]struct{}, len(mod.Dependencies))
	for index, dep := range mod.Dependencies {
		if dep.Optional {
			continue
		}

		required, ok, blocked := s.matchDependency(dep.ID)
		if !ok || blocked {
			continue
		}
		if _, ok := s.selectedByID[required.ID]; !ok {
			continue
		}
		if _, ok := seen[required.ID]; ok {
			continue
		}
		seen[required.ID] = struct{}{}
		candidates = append(candidates, dependencyCandidate{
			mod: required,
			pos: index,
		})
	}

	slices.SortFunc(candidates, func(left, right dependencyCandidate) int {
		if cmp := s.compareDependencyOrder(left.mod, right.mod); cmp != 0 {
			return cmp
		}
		if left.pos != right.pos {
			if left.pos < right.pos {
				return -1
			}
			return 1
		}
		return 0
	})

	ordered := make([]domain.Mod, 0, len(candidates))
	for _, candidate := range candidates {
		ordered = append(ordered, candidate.mod)
	}
	return ordered
}

func (s *analyzerState) addMissing(mod domain.MissingMod) {
	key := missingKey(mod)
	if _, ok := s.missingSet[key]; ok {
		return
	}
	s.missingSet[key] = struct{}{}
	s.missing = append(s.missing, mod)
}

func (s *analyzerState) addMissingEnabledMod(modID string) bool {
	if match, ok := s.knownByID[modID]; ok {
		missing := missingWorkshopItem(match.item, modID, match.known.DisplayName)
		s.addMissing(missing)
		s.warnings = append(s.warnings, domain.ScanWarning{
			Code:     "missing_enabled_workshop_mod",
			Severity: domain.WarningSeverityWarning,
			Message:  fmt.Sprintf("enabled profile mod %q was not found in scan inventory but matches known Steam Workshop item %q (%s)", modID, displayWorkshopLabel(match.item, match.known.DisplayName, modID), match.item.WorkshopID),
			ModID:    modID,
			Path:     s.profile.Path,
		})
		s.resolveMissingWorkshop(match.item)
		return true
	}

	s.addMissing(domain.MissingMod{ID: modID})
	s.warnings = append(s.warnings, domain.ScanWarning{
		Code:     "missing_enabled_mod",
		Severity: domain.WarningSeverityWarning,
		Message:  fmt.Sprintf("enabled profile mod %q was not found in scan inventory", modID),
		ModID:    modID,
		Path:     s.profile.Path,
	})
	return false
}

func (s *analyzerState) matchDependency(depID string) (domain.Mod, bool, bool) {
	if mod, ok := s.indexByID[depID]; ok {
		if s.modBlocked(mod) {
			return domain.Mod{}, false, true
		}
		return mod, true, false
	}

	candidates := s.indexByWorkshop[depID]
	if len(candidates) == 0 {
		return domain.Mod{}, false, false
	}

	filtered := make([]domain.Mod, 0, len(candidates))
	for _, candidate := range candidates {
		if s.modBlocked(candidate) {
			continue
		}
		filtered = append(filtered, candidate)
	}
	if len(filtered) == 0 {
		return domain.Mod{}, false, true
	}

	slices.SortFunc(filtered, compareDependencyCandidates(s))
	return filtered[0], true, false
}

func (s *analyzerState) addMissingDependency(parent domain.Mod, depID string) {
	workshopItem, hasWorkshop := s.workshopCatalog[depID]
	missing := domain.MissingMod{ID: depID}
	warning := domain.ScanWarning{
		Code:     "missing_dependency",
		Severity: domain.WarningSeverityWarning,
		Message:  fmt.Sprintf("selected mod %q requires missing mod %q", parent.ID, depID),
		ModID:    parent.ID,
		Path:     parent.Path,
	}
	if hasWorkshop {
		missing = missingWorkshopItem(workshopItem, depID, "")
		warning.Code = "missing_workshop_dependency"
		if workshopItem.Title != "" {
			warning.Message = fmt.Sprintf("selected mod %q requires missing Steam Workshop item %q (%s)", parent.ID, workshopItem.Title, workshopItem.WorkshopID)
		} else {
			warning.Message = fmt.Sprintf("selected mod %q requires missing Steam Workshop item %q", parent.ID, depID)
		}
	}

	s.addMissing(missing)
	key := parent.ID + "\x00" + missingKey(missing)
	if _, warned := s.dependencyWarned[key]; !warned {
		s.dependencyWarned[key] = struct{}{}
		s.warnings = append(s.warnings, warning)
	}

	if hasWorkshop {
		s.resolveMissingWorkshop(workshopItem)
	}
}

func (s *analyzerState) addBlockedDependency(parent domain.Mod, depID string) {
	workshopItem, hasWorkshop := s.workshopCatalog[depID]
	missing := domain.MissingMod{ID: depID}
	warning := domain.ScanWarning{
		Code:     "dependency_blocked_by_profile_override",
		Severity: domain.WarningSeverityWarning,
		Message:  fmt.Sprintf("selected mod %q requires %q, but the profile disables it via disabledModIds", parent.ID, depID),
		ModID:    parent.ID,
		Path:     parent.Path,
	}
	if hasWorkshop {
		missing = missingWorkshopItem(workshopItem, depID, "")
		if workshopItem.Title != "" {
			warning.Message = fmt.Sprintf("selected mod %q requires Steam Workshop item %q (%s), but the profile disables it via disabledModIds", parent.ID, workshopItem.Title, workshopItem.WorkshopID)
		} else {
			warning.Message = fmt.Sprintf("selected mod %q requires Steam Workshop item %q, but the profile disables it via disabledModIds", parent.ID, depID)
		}
	}

	s.addMissing(missing)
	key := parent.ID + "\x00blocked\x00" + missingKey(missing)
	if _, warned := s.dependencyWarned[key]; warned {
		return
	}
	s.dependencyWarned[key] = struct{}{}
	s.warnings = append(s.warnings, warning)
}

func (s *analyzerState) resolveMissingWorkshop(item domain.WorkshopMod) {
	if item.WorkshopID == "" {
		return
	}
	if _, ok := s.missingVisiting[item.WorkshopID]; ok {
		return
	}
	s.missingVisiting[item.WorkshopID] = struct{}{}
	defer delete(s.missingVisiting, item.WorkshopID)

	for _, depID := range item.Dependencies {
		if _, ok, blocked := s.matchDependency(depID); ok || blocked {
			continue
		}
		if depItem, ok := s.workshopCatalog[depID]; ok {
			s.addMissing(missingWorkshopItem(depItem, depID, ""))
			s.resolveMissingWorkshop(depItem)
			continue
		}
		s.addMissing(domain.MissingMod{ID: depID})
	}
}

func (s *analyzerState) modBlocked(mod domain.Mod) bool {
	if _, ok := s.disabledSet[mod.ID]; ok {
		return true
	}
	if mod.WorkshopID != "" {
		if _, ok := s.disabledSet[mod.WorkshopID]; ok {
			return true
		}
	}
	return false
}

func preferKnownWorkshopMatch(left, right knownWorkshopMatch) bool {
	if left.item.Installed != right.item.Installed {
		return left.item.Installed
	}
	if (left.known.DisplayName != "") != (right.known.DisplayName != "") {
		return left.known.DisplayName != ""
	}
	return strings.Compare(left.item.WorkshopID, right.item.WorkshopID) < 0
}

func missingWorkshopItem(item domain.WorkshopMod, id, displayName string) domain.MissingMod {
	return domain.MissingMod{
		ID:          id,
		DisplayName: displayWorkshopLabel(item, displayName, id),
		WorkshopID:  item.WorkshopID,
		Known:       true,
		Installed:   item.Installed,
		Recoverable: item.WorkshopID != "",
	}
}

func displayWorkshopLabel(item domain.WorkshopMod, displayName, fallback string) string {
	if displayName != "" {
		return displayName
	}
	if item.Title != "" {
		return item.Title
	}
	return fallback
}

func compareDependencyCandidates(state *analyzerState) func(domain.Mod, domain.Mod) int {
	return func(left, right domain.Mod) int {
		if rank := dependencyCandidateRank(state, left) - dependencyCandidateRank(state, right); rank != 0 {
			return rank
		}
		if cmp := strings.Compare(left.ID, right.ID); cmp != 0 {
			return cmp
		}
		return strings.Compare(left.Path, right.Path)
	}
}

func (s *analyzerState) compareDependencyOrder(left, right domain.Mod) int {
	leftIndex, leftExplicit := s.explicitIndex[left.ID]
	rightIndex, rightExplicit := s.explicitIndex[right.ID]
	switch {
	case leftExplicit && rightExplicit && leftIndex != rightIndex:
		if leftIndex < rightIndex {
			return -1
		}
		return 1
	case leftExplicit && !rightExplicit:
		return -1
	case !leftExplicit && rightExplicit:
		return 1
	}

	if cmp := strings.Compare(left.ID, right.ID); cmp != 0 {
		return cmp
	}
	return strings.Compare(left.Path, right.Path)
}

func missingKey(mod domain.MissingMod) string {
	if mod.WorkshopID != "" {
		return "workshop:" + mod.WorkshopID
	}
	return "mod:" + mod.ID
}

func dependencyCandidateRank(state *analyzerState, mod domain.Mod) int {
	if _, ok := state.explicitSet[mod.ID]; ok {
		return 0
	}
	if _, ok := state.selectedSet[mod.ID]; ok {
		return 1
	}
	if mod.Source.Kind == domain.ModSourceWorkshop {
		return 2
	}
	return 3
}

func (s *analyzerState) addRuntimeOverrideWarnings() {
	byBaseClass := map[string][]overrideConflictEntry{}
	for _, mod := range s.selected {
		for _, override := range mod.RuntimeOverrides {
			key := strings.ToLower(override.BaseClass)
			byBaseClass[key] = append(byBaseClass[key], overrideConflictEntry{mod: mod, override: override})
		}
	}

	baseClasses := make([]string, 0, len(byBaseClass))
	for baseClass := range byBaseClass {
		baseClasses = append(baseClasses, baseClass)
	}
	slices.Sort(baseClasses)

	for _, key := range baseClasses {
		entries := byBaseClass[key]
		if len(entries) < 2 {
			continue
		}
		if !hasMultipleMods(entries) {
			continue
		}
		if !hasClassOverride(entries) {
			continue
		}
		if !hasDistinctDeclarations(entries) {
			continue
		}

		modNames := make([]string, 0, len(entries))
		seenMods := map[string]struct{}{}
		for _, entry := range entries {
			if _, ok := seenMods[entry.mod.ID]; ok {
				continue
			}
			seenMods[entry.mod.ID] = struct{}{}
			modNames = append(modNames, entry.mod.ID)
		}
		slices.Sort(modNames)

		s.warnings = append(s.warnings, domain.ScanWarning{
			Code:     "runtime_override_conflict",
			Severity: domain.WarningSeverityWarning,
			Message:  fmt.Sprintf("selected mods override %q in incompatible ways: %s", entries[0].override.BaseClass, strings.Join(modNames, ", ")),
			Path:     entries[0].override.SourceFile,
			ModID:    entries[0].mod.ID,
		})
	}
}

func hasMultipleMods(entries []overrideConflictEntry) bool {
	first := entries[0].mod.ID
	for _, entry := range entries[1:] {
		if entry.mod.ID != first {
			return true
		}
	}
	return false
}

func hasClassOverride(entries []overrideConflictEntry) bool {
	for _, entry := range entries {
		if entry.override.Kind == domain.ModRuntimeOverrideClass {
			return true
		}
	}
	return false
}

func hasDistinctDeclarations(entries []overrideConflictEntry) bool {
	first := entries[0].override.Declaration
	for _, entry := range entries[1:] {
		if entry.override.Declaration != first {
			return true
		}
	}
	return false
}
