package mods

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

type WorkshopDependencyHydrator struct {
	workshopState workshopInventoryStore
	pages         workshopPageFetcher
}

type workshopPageFetcher interface {
	Fetch(context.Context, string) ([]byte, error)
}

type steamWorkshopPageFetcher struct {
	client  *http.Client
	baseURL string
}

const (
	maxWorkshopPageFetchesPerHydrate = 25
	workshopPageFetchCooldown        = 15 * time.Minute
)

func NewWorkshopDependencyHydrator(fs common.FS) WorkshopDependencyHydrator {
	return WorkshopDependencyHydrator{
		workshopState: newWorkshopInventoryStore(fs),
		pages: steamWorkshopPageFetcher{
			client:  &http.Client{Timeout: 10 * time.Second},
			baseURL: "https://steamcommunity.com/sharedfiles/filedetails/?id=",
		},
	}
}

func (h WorkshopDependencyHydrator) Hydrate(ctx context.Context, statePath string, selectedModIDs []string, inventory []domain.Mod, catalog []domain.WorkshopMod) ([]domain.Mod, []domain.WorkshopMod, []domain.ScanWarning, error) {
	if len(selectedModIDs) == 0 || len(inventory) == 0 {
		return inventory, catalog, nil, nil
	}

	catalogMap := make(map[string]domain.WorkshopMod, len(catalog))
	for _, item := range catalog {
		catalogMap[item.WorkshopID] = item
	}

	state, err := h.workshopState.LoadCatalogState(statePath)
	if err != nil {
		return nil, nil, nil, err
	}
	for workshopID, item := range state.Catalog {
		existing := catalogMap[workshopID]
		catalogMap[workshopID] = mergeWorkshopItem(existing, item)
	}

	seedWorkshopIDs := selectedWorkshopIDs(selectedModIDs, inventory, catalogMap)
	if len(seedWorkshopIDs) == 0 {
		return rehydrateInventoryWithCatalog(inventory, catalogMap), workshopCatalogSlice(catalogMap), nil, nil
	}

	var warnings []domain.ScanWarning
	updated := false
	now := time.Now().UTC()
	if !state.DependencyCooldownUntil.IsZero() && now.Before(state.DependencyCooldownUntil) {
		return rehydrateInventoryWithCatalog(inventory, catalogMap), workshopCatalogSlice(catalogMap), []domain.ScanWarning{{
			Code:     "workshop_page_rate_limited",
			Severity: domain.WarningSeverityInfo,
			Message:  fmt.Sprintf("skipping Steam Workshop page dependency lookups until %s after a previous rate limit response", state.DependencyCooldownUntil.Format(time.RFC3339)),
			Path:     statePath,
		}}, nil
	}

	queue := append([]string(nil), seedWorkshopIDs...)
	queued := make(map[string]struct{}, len(queue))
	for _, workshopID := range queue {
		queued[workshopID] = struct{}{}
	}

	fetches := 0
	for len(queue) > 0 {
		workshopID := queue[0]
		queue = queue[1:]

		item := catalogMap[workshopID]
		if len(item.Dependencies) > 0 || state.DependenciesResolved[workshopID] {
			queue = enqueueWorkshopIDs(queue, queued, item.Dependencies...)
			continue
		}
		if fetches >= maxWorkshopPageFetchesPerHydrate {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "workshop_page_fetch_deferred",
				Severity: domain.WarningSeverityInfo,
				Message:  fmt.Sprintf("deferred additional Steam Workshop dependency lookups after %d requests while resolving selected dependency closures", maxWorkshopPageFetchesPerHydrate),
				Path:     statePath,
			})
			break
		}

		page, err := h.pages.Fetch(ctx, workshopID)
		if err != nil {
			if fetchErr, ok := err.(workshopPageFetchError); ok && fetchErr.StatusCode == http.StatusTooManyRequests {
				state.DependencyCooldownUntil = now.Add(workshopPageFetchCooldown)
				updated = true
				warnings = append(warnings, domain.ScanWarning{
					Code:     "workshop_page_rate_limited",
					Severity: domain.WarningSeverityInfo,
					Message:  fmt.Sprintf("Steam Workshop returned HTTP 429 while resolving dependencies; pausing page lookups until %s", state.DependencyCooldownUntil.Format(time.RFC3339)),
					Path:     item.MetadataFile,
				})
				break
			}
			warnings = append(warnings, domain.ScanWarning{
				Code:     "workshop_page_dependency_unavailable",
				Severity: domain.WarningSeverityInfo,
				Message:  fmt.Sprintf("unable to fetch Steam Workshop page dependencies for workshop item %q: %v", workshopID, err),
				Path:     item.MetadataFile,
			})
			continue
		}
		fetches++

		deps := parseWorkshopPageDependencies(page)
		item.Dependencies = uniqStrings(append(item.Dependencies, deps...))
		catalogMap[workshopID] = item
		state.DependenciesResolved[workshopID] = true
		updated = true

		for _, depID := range item.Dependencies {
			if _, ok := catalogMap[depID]; !ok {
				catalogMap[depID] = domain.WorkshopMod{WorkshopID: depID}
			}
		}
		queue = enqueueWorkshopIDs(queue, queued, item.Dependencies...)
	}

	if updated {
		if err := h.workshopState.SaveCatalogState(statePath, catalogMap, state.DependenciesResolved, state.DependencyCooldownUntil); err != nil {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "workshop_dependency_cache_save_failed",
				Severity: domain.WarningSeverityInfo,
				Message:  err.Error(),
				Path:     statePath,
			})
		}
	}

	return rehydrateInventoryWithCatalog(inventory, catalogMap), workshopCatalogSlice(catalogMap), warnings, nil
}

