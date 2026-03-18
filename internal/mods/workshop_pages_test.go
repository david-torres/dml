package mods

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestParseWorkshopPageDependencies(t *testing.T) {
	t.Parallel()

	page := []byte(`
		<div class="requiredItemsContainer" id="RequiredItems">
			<a href="https://steamcommunity.com/workshop/filedetails/?id=1134256495" target="_blank">
				<div class="requiredItem">X2WOTCCommunityHighlander</div>
			</a>
			<a href="https://steamcommunity.com/sharedfiles/filedetails/?id=2234432616" target="_blank">
				<div class="requiredItem">[WOTC] Reaper Cannibal</div>
			</a>
		</div>
	`)

	got := parseWorkshopPageDependencies(page)
	want := []string{"1134256495", "2234432616"}
	if !slices.Equal(got, want) {
		t.Fatalf("expected dependencies %v, got %v", want, got)
	}
}

func TestWorkshopDependencyHydratorHydrateAddsPageDependenciesAndCachesThem(t *testing.T) {
	t.Parallel()

	statePath := t.TempDir()
	inventory := []domain.Mod{
		{
			ID:         "raider.collectors",
			WorkshopID: "2023889038",
			Source:     domain.ModSource{Kind: domain.ModSourceWorkshop},
		},
		{ID: "reaper.cannibal", WorkshopID: "2234432616", Source: domain.ModSource{Kind: domain.ModSourceWorkshop}},
	}
	catalog := []domain.WorkshopMod{{
		WorkshopID: "2023889038",
		Title:      "Raiders & Collectors",
	}}

	fetcher := &fakeWorkshopPageFetcher{
		pages: map[string][]byte{
			"2023889038": []byte(`
				<div class="requiredItemsContainer" id="RequiredItems">
					<a href="https://steamcommunity.com/workshop/filedetails/?id=2234432616"><div class="requiredItem">Cannibal</div></a>
				</div>
			`),
		},
	}
	hydrator := WorkshopDependencyHydrator{
		workshopState: newWorkshopInventoryStore(common.OSFS{}),
		pages:         fetcher,
	}

	hydratedMods, hydratedCatalog, warnings, err := hydrator.Hydrate(context.Background(), statePath, []string{"raider.collectors"}, inventory, catalog)
	if err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
	if !slices.Equal(fetcher.calls, []string{"2023889038", "2234432616"}) {
		t.Fatalf("expected dependency-closure fetch calls, got %v", fetcher.calls)
	}
	if len(hydratedMods[0].Dependencies) != 1 || hydratedMods[0].Dependencies[0].ID != "2234432616" || hydratedMods[0].Dependencies[0].Reason != "steam_workshop" {
		t.Fatalf("expected hydrated dependency on selected mod, got %#v", hydratedMods[0].Dependencies)
	}
	catalogByID := map[string]domain.WorkshopMod{}
	for _, item := range hydratedCatalog {
		catalogByID[item.WorkshopID] = item
	}
	if len(catalogByID["2023889038"].Dependencies) != 1 || catalogByID["2023889038"].Dependencies[0] != "2234432616" {
		t.Fatalf("expected catalog dependency cache, got %#v", hydratedCatalog)
	}

	cachedFetcher := &fakeWorkshopPageFetcher{}
	cachedHydrator := WorkshopDependencyHydrator{
		workshopState: newWorkshopInventoryStore(common.OSFS{}),
		pages:         cachedFetcher,
	}
	cachedMods, _, warnings, err := cachedHydrator.Hydrate(context.Background(), statePath, []string{"raider.collectors"}, inventory, catalog)
	if err != nil {
		t.Fatalf("hydrate from cache: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings from cache load, got %#v", warnings)
	}
	if len(cachedFetcher.calls) != 0 {
		t.Fatalf("expected cached hydrate to avoid fetches, got %v", cachedFetcher.calls)
	}
	if len(cachedMods[0].Dependencies) != 1 || cachedMods[0].Dependencies[0].ID != "2234432616" {
		t.Fatalf("expected cached dependency, got %#v", cachedMods[0].Dependencies)
	}
}

