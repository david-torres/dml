package mods

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

type Scanner struct {
	fs              common.FS
	parser          Parser
	workshopCatalog workshopCatalogLoader
	workshopState   workshopInventoryStore
	now             func() time.Time
}

func NewScanner(fs common.FS) Scanner {
	return Scanner{
		fs:              fs,
		parser:          Parser{},
		workshopCatalog: newWorkshopCatalogLoader(fs),
		workshopState:   newWorkshopInventoryStore(fs),
		now:             time.Now,
	}
}

func (s Scanner) Scan(_ context.Context, detected domain.DetectionResult) (domain.ScanResult, error) {
	var modsOut []domain.Mod
	var warnings []domain.ScanWarning
	catalog, catalogWarnings := s.loadWorkshopCatalog(detected.Installs)
	warnings = append(warnings, catalogWarnings...)
	knownWorkshopMods, err := s.workshopState.Load(detected.StatePath)
	if err != nil {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "workshop_inventory_unavailable",
			Severity: domain.WarningSeverityWarning,
			Message:  err.Error(),
			Path:     filepath.Join(detected.StatePath, workshopInventoryFileName),
		})
	} else {
		mergeKnownWorkshopCatalog(catalog, knownWorkshopMods)
	}
	seenRoots := map[string]struct{}{}
	seenMods := map[string]string{}

	for _, install := range detected.Installs {
		for _, source := range install.ModRoots {
			if _, ok := seenRoots[source.Root]; ok {
				continue
			}
			seenRoots[source.Root] = struct{}{}

			rootMods, rootWarnings, err := s.scanRoot(source, catalog)
			if err != nil {
				warnings = append(warnings, domain.ScanWarning{
					Code:     "scan_root_failed",
					Severity: domain.WarningSeverityWarning,
					Message:  err.Error(),
					Path:     source.Root,
				})
				continue
			}

			warnings = append(warnings, rootWarnings...)
			for _, mod := range rootMods {
				if existingPath, dup := seenMods[mod.ID]; dup {
					warnings = append(warnings, domain.ScanWarning{
						Code:     "duplicate_mod_id",
						Severity: domain.WarningSeverityWarning,
						Message:  fmt.Sprintf("mod id %q was already discovered at %s", mod.ID, existingPath),
						Path:     mod.Path,
						ModID:    mod.ID,
					})
					continue
				}
				seenMods[mod.ID] = mod.Path
				modsOut = append(modsOut, mod)
			}
		}
	}

	slices.SortFunc(modsOut, func(a, b domain.Mod) int {
		return strings.Compare(a.ID, b.ID)
	})
	rememberKnownWorkshopMods(catalog, modsOut, s.now().UTC())
	if err := s.workshopState.Save(detected.StatePath, catalog); err != nil {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "workshop_inventory_save_failed",
			Severity: domain.WarningSeverityInfo,
			Message:  err.Error(),
			Path:     filepath.Join(detected.StatePath, workshopInventoryFileName),
		})
	}

	return domain.ScanResult{
		Detected:        detected,
		Mods:            modsOut,
		WorkshopCatalog: workshopCatalogSlice(catalog),
		RecoverableMods: recoverableWorkshopMods(modsOut, catalog),
		Warnings:        warnings,
	}, nil
}

func (s Scanner) loadWorkshopCatalog(installs []domain.GameInstall) (map[string]domain.WorkshopMod, []domain.ScanWarning) {
	catalog := map[string]domain.WorkshopMod{}
	seenRoots := map[string]struct{}{}
	var warnings []domain.ScanWarning

	for _, install := range installs {
		for _, source := range install.ModRoots {
			if source.Kind != domain.ModSourceWorkshop {
				continue
			}
			if _, ok := seenRoots[source.Root]; ok {
				continue
			}
			seenRoots[source.Root] = struct{}{}

			items, err := s.workshopCatalog.Load(source.Root)
			if err != nil {
				warnings = append(warnings, domain.ScanWarning{
					Code:     "workshop_metadata_unavailable",
					Severity: domain.WarningSeverityInfo,
					Message:  err.Error(),
					Path:     workshopManifestPath(source.Root),
				})
				continue
			}
			for workshopID, item := range items {
				existing, ok := catalog[workshopID]
				if !ok {
					catalog[workshopID] = item
					continue
				}
				catalog[workshopID] = mergeWorkshopItem(existing, item)
			}
		}
	}

	return catalog, warnings
}

