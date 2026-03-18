package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/launchargs"
	"github.com/david-torres/dml/internal/platform/common"
)

type FileStore struct {
	fs      common.FS
	rootDir string
}

func NewFileStore(fs common.FS, rootDir string) FileStore {
	return FileStore{
		fs:      fs,
		rootDir: rootDir,
	}
}

func (s FileStore) List(_ context.Context) ([]domain.Profile, error) {
	entries, err := s.fs.ReadDir(s.rootDir)
	if err != nil {
		return nil, nil
	}

	var profiles []domain.Profile
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		profile, err := s.Load(context.Background(), filepath.Join(s.rootDir, entry.Name()))
		if err != nil {
			continue
		}
		profiles = append(profiles, profile)
	}

	slices.SortFunc(profiles, func(a, b domain.Profile) int {
		return compareStrings(a.Name, b.Name)
	})
	return profiles, nil
}

func (s FileStore) Load(_ context.Context, path string) (domain.Profile, error) {
	data, err := s.fs.ReadFile(path)
	if err != nil {
		return domain.Profile{}, err
	}

	var profile domain.Profile
	if err := json.Unmarshal(data, &profile); err != nil {
		return domain.Profile{}, fmt.Errorf("parse profile %s: %w", path, err)
	}

	profile.Path = path
	return profile, nil
}

func (s FileStore) Create(ctx context.Context, profile domain.Profile) (domain.Profile, error) {
	if profile.Name == "" {
		return domain.Profile{}, errors.New("profile name is required")
	}

	target := profile.Path
	if target == "" {
		target = filepath.Join(s.rootDir, profileFilename(profile.Name)+".json")
	}

	if _, err := s.fs.Stat(target); err == nil {
		return domain.Profile{}, fmt.Errorf("profile already exists at %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return domain.Profile{}, err
	}

	profile.Path = target
	return s.Save(ctx, profile)
}

func (s FileStore) Save(_ context.Context, profile domain.Profile) (domain.Profile, error) {
	target := profile.Path
	if target == "" {
		if profile.Name == "" {
			return domain.Profile{}, errors.New("profile name is required when path is empty")
		}
		target = filepath.Join(s.rootDir, profileFilename(profile.Name)+".json")
	}

	if err := s.fs.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return domain.Profile{}, err
	}

	body, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return domain.Profile{}, err
	}

	body = append(body, '\n')
	if err := s.fs.WriteFile(target, body, 0o644); err != nil {
		return domain.Profile{}, err
	}

	profile.Path = target
	return profile, nil
}

func (s FileStore) Delete(_ context.Context, path string) error {
	if path == "" {
		return errors.New("profile path is required")
	}

	if err := s.fs.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("profile does not exist at %s", path)
		}
		return err
	}
	return nil
}

func (s FileStore) Validate(_ context.Context, profile domain.Profile) []domain.ScanWarning {
	var warnings []domain.ScanWarning
	if profile.Name == "" {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "profile_name_required",
			Severity: domain.WarningSeverityError,
			Message:  "profile name is required",
			Path:     profile.Path,
		})
	}

	if profile.Game != domain.GameVariantXCOM2 && profile.Game != domain.GameVariantWOTC {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "profile_game_invalid",
			Severity: domain.WarningSeverityError,
			Message:  "profile game must be xcom2 or wotc",
			Path:     profile.Path,
		})
	}

	if profile.PreferredRuntime != "" &&
		profile.PreferredRuntime != domain.RuntimeLinuxNative &&
		profile.PreferredRuntime != domain.RuntimeProton {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "profile_runtime_invalid",
			Severity: domain.WarningSeverityError,
			Message:  "preferred runtime must be linux-native or proton",
			Path:     profile.Path,
		})
	}

	seen := map[string]struct{}{}
	for _, modID := range profile.EnabledModIDs {
		if modID == "" {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_mod_id_empty",
				Severity: domain.WarningSeverityError,
				Message:  "enabled mod ids may not be empty",
				Path:     profile.Path,
			})
			continue
		}
		if _, ok := seen[modID]; ok {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_mod_duplicate",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("mod id %q is listed more than once", modID),
				Path:     profile.Path,
				ModID:    modID,
			})
			continue
		}
		seen[modID] = struct{}{}
	}

	seenDisabled := map[string]struct{}{}
	for _, modID := range profile.DisabledModIDs {
		if modID == "" {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_disabled_mod_id_empty",
				Severity: domain.WarningSeverityError,
				Message:  "disabled mod ids may not be empty",
				Path:     profile.Path,
			})
			continue
		}
		if _, ok := seenDisabled[modID]; ok {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_disabled_mod_duplicate",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("disabled mod id %q is listed more than once", modID),
				Path:     profile.Path,
				ModID:    modID,
			})
			continue
		}
		seenDisabled[modID] = struct{}{}
		if _, ok := seen[modID]; ok {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_mod_override_conflict",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("mod id %q is listed in both enabledModIds and disabledModIds", modID),
				Path:     profile.Path,
				ModID:    modID,
			})
		}
	}

	seenArgs := map[string]struct{}{}
	for _, arg := range profile.LaunchArguments {
		trimmed := strings.TrimSpace(arg)
		if trimmed == "" {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_launch_argument_empty",
				Severity: domain.WarningSeverityError,
				Message:  "launch arguments may not be empty",
				Path:     profile.Path,
			})
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seenArgs[key]; ok {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_launch_argument_duplicate",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("launch argument %q is listed more than once", trimmed),
				Path:     profile.Path,
			})
			continue
		}
		seenArgs[key] = struct{}{}
	}

	seenPresets := map[string]struct{}{}
	for _, preset := range profile.LaunchPresets {
		name := strings.TrimSpace(preset)
		if name == "" {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_launch_preset_empty",
				Severity: domain.WarningSeverityError,
				Message:  "launch presets may not be empty",
				Path:     profile.Path,
			})
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seenPresets[key]; ok {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_launch_preset_duplicate",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("launch preset %q is listed more than once", name),
				Path:     profile.Path,
			})
			continue
		}
		seenPresets[key] = struct{}{}
		if !launchargs.IsKnownPreset(name) {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "profile_launch_preset_unknown",
				Severity: domain.WarningSeverityError,
				Message:  fmt.Sprintf("launch preset %q is not supported", name),
				Path:     profile.Path,
			})
		}
	}

	return warnings
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

var invalidProfileFilenameChars = regexp.MustCompile(`[^a-z0-9._-]+`)

func profileFilename(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, " ", "-")
	name = invalidProfileFilenameChars.ReplaceAllString(name, "-")
	name = strings.Trim(name, "-.")
	if name == "" {
		return "profile"
	}
	return name
}
