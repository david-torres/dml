package configedit

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/david-torres/dml/internal/domain"
)

func (m Manager) ReadActiveMods(_ context.Context, install domain.GameInstall) (domain.ActiveModsReadResult, error) {
	paths := []string{modOptionsPath(install), defaultModOptionsPath(install)}
	seenSources := map[string]struct{}{}
	seenMods := map[string]struct{}{}
	result := domain.ActiveModsReadResult{
		ModIDs:  make([]string, 0),
		Sources: make([]string, 0, len(paths)),
	}

	for _, path := range paths {
		cleaned := filepath.Clean(path)
		if _, ok := seenSources[cleaned]; ok {
			continue
		}
		seenSources[cleaned] = struct{}{}

		data, err := m.readOptionalFile(cleaned)
		if err != nil {
			return domain.ActiveModsReadResult{}, err
		}
		if data == nil {
			result.Warnings = append(result.Warnings, domain.ScanWarning{
				Code:     "active_mods_config_missing",
				Severity: domain.WarningSeverityWarning,
				Message:  fmt.Sprintf("active mod config file was not found: %s", cleaned),
				Path:     cleaned,
			})
			continue
		}

		result.Sources = append(result.Sources, cleaned)
		mods, warnings := parseActiveModsFile(cleaned, data)
		result.Warnings = append(result.Warnings, warnings...)
		for _, modID := range mods {
			if _, ok := seenMods[modID]; ok {
				continue
			}
			seenMods[modID] = struct{}{}
			result.ModIDs = append(result.ModIDs, modID)
		}
	}

	return result, nil
}

func parseActiveModsFile(path string, data []byte) ([]string, []domain.ScanWarning) {
	var (
		mods     []string
		warnings []domain.ScanWarning
		section  string
	)

	for lineNumber, rawLine := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := cleanINIImportLine(rawLine)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				warnings = append(warnings, malformedActiveModsLineWarning(path, lineNumber+1, "section header is not closed"))
				continue
			}
			section = normalizeININame(strings.Trim(line, "[] \t"))
			continue
		}

		if section != "engine.xcommodoptions" {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			warnings = append(warnings, malformedActiveModsLineWarning(path, lineNumber+1, "line is not a key=value pair"))
			continue
		}
		if normalizeININame(key) != "activemods" {
			continue
		}

		modID := strings.Trim(strings.TrimSpace(value), "\"")
		if modID == "" {
			warnings = append(warnings, malformedActiveModsLineWarning(path, lineNumber+1, "ActiveMods entry is empty"))
			continue
		}
		mods = append(mods, modID)
	}

	return mods, warnings
}

func cleanINIImportLine(raw string) string {
	line := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
		return ""
	}
	if index := strings.Index(line, "//"); index == 0 {
		return ""
	}
	return line
}

func normalizeININame(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func malformedActiveModsLineWarning(path string, lineNumber int, message string) domain.ScanWarning {
	return domain.ScanWarning{
		Code:     "active_mods_config_malformed",
		Severity: domain.WarningSeverityWarning,
		Message:  fmt.Sprintf("line %d: %s", lineNumber, message),
		Path:     path,
	}
}

func defaultModOptionsPath(install domain.GameInstall) string {
	return filepath.Join(defaultConfigRoot(install), "DefaultModOptions.ini")
}

func defaultConfigRoot(install domain.GameInstall) string {
	if install.Variant == domain.GameVariantWOTC {
		return filepath.Join(install.Root, "XCom2-WarOfTheChosen", "XComGame", "Config")
	}
	return filepath.Join(install.Root, "XComGame", "Config")
}
