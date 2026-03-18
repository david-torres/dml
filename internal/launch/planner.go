package launch

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/david-torres/dml/internal/compat"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/launchargs"
)

type Planner struct {
	analyzer compat.Analyzer
	writer   previewer
}

type previewer interface {
	Preview(context.Context, domain.GameInstall, domain.Profile, []domain.Mod) ([]domain.ConfigWritePreview, []domain.ScanWarning, error)
}

func NewPlanner(writer previewer, analyzer compat.Analyzer) Planner {
	return Planner{
		analyzer: analyzer,
		writer:   writer,
	}
}

func (p Planner) Plan(ctx context.Context, install domain.GameInstall, profile domain.Profile, inventory []domain.Mod, workshopCatalog []domain.WorkshopMod, dryRun bool) (domain.LaunchPlan, error) {
	selected, missingDetails, warnings := p.analyzer.Resolve(profile, inventory, workshopCatalog)
	missing := missingIDs(missingDetails)
	arguments, argumentWarnings := resolveLaunchArguments(profile)
	warnings = append(warnings, argumentWarnings...)

	configPreview, configWarnings, err := p.writer.Preview(ctx, install, profile, selected)
	if err != nil {
		return domain.LaunchPlan{}, err
	}
	warnings = append(warnings, configWarnings...)

	if install.ExecutablePath == "" {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "missing_executable",
			Severity: domain.WarningSeverityWarning,
			Message:  "detected install does not include a resolved executable path",
			Path:     install.Root,
		})
	}

	command := []string{}
	environment := map[string]string{}
	switch install.Runtime {
	case domain.RuntimeProton:
		if install.Proton == nil {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "missing_proton_state",
				Severity: domain.WarningSeverityWarning,
				Message:  "proton install is missing compatdata metadata",
				Path:     install.Root,
			})
			break
		}
		environment["STEAM_COMPAT_DATA_PATH"] = install.Proton.CompatDataPath
		if install.Proton.ClientInstallPath != "" {
			environment["STEAM_COMPAT_CLIENT_INSTALL_PATH"] = install.Proton.ClientInstallPath
		} else {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "missing_steam_client_path",
				Severity: domain.WarningSeverityWarning,
				Message:  "proton install is missing the Steam client install path",
				Path:     install.Root,
			})
		}
		if install.SteamAppID != "" {
			environment["STEAM_COMPAT_APP_ID"] = install.SteamAppID
			environment["SteamAppId"] = install.SteamAppID
			environment["SteamGameId"] = install.SteamAppID
		}
		if install.Proton.ProtonPath == "" {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "missing_proton_binary",
				Severity: domain.WarningSeverityWarning,
				Message:  "proton runtime was detected but no proton executable was found in Steam common tools",
				Path:     install.Proton.CompatDataPath,
			})
			break
		}
		if install.ExecutablePath != "" {
			command = append(command, install.Proton.ProtonPath, "run", install.ExecutablePath)
			command = append(command, arguments...)
		}
	default:
		if install.ExecutablePath != "" {
			command = append(command, install.ExecutablePath)
			command = append(command, arguments...)
		}
	}

	return domain.LaunchPlan{
		Profile:        profile,
		GameInstall:    install,
		SelectedMods:   selected,
		MissingMods:    missing,
		MissingDetails: missingDetails,
		Arguments:      arguments,
		Command:        command,
		Environment:    emptyMapToNil(environment),
		WorkingDir:     resolveWorkingDir(install),
		DryRun:         dryRun,
		ConfigPreview:  configPreview,
		Warnings:       warnings,
	}, nil
}

func resolveLaunchArguments(profile domain.Profile) ([]string, []domain.ScanWarning) {
	arguments, unknownPresets, invalidArguments := launchargs.Resolve(profile.LaunchPresets, profile.LaunchArguments)
	var warnings []domain.ScanWarning

	for _, preset := range unknownPresets {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "unknown_launch_preset",
			Severity: domain.WarningSeverityWarning,
			Message:  fmt.Sprintf("profile launch preset %q is not recognized", preset),
			Path:     profile.Path,
		})
	}
	for _, arg := range invalidArguments {
		label := strings.TrimSpace(arg)
		if label == "" {
			label = "<empty>"
		}
		warnings = append(warnings, domain.ScanWarning{
			Code:     "invalid_launch_argument",
			Severity: domain.WarningSeverityWarning,
			Message:  fmt.Sprintf("profile launch argument %q is empty after trimming", label),
			Path:     profile.Path,
		})
	}

	return arguments, warnings
}

func emptyMapToNil(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	return values
}

func missingIDs(missing []domain.MissingMod) []string {
	if len(missing) == 0 {
		return nil
	}
	ids := make([]string, 0, len(missing))
	for _, item := range missing {
		ids = append(ids, item.ID)
	}
	return ids
}

func resolveWorkingDir(install domain.GameInstall) string {
	if install.ExecutablePath != "" {
		return filepath.Dir(install.ExecutablePath)
	}
	return install.Root
}
