package app

import (
	"context"

	"github.com/david-torres/dml/internal/domain"
)

type PathDetector interface {
	Detect(context.Context) (domain.DetectionResult, error)
}

type ModScanner interface {
	Scan(context.Context, domain.DetectionResult) (domain.ScanResult, error)
}

type ProfileStore interface {
	List(context.Context) ([]domain.Profile, error)
	Load(context.Context, string) (domain.Profile, error)
	Create(context.Context, domain.Profile) (domain.Profile, error)
	Save(context.Context, domain.Profile) (domain.Profile, error)
	Delete(context.Context, string) error
	Validate(context.Context, domain.Profile) []domain.ScanWarning
}

type ConfigWriter interface {
	Preview(context.Context, domain.GameInstall, domain.Profile, []domain.Mod) ([]domain.ConfigWritePreview, []domain.ScanWarning, error)
	Apply(context.Context, domain.GameInstall, domain.Profile, []domain.Mod) (domain.ConfigApplyResult, error)
	Rollback(context.Context, string) (domain.ConfigRollbackResult, error)
	ListModConfigFiles(context.Context, domain.Mod) ([]domain.ModConfigFile, error)
	ReadModConfig(context.Context, domain.Mod, string) (domain.ModConfigReadResult, error)
	SaveModConfigOverride(context.Context, domain.Mod, string, string) (domain.ModConfigWriteResult, error)
	ApplyModConfigOverride(context.Context, domain.Mod, string) (domain.ModConfigWriteResult, error)
	RemoveModConfigOverride(context.Context, domain.Mod, string) (domain.ModConfigWriteResult, error)
}

type ActiveModImporter interface {
	ReadActiveMods(context.Context, domain.GameInstall) (domain.ActiveModsReadResult, error)
}

type LaunchPlanner interface {
	Plan(context.Context, domain.GameInstall, domain.Profile, []domain.Mod, []domain.WorkshopMod, bool) (domain.LaunchPlan, error)
}

type LaunchExecutor interface {
	Execute(context.Context, domain.LaunchPlan) (domain.LaunchExecutionResult, error)
}

type WorkshopDependencyResolver interface {
	Hydrate(context.Context, string, []string, []domain.Mod, []domain.WorkshopMod) ([]domain.Mod, []domain.WorkshopMod, []domain.ScanWarning, error)
}