func (s Scanner) scanRoot(source domain.ModSource, catalog map[string]domain.WorkshopMod) ([]domain.Mod, []domain.ScanWarning, error) {
	entries, err := s.fs.ReadDir(source.Root)
	if err != nil {
		return nil, nil, err
	}

	var modsOut []domain.Mod
	var warnings []domain.ScanWarning

	for _, entry := range entries {
		entryPath := filepath.Join(source.Root, entry.Name())
		if entry.IsDir() {
			mod, modWarnings, ok := s.scanModDirectory(entryPath, source, catalog)
			warnings = append(warnings, modWarnings...)
			if ok {
				modsOut = append(modsOut, mod)
			}
			continue
		}

		if strings.EqualFold(filepath.Ext(entry.Name()), ".xcommod") {
			mod, modWarnings, err := s.parseMetadataFile(entryPath, source)
			warnings = append(warnings, modWarnings...)
			if err != nil {
				warnings = append(warnings, domain.ScanWarning{
					Code:     "mod_parse_failed",
					Severity: domain.WarningSeverityWarning,
					Message:  err.Error(),
					Path:     entryPath,
				})
				continue
			}
			mod = hydrateWorkshopMetadata(mod, catalog)
			overrideData, overrideWarnings := discoverRuntimeOverrides(s.fs, mod.Path)
			mod.RuntimeOverrides = overrideData
			warnings = append(warnings, overrideWarnings...)
			modsOut = append(modsOut, mod)
		}
	}

	return modsOut, warnings, nil
}

func (s Scanner) scanModDirectory(dir string, source domain.ModSource, catalog map[string]domain.WorkshopMod) (domain.Mod, []domain.ScanWarning, bool) {
	entries, err := s.fs.ReadDir(dir)
	if err != nil {
		return domain.Mod{}, []domain.ScanWarning{{
			Code:     "scan_mod_dir_failed",
			Severity: domain.WarningSeverityWarning,
			Message:  err.Error(),
			Path:     dir,
		}}, false
	}

	var metadataFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".xcommod") {
			metadataFiles = append(metadataFiles, filepath.Join(dir, entry.Name()))
		}
	}

	if len(metadataFiles) == 0 {
		return domain.Mod{}, []domain.ScanWarning{{
			Code:     "missing_metadata",
			Severity: domain.WarningSeverityWarning,
			Message:  "skipping mod directory without .XComMod metadata",
			Path:     dir,
		}}, false
	}

	slices.Sort(metadataFiles)
	mod, warnings, err := s.parseMetadataFile(metadataFiles[0], source)
	if err != nil {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "mod_parse_failed",
			Severity: domain.WarningSeverityWarning,
			Message:  err.Error(),
			Path:     metadataFiles[0],
		})
		return domain.Mod{}, warnings, false
	}

	mod = hydrateWorkshopMetadata(mod, catalog)
	if len(metadataFiles) > 1 {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "multiple_metadata_files",
			Severity: domain.WarningSeverityInfo,
			Message:  "using the first metadata file in directory scan order",
			Path:     dir,
			ModID:    mod.ID,
		})
	}

	mod.Path = dir
	overrideData, overrideWarnings := discoverRuntimeOverrides(s.fs, mod.Path)
	mod.RuntimeOverrides = overrideData
	warnings = append(warnings, overrideWarnings...)
	return mod, warnings, true
}

func (s Scanner) parseMetadataFile(path string, source domain.ModSource) (domain.Mod, []domain.ScanWarning, error) {
	data, err := s.fs.ReadFile(path)
	if err != nil {
		return domain.Mod{}, nil, err
	}

	mod, warnings := s.parser.ParseFile(path, data, source)
	return mod, warnings, nil
}

func mergeWorkshopItem(left, right domain.WorkshopMod) domain.WorkshopMod {
	if left.Title == "" {
		left.Title = right.Title
	}
	if left.Description == "" {
		left.Description = right.Description
	}
	left.Dependencies = uniqStrings(append(left.Dependencies, right.Dependencies...))
	left.Installed = left.Installed || right.Installed
	if left.MetadataFile == "" {
		left.MetadataFile = right.MetadataFile
	}
	left.KnownMods = mergeKnownWorkshopMods(left.KnownMods, right.KnownMods)
	return left
}

func workshopCatalogSlice(catalog map[string]domain.WorkshopMod) []domain.WorkshopMod {
	items := make([]domain.WorkshopMod, 0, len(catalog))
	for _, item := range catalog {
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b domain.WorkshopMod) int {
		return strings.Compare(a.WorkshopID, b.WorkshopID)
	})
	return items
}
