package mods

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/david-torres/dml/internal/domain"
)

type Parser struct{}

func (Parser) ParseFile(path string, data []byte, source domain.ModSource) (domain.Mod, []domain.ScanWarning) {
	mod := domain.Mod{
		Path:   filepath.Dir(path),
		Source: source,
	}

	var warnings []domain.ScanWarning
	section := ""
	continueDescription := false

	for _, rawLine := range strings.Split(string(data), "\n") {
		line := cleanMetadataLine(rawLine)
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = normalizeSection(line)
			continueDescription = false
			continue
		}

		if continueDescription && !strings.Contains(line, "=") {
			key, _, ok := splitMetadataAssignment(line)
			if !ok || !isDescriptionTerminatorKey(normalizeKey(key)) {
				mod.Description = appendMetadataContinuation(mod.Description, line)
				continue
			}
		}

		key, value, ok := splitMetadataAssignment(line)
		if !ok {
			if continueDescription {
				mod.Description = appendMetadataContinuation(mod.Description, line)
				continue
			}
			warnings = append(warnings, domain.ScanWarning{
				Code:     "malformed_metadata_line",
				Severity: domain.WarningSeverityWarning,
				Message:  "metadata line is not a key=value pair",
				Path:     path,
			})
			continue
		}

		key = normalizeKey(key)

		if continueDescription && !isKnownMetadataKey(key) {
			mod.Description = appendMetadataContinuation(mod.Description, line)
			continue
		}

		value = strings.Trim(strings.TrimSpace(value), "\"")
		if value == "" {
			continue
		}

		if section != "" && !isModSection(section) {
			continueDescription = false
			continue
		}

		continueDescription = false
		switch {
		case isIDKey(key):
			if mod.ID == "" {
				mod.ID = value
			}
		case isDisplayNameKey(key):
			if mod.DisplayName == "" {
				mod.DisplayName = value
			}
		case isDescriptionKey(key):
			mod.Description = value
			continueDescription = true
		case isWorkshopIDKey(key):
			mod.WorkshopID = value
		case isVersionKey(key):
			mod.Version = value
		case isDependencyKey(key):
			mod.Dependencies = append(mod.Dependencies, parseDependencyValues(value)...)
		case isConflictKey(key):
			mod.Conflicts = append(mod.Conflicts, parseConflictValues(value)...)
		case isTagKey(key):
			mod.Tags = append(mod.Tags, splitList(value)...)
		default:
		}
	}

	mod.MetadataFile = path
	if mod.ID == "" {
		mod.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		warnings = append(warnings, domain.ScanWarning{
			Code:     "missing_mod_id",
			Severity: domain.WarningSeverityWarning,
			Message:  "metadata did not declare a mod id; using file name fallback",
			Path:     path,
			ModID:    mod.ID,
		})
	}
	if mod.DisplayName == "" {
		mod.DisplayName = mod.ID
	}

	mod.Tags = uniqStrings(mod.Tags)
	mod.Dependencies = uniqDependencies(mod.Dependencies)
	mod.Conflicts = uniqConflicts(mod.Conflicts)
	mod.ParseWarnings = warnings

	return mod, warnings
}

func appendMetadataContinuation(current, line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return current
	}
	if current == "" {
		return line
	}
	return current + "\n" + line
}

func cleanMetadataLine(raw string) string {
	line := strings.TrimSpace(raw)
	line = strings.TrimPrefix(line, "\uFEFF")
	if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
		return ""
	}

	if index := strings.Index(line, "//"); index >= 0 {
		line = strings.TrimSpace(line[:index])
	}
	return line
}

func splitMetadataAssignment(line string) (string, string, bool) {
	if key, value, ok := strings.Cut(line, "="); ok {
		return key, value, true
	}
	if key, value, ok := strings.Cut(line, ":"); ok {
		return key, value, true
	}
	return "", "", false
}

func normalizeKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	key = strings.ReplaceAll(key, " ", "")
	key = strings.ReplaceAll(key, "_", "")
	return key
}

func normalizeSection(raw string) string {
	return normalizeKey(strings.Trim(raw, "[] \t"))
}

func isModSection(section string) bool {
	return section == "mod" || section == "metadata" || section == "modmetadata"
}

func isIDKey(key string) bool {
	return key == "id" || key == "modid" || key == "internalname" || key == "name"
}

func isDisplayNameKey(key string) bool {
	return key == "title" || key == "displayname" || key == "friendlyname" || key == "modname"
}

func isDescriptionKey(key string) bool {
	return key == "description" || key == "summary"
}