func TestWorkshopDependencyHydratorHydrateResolvesDependencyClosureFirst(t *testing.T) {
	t.Parallel()

	statePath := t.TempDir()
	inventory := []domain.Mod{
		{
			ID:         "top.mod",
			WorkshopID: "100",
			Source:     domain.ModSource{Kind: domain.ModSourceWorkshop},
		},
		{
			ID:         "dep.one",
			WorkshopID: "200",
			Source:     domain.ModSource{Kind: domain.ModSourceWorkshop},
		},
		{
			ID:         "dep.two",
			WorkshopID: "300",
			Source:     domain.ModSource{Kind: domain.ModSourceWorkshop},
		},
	}
	catalog := []domain.WorkshopMod{{
		WorkshopID: "100",
		Title:      "Top Mod",
	}, {
		WorkshopID: "200",
		Title:      "Dependency One",
	}, {
		WorkshopID: "300",
		Title:      "Dependency Two",
	}}

	fetcher := &fakeWorkshopPageFetcher{
		pages: map[string][]byte{
			"100": []byte(`
				<div class="requiredItemsContainer" id="RequiredItems">
					<a href="https://steamcommunity.com/workshop/filedetails/?id=200"><div class="requiredItem">Dependency One</div></a>
				</div>
			`),
			"200": []byte(`
				<div class="requiredItemsContainer" id="RequiredItems">
					<a href="https://steamcommunity.com/workshop/filedetails/?id=300"><div class="requiredItem">Dependency Two</div></a>
				</div>
			`),
			"300": []byte(`
				<div class="requiredItemsContainer" id="RequiredItems"></div>
			`),
		},
	}
	hydrator := WorkshopDependencyHydrator{
		workshopState: newWorkshopInventoryStore(common.OSFS{}),
		pages:         fetcher,
	}

	hydratedMods, hydratedCatalog, warnings, err := hydrator.Hydrate(context.Background(), statePath, []string{"top.mod"}, inventory, catalog)
	if err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("expected no warnings, got %#v", warnings)
	}
	if !slices.Equal(fetcher.calls, []string{"100", "200", "300"}) {
		t.Fatalf("expected dependency-closure fetch order, got %v", fetcher.calls)
	}

	modByID := map[string]domain.Mod{}
	for _, mod := range hydratedMods {
		modByID[mod.ID] = mod
	}
	if len(modByID["top.mod"].Dependencies) != 1 || modByID["top.mod"].Dependencies[0].ID != "200" {
		t.Fatalf("expected top.mod -> 200, got %#v", modByID["top.mod"].Dependencies)
	}
	if len(modByID["dep.one"].Dependencies) != 1 || modByID["dep.one"].Dependencies[0].ID != "300" {
		t.Fatalf("expected dep.one -> 300, got %#v", modByID["dep.one"].Dependencies)
	}

	catalogByID := map[string]domain.WorkshopMod{}
	for _, item := range hydratedCatalog {
		catalogByID[item.WorkshopID] = item
	}
	if len(catalogByID["200"].Dependencies) != 1 || catalogByID["200"].Dependencies[0] != "300" {
		t.Fatalf("expected cached transitive dependency, got %#v", catalogByID["200"])
	}
}

type fakeWorkshopPageFetcher struct {
	pages map[string][]byte
	calls []string
	errs  map[string]error
}

func (f *fakeWorkshopPageFetcher) Fetch(_ context.Context, workshopID string) ([]byte, error) {
	f.calls = append(f.calls, workshopID)
	if err := f.errs[workshopID]; err != nil {
		return nil, err
	}
	return f.pages[workshopID], nil
}

func TestWorkshopDependencyHydratorHydrateCachesRateLimitCooldown(t *testing.T) {
	t.Parallel()

	statePath := t.TempDir()
	inventory := []domain.Mod{{
		ID:         "raider.collectors",
		WorkshopID: "2023889038",
		Source:     domain.ModSource{Kind: domain.ModSourceWorkshop},
	}}
	catalog := []domain.WorkshopMod{{
		WorkshopID: "2023889038",
		Title:      "Raiders & Collectors",
	}}

	fetcher := &fakeWorkshopPageFetcher{
		errs: map[string]error{
			"2023889038": workshopPageFetchError{StatusCode: 429},
		},
	}
	hydrator := WorkshopDependencyHydrator{
		workshopState: newWorkshopInventoryStore(common.OSFS{}),
		pages:         fetcher,
	}

	_, _, warnings, err := hydrator.Hydrate(context.Background(), statePath, []string{"raider.collectors"}, inventory, catalog)
	if err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if len(fetcher.calls) != 1 {
		t.Fatalf("expected one fetch call, got %v", fetcher.calls)
	}
	if !hasWarningCode(warnings, "workshop_page_rate_limited") {
		t.Fatalf("expected rate limit warning, got %#v", warnings)
	}

	cachedFetcher := &fakeWorkshopPageFetcher{
		errs: map[string]error{
			"2023889038": errors.New("should not be called during cooldown"),
		},
	}
	cachedHydrator := WorkshopDependencyHydrator{
		workshopState: newWorkshopInventoryStore(common.OSFS{}),
		pages:         cachedFetcher,
	}

	_, _, warnings, err = cachedHydrator.Hydrate(context.Background(), statePath, []string{"raider.collectors"}, inventory, catalog)
	if err != nil {
		t.Fatalf("hydrate during cooldown: %v", err)
	}
	if len(cachedFetcher.calls) != 0 {
		t.Fatalf("expected no fetch calls during cooldown, got %v", cachedFetcher.calls)
	}
	if !hasWarningCode(warnings, "workshop_page_rate_limited") {
		t.Fatalf("expected cached cooldown warning, got %#v", warnings)
	}

	state, err := newWorkshopInventoryStore(common.OSFS{}).LoadCatalogState(statePath)
	if err != nil {
		t.Fatalf("load catalog state: %v", err)
	}
	if state.DependencyCooldownUntil.IsZero() || !state.DependencyCooldownUntil.After(time.Now().UTC()) {
		t.Fatalf("expected future cooldown timestamp, got %#v", state.DependencyCooldownUntil)
	}
}

func hasWarningCode(warnings []domain.ScanWarning, code string) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}
