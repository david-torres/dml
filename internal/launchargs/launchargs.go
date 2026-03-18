package launchargs

import (
	"slices"
	"strings"
)

type Preset struct {
	Name        string
	Description string
	Arguments   []string
}

var supportedPresets = []Preset{
	{Name: "review", Description: "show the final main menu quickly", Arguments: []string{"-review"}},
	{Name: "no-red-screens", Description: "suppress in-game redscreen popups", Arguments: []string{"-noRedScreens"}},
	{Name: "allow-console", Description: "enable the debug console", Arguments: []string{"-allowConsole"}},
	{Name: "regenerate-inis", Description: "regenerate config files on launch", Arguments: []string{"-regenerateinis"}},
	{Name: "skip-startup-movies", Description: "skip intro movies", Arguments: []string{"-noStartUpMovies"}},
}

func Presets() []Preset {
	return slices.Clone(supportedPresets)
}

func PresetNames() []string {
	names := make([]string, 0, len(supportedPresets))
	for _, preset := range supportedPresets {
		names = append(names, preset.Name)
	}
	return names
}

func IsKnownPreset(name string) bool {
	_, ok := presetByName(strings.TrimSpace(name))
	return ok
}

func Resolve(presets []string, explicit []string) ([]string, []string, []string) {
	var resolved []string
	var unknownPresets []string
	var invalidArguments []string
	seen := map[string]struct{}{}

	appendArgument := func(arg string) {
		key := strings.ToLower(strings.TrimSpace(arg))
		if key == "" {
			invalidArguments = append(invalidArguments, arg)
			return
		}
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		resolved = append(resolved, strings.TrimSpace(arg))
	}

	for _, name := range presets {
		preset, ok := presetByName(name)
		if !ok {
			unknownPresets = append(unknownPresets, strings.TrimSpace(name))
			continue
		}
		for _, arg := range preset.Arguments {
			appendArgument(arg)
		}
	}

	for _, arg := range explicit {
		appendArgument(arg)
	}

	return resolved, uniqNonEmpty(unknownPresets), invalidArguments
}

func presetByName(name string) (Preset, bool) {
	name = normalizePresetName(name)
	for _, preset := range supportedPresets {
		if preset.Name == name {
			return preset, true
		}
	}
	return Preset{}, false
}

func normalizePresetName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func uniqNonEmpty(values []string) []string {
	var out []string
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, value)
	}
	return out
}