func isWorkshopIDKey(key string) bool {
	return key == "publishedfileid" || key == "steamworkshopid" || key == "steamid"
}

func isVersionKey(key string) bool {
	return key == "version" || key == "modversion"
}

func isDependencyKey(key string) bool {
	if key == "requiresxpack" {
		return false
	}
	return strings.HasPrefix(key, "requires") ||
		strings.HasPrefix(key, "require") ||
		strings.HasPrefix(key, "dependency") ||
		strings.HasPrefix(key, "depends") ||
		strings.HasPrefix(key, "requiredmods") ||
		strings.HasPrefix(key, "requiredmodids") ||
		strings.HasPrefix(key, "optionaldependencies") ||
		strings.HasPrefix(key, "softrequiredmods")
}

func isConflictKey(key string) bool {
	return strings.HasPrefix(key, "conflict") ||
		strings.HasPrefix(key, "incompatible") ||
		strings.HasPrefix(key, "incompatiblemods") ||
		strings.HasPrefix(key, "excludes")
}

func isTagKey(key string) bool {
	return key == "tag" ||
		key == "tags" ||
		key == "category" ||
		key == "categories" ||
		strings.HasPrefix(key, "tags[") ||
		strings.HasPrefix(key, "tag[")
}

func isKnownMetadataKey(key string) bool {
	return isIDKey(key) ||
		isDisplayNameKey(key) ||
		isDescriptionKey(key) ||
		isWorkshopIDKey(key) ||
		isVersionKey(key) ||
		isDependencyKey(key) ||
		isConflictKey(key) ||
		isTagKey(key)
}

func isDescriptionTerminatorKey(key string) bool {
	return isWorkshopIDKey(key) ||
		isVersionKey(key) ||
		isDependencyKey(key) ||
		isConflictKey(key) ||
		isTagKey(key)
}

func parseDependencyValues(raw string) []domain.ModDependency {
	values := splitList(raw)
	deps := make([]domain.ModDependency, 0, len(values))
	for _, value := range values {
		dep, ok := normalizeDependency(value)
		if ok {
			deps = append(deps, dep)
		}
	}
	return deps
}

func parseConflictValues(raw string) []domain.ModConflict {
	values := splitList(raw)
	conflicts := make([]domain.ModConflict, 0, len(values))
	for _, value := range values {
		conflicts = append(conflicts, domain.ModConflict{ID: value})
	}
	return conflicts
}

func splitList(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		value := strings.TrimSpace(strings.Trim(field, "\""))
		if value != "" {
			out = append(out, value)
		}
	}
	if len(out) == 0 {
		value := strings.TrimSpace(strings.Trim(raw, "\""))
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func normalizeDependency(raw string) (domain.ModDependency, bool) {
	value := strings.TrimSpace(strings.Trim(raw, "\""))
	if value == "" {
		return domain.ModDependency{}, false
	}

	dep := domain.ModDependency{}
	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(lower, "optional:"):
		dep.Optional = true
		value = strings.TrimSpace(value[len("optional:"):])
	case strings.HasPrefix(lower, "optional "):
		dep.Optional = true
		value = strings.TrimSpace(value[len("optional "):])
	}

	if strings.HasSuffix(value, "?") {
		dep.Optional = true
		value = strings.TrimSpace(strings.TrimSuffix(value, "?"))
	}

	if strings.HasSuffix(strings.ToLower(value), "(optional)") {
		dep.Optional = true
		value = strings.TrimSpace(value[:len(value)-len("(optional)")])
	}

	if value == "" {
		return domain.ModDependency{}, false
	}

	dep.ID = value
	return dep, true
}

func uniqStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	slices.Sort(out)
	return out
}

func uniqDependencies(values []domain.ModDependency) []domain.ModDependency {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]domain.ModDependency, 0, len(values))
	for _, value := range values {
		if value.ID == "" {
			continue
		}
		if _, ok := seen[value.ID]; ok {
			continue
		}
		seen[value.ID] = struct{}{}
		out = append(out, value)
	}
	slices.SortFunc(out, func(a, b domain.ModDependency) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func uniqConflicts(values []domain.ModConflict) []domain.ModConflict {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]domain.ModConflict, 0, len(values))
	for _, value := range values {
		if value.ID == "" {
			continue
		}
		if _, ok := seen[value.ID]; ok {
			continue
		}
		seen[value.ID] = struct{}{}
		out = append(out, value)
	}
	slices.SortFunc(out, func(a, b domain.ModConflict) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}
