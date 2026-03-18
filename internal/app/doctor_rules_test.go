package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestDoctorRuntimeCorrelationFlagsMissingCommunityHighlander(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	consumerRoot := filepath.Join(root, "consumer")
	if err := os.MkdirAll(filepath.Join(consumerRoot, "Src"), 0o755); err != nil {
		t.Fatalf("mkdir consumer: %v", err)
	}
	if err := os.WriteFile(filepath.Join(consumerRoot, "Src", "Example.uc"), []byte("class'X2LootTableManager'.static.AddEntryStatic('Table', Entry, false);"), 0o644); err != nil {
		t.Fatalf("write consumer: %v", err)
	}

	warnings, checks, diagnoses := doctorRuntimeCorrelation(common.OSFS{}, []domain.Mod{{
		ID:   "XCOM2RPGOverhaul",
		Path: consumerRoot,
	}}, nil)

	if len(warnings) != 1 || warnings[0].Code != "community_highlander_required" {
		t.Fatalf("expected missing provider warning, got %#v", warnings)
	}
	if len(checks) != 1 || checks[0].Severity != domain.WarningSeverityError {
		t.Fatalf("expected missing provider check, got %#v", checks)
	}
	if len(diagnoses) != 1 || diagnoses[0].Code != "community_highlander_required" {
		t.Fatalf("expected missing provider diagnosis, got %#v", diagnoses)
	}
}

func TestDoctorRuntimeCorrelationFlagsAddEntryStaticCrashAgainstProviderAndConsumer(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	consumerRoot := filepath.Join(root, "consumer")
	providerRoot := filepath.Join(root, "provider")
	for _, dir := range []string{filepath.Join(consumerRoot, "Src"), providerRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(consumerRoot, "Src", "Example.uc"), []byte("class'X2LootTableManager'.static.AddEntryStatic('Table', Entry, false);"), 0o644); err != nil {
		t.Fatalf("write consumer: %v", err)
	}

	warnings, checks, diagnoses := doctorRuntimeCorrelation(common.OSFS{}, []domain.Mod{
		{ID: "XCOM2RPGOverhaul", Path: consumerRoot},
		{ID: "X2WOTCCommunityHighlander", WorkshopID: "1134256495", Path: providerRoot},
	}, []domain.DoctorLog{{
		Kind:       "crash-log",
		Path:       "/logs/crash.log",
		Highlights: []string{"Failed to find function AddEntryStatic in X2LootTableManager XComGame.Default__X2LootTableManager"},
	}})

	if len(warnings) != 2 {
		t.Fatalf("expected provider and consumer warnings, got %#v", warnings)
	}
	if warnings[0].Code != "community_highlander_runtime_mismatch" || warnings[1].Code != "community_highlander_runtime_mismatch" {
		t.Fatalf("expected runtime mismatch warnings, got %#v", warnings)
	}
	if len(checks) != 1 || checks[0].Name != "community_highlander_addentrystatic" {
		t.Fatalf("expected runtime correlation check, got %#v", checks)
	}
	if len(diagnoses) != 1 || diagnoses[0].Code != "community_highlander_runtime_mismatch" {
		t.Fatalf("expected runtime mismatch diagnosis, got %#v", diagnoses)
	}
	if len(diagnoses[0].LikelyMods) != 1 || diagnoses[0].LikelyMods[0].ID != "X2WOTCCommunityHighlander" {
		t.Fatalf("expected likely culprit provider, got %#v", diagnoses[0].LikelyMods)
	}
	if len(diagnoses[0].AffectedMods) != 1 || diagnoses[0].AffectedMods[0].ID != "XCOM2RPGOverhaul" {
		t.Fatalf("expected affected consumer, got %#v", diagnoses[0].AffectedMods)
	}
}
