package mods

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

const workshopInventoryFileName = "workshop_inventory.json"

type workshopInventoryStore struct {
	fs common.FS
}

func newWorkshopInventoryStore(fs common.FS) workshopInventoryStore {
	return workshopInventoryStore{fs: fs}
}

type workshopInventorySnapshot struct {
	Version                      int                            `json:"version"`
	DependencyFetchCooldownUntil time.Time                      `json:"dependencyFetchCooldownUntil,omitempty"`
	Items                        []workshopInventorySnapshotMod `json:"items,omitempty"`
}

type workshopInventorySnapshotMod struct {
	WorkshopID           string                    `json:"workshopId"`
	Dependencies         []string                  `json:"dependencies,omitempty"`
	DependenciesResolved bool                      `json:"dependenciesResolved,omitempty"`
	KnownMods            []domain.KnownWorkshopMod `json:"knownMods,omitempty"`
}

func (s workshopInventoryStore) Load(statePath string) (map[string][]domain.KnownWorkshopMod, error) {
	snapshot, err := s.loadSnapshot(statePath)
	if err != nil {
		return nil, err
	}

	items := map[string][]domain.KnownWorkshopMod{}
	for _, item := range snapshot.Items {
		if item.WorkshopID == "" {
			continue
		}
		items[item.WorkshopID] = mergeKnownWorkshopMods(items[item.WorkshopID], item.KnownMods)
	}
	return items, nil
}

type workshopInventoryCatalogState struct {
	Catalog                 map[string]domain.WorkshopMod
	DependenciesResolved    map[string]bool
	DependencyCooldownUntil time.Time
}

func (s workshopInventoryStore) LoadCatalog(statePath string) (map[string]domain.WorkshopMod, error) {
	state, err := s.LoadCatalogState(statePath)
	if err != nil {
		return nil, err
	}
	return state.Catalog, nil
}

func (s workshopInventoryStore) LoadCatalogState(statePath string) (workshopInventoryCatalogState, error) {
	snapshot, err := s.loadSnapshot(statePath)
	if err != nil {
		return workshopInventoryCatalogState{}, err
	}

	items := map[string]domain.WorkshopMod{}
	resolved := map[string]bool{}
	for _, item := range snapshot.Items {
		if item.WorkshopID == "" {
			continue
		}
		entry := items[item.WorkshopID]
		entry.WorkshopID = item.WorkshopID
		entry.Dependencies = uniqStrings(append(entry.Dependencies, item.Dependencies...))
		entry.KnownMods = mergeKnownWorkshopMods(entry.KnownMods, item.KnownMods)
		items[item.WorkshopID] = entry
		resolved[item.WorkshopID] = item.DependenciesResolved
	}
	return workshopInventoryCatalogState{
		Catalog:                 items,
		DependenciesResolved:    resolved,
		DependencyCooldownUntil: snapshot.DependencyFetchCooldownUntil,
	}, nil
}

func (s workshopInventoryStore) Save(statePath string, catalog map[string]domain.WorkshopMod) error {
	state, err := s.LoadCatalogState(statePath)
	if err != nil {
		return err
	}
	for workshopID, item := range state.Catalog {
		existing := catalog[workshopID]
		catalog[workshopID] = mergeWorkshopItem(existing, item)
	}
	return s.SaveCatalogState(statePath, catalog, state.DependenciesResolved, state.DependencyCooldownUntil)
}

func (s workshopInventoryStore) SaveCatalogState(statePath string, catalog map[string]domain.WorkshopMod, resolved map[string]bool, cooldownUntil time.Time) error {
	if statePath == "" {
		return nil
	}
	if err := s.fs.MkdirAll(statePath, 0o755); err != nil {
		return err
	}

	workshopIDs := make([]string, 0, len(catalog))
	for workshopID, item := range catalog {
		if workshopID == "" || (len(item.KnownMods) == 0 && len(item.Dependencies) == 0 && !resolved[workshopID]) {
			continue
		}
		workshopIDs = append(workshopIDs, workshopID)
	}
	slices.Sort(workshopIDs)

	snapshot := workshopInventorySnapshot{
		Version:                      2,
		DependencyFetchCooldownUntil: cooldownUntil,
		Items:                        make([]workshopInventorySnapshotMod, 0, len(workshopIDs)),
	}
	for _, workshopID := range workshopIDs {
		item := catalog[workshopID]
		snapshot.Items = append(snapshot.Items, workshopInventorySnapshotMod{
			WorkshopID:           workshopID,
			Dependencies:         uniqStrings(item.Dependencies),
			DependenciesResolved: resolved[workshopID] || len(item.Dependencies) > 0,
			KnownMods:            mergeKnownWorkshopMods(nil, item.KnownMods),
		})
	}

	return s.saveSnapshot(statePath, snapshot)
}