func (f steamWorkshopPageFetcher) Fetch(ctx context.Context, workshopID string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.baseURL+workshopID, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "github.com/david-torres/dml/0 workshop-dependency-fetch")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, workshopPageFetchError{StatusCode: resp.StatusCode}
	}

	return io.ReadAll(resp.Body)
}

type workshopPageFetchError struct {
	StatusCode int
}

func (e workshopPageFetchError) Error() string {
	return fmt.Sprintf("unexpected HTTP status %d", e.StatusCode)
}

var workshopPageDependencyLink = regexp.MustCompile(`https://steamcommunity\.com/(?:workshop|sharedfiles)/filedetails/\?id=(\d+)`)

func parseWorkshopPageDependencies(page []byte) []string {
	html := string(page)
	start := strings.Index(html, `id="RequiredItems"`)
	if start < 0 {
		return nil
	}

	openStart := strings.LastIndex(html[:start], "<div")
	if openStart < 0 {
		return nil
	}
	openEnd := strings.Index(html[start:], ">")
	if openEnd < 0 {
		return nil
	}

	contentStart := start + openEnd + 1
	depth := 1
	pos := contentStart
	for pos < len(html) {
		nextOpen := strings.Index(html[pos:], "<div")
		nextClose := strings.Index(html[pos:], "</div>")

		if nextClose < 0 {
			return nil
		}
		if nextOpen >= 0 && nextOpen < nextClose {
			depth++
			pos += nextOpen + len("<div")
			continue
		}

		depth--
		if depth == 0 {
			block := html[contentStart : pos+nextClose]
			matches := workshopPageDependencyLink.FindAllStringSubmatch(block, -1)
			deps := make([]string, 0, len(matches))
			for _, match := range matches {
				if len(match) < 2 {
					continue
				}
				deps = append(deps, match[1])
			}
			return uniqStrings(deps)
		}
		pos += nextClose + len("</div>")
	}

	return nil
}

func selectedWorkshopIDs(selectedModIDs []string, inventory []domain.Mod, catalog map[string]domain.WorkshopMod) []string {
	index := make(map[string]domain.Mod, len(inventory))
	for _, mod := range inventory {
		index[mod.ID] = mod
	}

	seen := map[string]struct{}{}
	workshopIDs := make([]string, 0, len(selectedModIDs))
	for _, modID := range selectedModIDs {
		mod, ok := index[modID]
		if !ok || mod.WorkshopID == "" {
			continue
		}
		if _, ok := seen[mod.WorkshopID]; ok {
			continue
		}
		seen[mod.WorkshopID] = struct{}{}
		workshopIDs = append(workshopIDs, mod.WorkshopID)
		if _, ok := catalog[mod.WorkshopID]; !ok {
			catalog[mod.WorkshopID] = domain.WorkshopMod{WorkshopID: mod.WorkshopID}
		}
	}
	return workshopIDs
}

func enqueueWorkshopIDs(queue []string, queued map[string]struct{}, workshopIDs ...string) []string {
	for _, workshopID := range workshopIDs {
		if workshopID == "" {
			continue
		}
		if _, ok := queued[workshopID]; ok {
			continue
		}
		queued[workshopID] = struct{}{}
		queue = append(queue, workshopID)
	}
	return queue
}

func rehydrateInventoryWithCatalog(inventory []domain.Mod, catalog map[string]domain.WorkshopMod) []domain.Mod {
	if len(inventory) == 0 {
		return nil
	}

	out := make([]domain.Mod, len(inventory))
	for i, mod := range inventory {
		out[i] = hydrateWorkshopMetadata(mod, catalog)
	}
	return out
}
