package app

import (
	"context"
	"path/filepath"

	"github.com/david-torres/dml/internal/compat"
	"github.com/david-torres/dml/internal/configedit"
	"github.com/david-torres/dml/internal/detect"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/launch"
	"github.com/david-torres/dml/internal/mods"
	"github.com/david-torres/dml/internal/platform/common"
	platformlinux "github.com/david-torres/dml/internal/platform/linux"
	profilestore "github.com/david-torres/dml/internal/profiles"
)

type Dashboard struct {
	Detected        domain.DetectionResult
	Scan            domain.ScanResult
	Profiles        []domain.Profile
	SelectedProfile string
	Profile         *domain.Profile
	Plan            *domain.LaunchPlan
}

func NewDefaultService(fs common.FS) (*Service, string, error) {
	stateDir, err := platformlinux.XDGStateDir(fs)
	if err != nil {
		return nil, "", err
	}

	profileDir := filepath.Join(stateDir, "profiles")
	backupDir := filepath.Join(stateDir, "backups")
	configManager := configedit.NewManager(fs, backupDir)
	service := NewService(
		detect.NewDetector(fs),
		mods.NewScanner(fs),
		profilestore.NewFileStore(fs, profileDir),
		configManager,
		configManager,
		launch.NewPlanner(configManager, compat.Analyzer{}),
		launch.NewExecutor(common.OSCommandRunner{}),
	)
	service.fs = fs
	return service, profileDir, nil
}

func (s *Service) Dashboard(ctx context.Context, profilePath string) (Dashboard, error) {
	if s.detector == nil || s.scanner == nil {
		return Dashboard{}, nil
	}

	detected, err := s.detector.Detect(ctx)
	if err != nil {
		return Dashboard{}, err
	}

	scan, err := s.scanner.Scan(ctx, detected)
	if err != nil {
		return Dashboard{}, err
	}

	dashboard := Dashboard{
		Detected: detected,
		Scan:     scan,
	}

	if s.profiles == nil || s.launchPlanner == nil {
		return dashboard, nil
	}

	profiles, err := s.profiles.List(ctx)
	if err == nil {
		dashboard.Profiles = profiles
	}

	var profile domain.Profile
	if profilePath != "" {
		profile, err = s.profiles.Load(ctx, profilePath)
		if err != nil {
			return dashboard, err
		}
	} else {
		if len(dashboard.Profiles) > 0 {
			profile = dashboard.Profiles[0]
		}
	}

	if profile.Name == "" {
		return dashboard, nil
	}

	dashboard.SelectedProfile = profile.Path
	dashboard.Profile = &profile
	plan, err := s.Plan(ctx, profile.Path, true)
	if err != nil {
		return dashboard, nil
	}
	dashboard.Plan = &plan

	return dashboard, nil
}