func (s workshopInventoryStore) loadSnapshot(statePath string) (workshopInventorySnapshot, error) {
	if statePath == "" {
		return workshopInventorySnapshot{}, nil
	}

	data, err := s.fs.ReadFile(filepath.Join(statePath, workshopInventoryFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return workshopInventorySnapshot{}, nil
		}
		return workshopInventorySnapshot{}, err
	}

	var snapshot workshopInventorySnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return workshopInventorySnapshot{}, err
	}
	return snapshot, nil
}

func (s workshopInventoryStore) saveSnapshot(statePath string, snapshot workshopInventorySnapshot) error {
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return s.fs.WriteFile(filepath.Join(statePath, workshopInventoryFileName), data, 0o644)
}

func mergeKnownWorkshopMods(left, right []domain.KnownWorkshopMod) []domain.KnownWorkshopMod {
	if len(left) == 0 && len(right) == 0 {
		return nil
	}

	merged := map[string]domain.KnownWorkshopMod{}
	for _, item := range append(slices.Clone(left), right...) {
		if item.ID == "" {
			continue
		}
		existing, ok := merged[item.ID]
		if !ok {
			merged[item.ID] = item
			continue
		}
		if existing.DisplayName == "" {
			existing.DisplayName = item.DisplayName
		}
		if item.LastSeenAt.After(existing.LastSeenAt) {
			existing.LastSeenAt = item.LastSeenAt
		}
		merged[item.ID] = existing
	}

	items := make([]domain.KnownWorkshopMod, 0, len(merged))
	for _, item := range merged {
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b domain.KnownWorkshopMod) int {
		if cmp := strings.Compare(a.ID, b.ID); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.DisplayName, b.DisplayName)
	})
	return items
}

func rememberKnownWorkshopMods(catalog map[string]domain.WorkshopMod, mods []domain.Mod, seenAt time.Time) {
	for _, mod := range mods {
		if mod.WorkshopID == "" {
			continue
		}
		item := catalog[mod.WorkshopID]
		item.WorkshopID = mod.WorkshopID
		item.KnownMods = mergeKnownWorkshopMods(item.KnownMods, []domain.KnownWorkshopMod{{
			ID:          mod.ID,
			DisplayName: mod.DisplayName,
			LastSeenAt:  seenAt,
		}})
		catalog[mod.WorkshopID] = item
	}
}

func mergeKnownWorkshopCatalog(catalog map[string]domain.WorkshopMod, known map[string][]domain.KnownWorkshopMod) {
	for workshopID, knownMods := range known {
		item := catalog[workshopID]
		item.WorkshopID = workshopID
		item.KnownMods = mergeKnownWorkshopMods(item.KnownMods, knownMods)
		catalog[workshopID] = item
	}
}

func recoverableWorkshopMods(mods []domain.Mod, catalog map[string]domain.WorkshopMod) []domain.RecoverableMod {
	loadedWorkshop := map[string]struct{}{}
	for _, mod := range mods {
		if mod.WorkshopID == "" {
			continue
		}
		loadedWorkshop[mod.WorkshopID] = struct{}{}
	}

	var recoverable []domain.RecoverableMod
	for workshopID, item := range catalog {
		if workshopID == "" || len(item.KnownMods) == 0 {
			continue
		}
		if _, loaded := loadedWorkshop[workshopID]; loaded {
			continue
		}

		for _, known := range item.KnownMods {
			displayName := known.DisplayName
			if displayName == "" {
				displayName = item.Title
			}
			recoverable = append(recoverable, domain.RecoverableMod{
				ID:          known.ID,
				DisplayName: displayName,
				WorkshopID:  workshopID,
				Installed:   item.Installed,
				Loaded:      false,
				Recoverable: workshopID != "",
				LastSeenAt:  known.LastSeenAt,
			})
		}
	}

	slices.SortFunc(recoverable, func(a, b domain.RecoverableMod) int {
		if cmp := strings.Compare(a.ID, b.ID); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.WorkshopID, b.WorkshopID)
	})
	return recoverable
}
