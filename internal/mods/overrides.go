package mods

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

var (
	classOverridePattern   = regexp.MustCompile(`(?i)^\+?ModClassOverrides=\(BaseGameClass="([^"]+)",ModClass="([^"]+)"\)`)
	screenClassPattern     = regexp.MustCompile(`(?i)^\s*ScreenClass\s*=\s*(?:class')?([a-z_][a-z0-9_]*)`)
	whitespaceStripPattern = regexp.MustCompile(`\s+`)
)

func discoverRuntimeOverrides(fs common.FS, modPath string) ([]domain.ModRuntimeOverride, []domain.ScanWarning) {
	var overrides []domain.ModRuntimeOverride
	var warnings []domain.ScanWarning

	configRoot := filepath.Join(modPath, "Config")
	configFiles, configWarnings := findFiles(fs, configRoot, func(path string) bool {
		return strings.EqualFold(filepath.Base(path), "XComEngine.ini")
	})
	warnings = append(warnings, configWarnings...)
	for _, path := range configFiles {
		data, err := fs.ReadFile(path)
		if err != nil {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "runtime_override_read_failed",
				Severity: domain.WarningSeverityInfo,
				Message:  err.Error(),
				Path:     path,
			})
			continue
		}
		overrides = append(overrides, parseClassOverrides(path, data)...)
	}

	sourceRoot := filepath.Join(modPath, "Src")
	sourceFiles, sourceWarnings := findFiles(fs, sourceRoot, func(path string) bool {
		return strings.EqualFold(filepath.Ext(path), ".uc")
	})
	warnings = append(warnings, sourceWarnings...)
	for _, path := range sourceFiles {
		if isBundledGameSource(path) {
			continue
		}

		data, err := fs.ReadFile(path)
		if err != nil {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "runtime_override_read_failed",
				Severity: domain.WarningSeverityInfo,
				Message:  err.Error(),
				Path:     path,
			})
			continue
		}
		overrides = append(overrides, parseUIScreenListenerOverrides(path, data)...)
	}

	slices.SortFunc(overrides, func(a, b domain.ModRuntimeOverride) int {
		if cmp := strings.Compare(strings.ToLower(a.BaseClass), strings.ToLower(b.BaseClass)); cmp != 0 {
			return cmp
		}
		if cmp := strings.Compare(string(a.Kind), string(b.Kind)); cmp != 0 {
			return cmp
		}
		if cmp := strings.Compare(a.ModClass, b.ModClass); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.SourceFile, b.SourceFile)
	})

	return overrides, warnings
}

func parseClassOverrides(path string, data []byte) []domain.ModRuntimeOverride {
	var overrides []domain.ModRuntimeOverride

	for _, line := range strings.Split(string(data), "\n") {
		match := classOverridePattern.FindStringSubmatch(whitespaceStripPattern.ReplaceAllString(line, ""))
		if len(match) != 3 {
			continue
		}
		overrides = append(overrides, domain.ModRuntimeOverride{
			BaseClass:   match[1],
			ModClass:    match[2],
			Kind:        domain.ModRuntimeOverrideClass,
			SourceFile:  path,
			Declaration: strings.TrimSpace(line),
		})
	}

	return overrides
}

func parseUIScreenListenerOverrides(path string, data []byte) []domain.ModRuntimeOverride {
	var overrides []domain.ModRuntimeOverride
	modClass := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

	for _, line := range strings.Split(string(data), "\n") {
		match := screenClassPattern.FindStringSubmatch(line)
		if len(match) != 2 {
			continue
		}

		baseClass := match[1]
		if strings.EqualFold(baseClass, "none") {
			continue
		}

		overrides = append(overrides, domain.ModRuntimeOverride{
			BaseClass:   baseClass,
			ModClass:    modClass,
			Kind:        domain.ModRuntimeOverrideUIScreenListener,
			SourceFile:  path,
			Declaration: strings.TrimSpace(line),
		})
	}

	return overrides
}

func findFiles(fs common.FS, root string, match func(string) bool) ([]string, []domain.ScanWarning) {
	info, err := fs.Stat(root)
	if err != nil {
		return nil, nil
	}
	if !info.IsDir() {
		return nil, nil
	}

	var files []string
	var warnings []domain.ScanWarning
	stack := []string{root}

	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		entries, err := fs.ReadDir(dir)
		if err != nil {
			warnings = append(warnings, domain.ScanWarning{
				Code:     "runtime_override_scan_failed",
				Severity: domain.WarningSeverityInfo,
				Message:  err.Error(),
				Path:     dir,
			})
			continue
		}

		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				stack = append(stack, path)
				continue
			}
			if match(path) {
				files = append(files, path)
			}
		}
	}

	slices.Sort(files)
	return files, warnings
}

func isBundledGameSource(path string) bool {
	clean := strings.ToLower(filepath.ToSlash(path))
	return strings.Contains(clean, "/src/xcomgame/")
}
