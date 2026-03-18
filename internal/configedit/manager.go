package configedit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

type Manager struct {
	fs           common.FS
	backupRoot   string
	overrideRoot string
	now          func() time.Time
}

func NewManager(fs common.FS, backupRoot string) Manager {
	return Manager{
		fs:           fs,
		backupRoot:   backupRoot,
		overrideRoot: filepath.Join(filepath.Dir(backupRoot), "mod-overrides"),
		now:          time.Now,
	}
}

func (m Manager) Preview(_ context.Context, install domain.GameInstall, profile domain.Profile, selected []domain.Mod) ([]domain.ConfigWritePreview, []domain.ScanWarning, error) {
	previews := make([]domain.ConfigWritePreview, 0, 4)
	for _, path := range activeModConfigPathsForApply(install) {
		current, err := m.readOptionalFile(path)
		if err != nil {
			return nil, nil, err
		}
		previews = append(previews, domain.ConfigWritePreview{
			Path:    path,
			Content: rewriteModOptionsContent(string(current), profile, selected),
		})
	}

	engineCurrent, err := m.readOptionalFile(enginePath(install))
	if err != nil {
		return nil, nil, err
	}

	previews = append(previews, domain.ConfigWritePreview{
		Path:    enginePath(install),
		Content: rewriteEngineContent(string(engineCurrent), engineModRoots(install, selected)),
	})

	return previews, nil, nil
}

func rewriteModOptionsContent(existing string, profile domain.Profile, selected []domain.Mod) string {
	lines := strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines)+len(selected)+8)
	inManagedSection := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if isSectionHeader(trimmed) {
			if isManagedModOptionsSection(trimmed) {
				inManagedSection = true
				continue
			}
			inManagedSection = false
			out = append(out, line)
			continue
		}

		if inManagedSection {
			continue
		}
		out = append(out, line)
	}

	appendManagedModOptionsSections(&out, profile, selected)
	return strings.Join(trimTrailingBlankLines(out), "\n") + "\n"
}

func appendManagedModOptionsSections(lines *[]string, profile domain.Profile, selected []domain.Mod) {
	*lines = trimTrailingBlankLines(*lines)
	if len(*lines) > 0 {
		*lines = append(*lines, "")
	}

	*lines = append(*lines, "[Engine.XComModOptions]")
	for _, mod := range selected {
		*lines = append(*lines, fmt.Sprintf("ActiveMods=\"%s\"", mod.ID))
	}

	*lines = append(*lines, "")
	*lines = append(*lines, "[DML]")
	*lines = append(*lines, fmt.Sprintf("Profile=\"%s\"", profile.Name))
	*lines = append(*lines, fmt.Sprintf("Game=\"%s\"", profile.Game))

	if len(profile.Config) == 0 {
		return
	}

	*lines = append(*lines, "")
	*lines = append(*lines, "[DMLOverrides]")
	keys := make([]string, 0, len(profile.Config))
	for key := range profile.Config {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		*lines = append(*lines, fmt.Sprintf("%s=\"%s\"", key, profile.Config[key]))
	}
}

func isManagedModOptionsSection(line string) bool {
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "[engine.xcommodoptions]", "[dml]", "[dmloverrides]":
		return true
	default:
		return false
	}
}

func activeModConfigPathsForApply(install domain.GameInstall) []string {
	paths := []string{modOptionsPath(install)}
	if install.Runtime == domain.RuntimeProton {
		paths = append(paths, installModOptionsPath(install), defaultModOptionsPath(install))
	}

	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		cleaned := filepath.Clean(path)
		if _, ok := seen[cleaned]; ok {
			continue
		}
		seen[cleaned] = struct{}{}
		out = append(out, cleaned)
	}
	return out
}

func rewriteEngineContent(existing string, modRoots []string) string {
	lines := strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines)+len(modRoots)+4)
	inManagedSection := false
	wroteManagedSection := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if isSectionHeader(trimmed) {
			if inManagedSection {
				appendManagedEngineSection(&out, modRoots)
				wroteManagedSection = true
				inManagedSection = false
			}
			if strings.EqualFold(trimmed, "[Engine.DownloadableContentEnumerator]") {
				inManagedSection = true
				continue
			}
			out = append(out, line)
			continue
		}

		if inManagedSection || isModClassOverridesLine(trimmed) {
			continue
		}

		out = append(out, line)
	}

	if inManagedSection {
		appendManagedEngineSection(&out, modRoots)
		wroteManagedSection = true
	}
	if !wroteManagedSection {
		appendManagedEngineSection(&out, modRoots)
	}

	return strings.Join(trimTrailingBlankLines(out), "\n") + "\n"
}

func appendManagedEngineSection(lines *[]string, modRoots []string) {
	*lines = trimTrailingBlankLines(*lines)
	if len(*lines) > 0 {
		*lines = append(*lines, "")
	}
	*lines = append(*lines, "[Engine.DownloadableContentEnumerator]")
	for _, root := range modRoots {
		*lines = append(*lines, "ModRootDirs="+root)
	}
}

func trimTrailingBlankLines(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func isSectionHeader(line string) bool {
	return strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]")
}

func isModClassOverridesLine(line string) bool {
	if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "[") {
		return false
	}
	if strings.ContainsAny(line[:1], "+-.!") {
		line = strings.TrimSpace(line[1:])
	}
	return strings.HasPrefix(strings.ToLower(line), "modclassoverrides")
}

func engineModRoots(install domain.GameInstall, selected []domain.Mod) []string {
	sources := make([]string, 0, len(install.ModRoots)+len(selected))
	for _, modRoot := range install.ModRoots {
		sources = append(sources, modRoot.Root)
	}
	for _, mod := range selected {
		if mod.Source.Root != "" {
			sources = append(sources, mod.Source.Root)
		}
	}

	seen := make(map[string]struct{}, len(sources))
	roots := make([]string, 0, len(sources))
	for _, source := range sources {
		root := formatModRootForInstall(install, source)
		if root == "" {
			continue
		}
		if _, ok := seen[root]; ok {
			continue
		}
		seen[root] = struct{}{}
		roots = append(roots, root)
	}
	return roots
}

func formatModRootForInstall(install domain.GameInstall, root string) string {
	if root == "" {
		return ""
	}

	cleaned := filepath.Clean(root)
	switch install.Runtime {
	case domain.RuntimeProton:
		return toProtonWindowsPath(cleaned)
	default:
		if strings.HasSuffix(cleaned, "/") {
			return cleaned
		}
		return cleaned + "/"
	}
}

func toProtonWindowsPath(path string) string {
	slashed := filepath.ToSlash(filepath.Clean(path))
	if slashed == "." || slashed == "" {
		return ""
	}

	if len(slashed) >= 2 && slashed[1] == ':' {
		return ensureTrailingSeparator(strings.ReplaceAll(slashed, "/", `\`), `\`)
	}

	if strings.HasPrefix(slashed, "/") {
		return ensureTrailingSeparator("Z:"+strings.ReplaceAll(slashed, "/", `\`), `\`)
	}

	return ensureTrailingSeparator(`Z:\`+strings.ReplaceAll(slashed, "/", `\`), `\`)
}

func ensureTrailingSeparator(value, separator string) string {
	if strings.HasSuffix(value, separator) {
		return value
	}
	return value + separator
}

func (m Manager) readOptionalFile(path string) ([]byte, error) {
	data, err := m.fs.ReadFile(path)
	if err == nil {
		return data, nil
	}
	if errorsIsNotExist(err) {
		return nil, nil
	}
	return nil, err
}

func (m Manager) ListModConfigFiles(_ context.Context, mod domain.Mod) ([]domain.ModConfigFile, error) {
	configRoot := filepath.Join(mod.Path, "Config")
	entries, err := m.collectINIPaths(configRoot)
	if err != nil {
		if errorsIsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	files := make([]domain.ModConfigFile, 0, len(entries))
	for _, path := range entries {
		file, err := m.modConfigFile(mod, path)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

func (m Manager) ReadModConfig(_ context.Context, mod domain.Mod, relativePath string) (domain.ModConfigReadResult, error) {
	file, err := m.resolveModConfigFile(mod, relativePath)
	if err != nil {
		return domain.ModConfigReadResult{}, err
	}

	diskContent, err := m.fs.ReadFile(file.Path)
	if err != nil {
		return domain.ModConfigReadResult{}, err
	}

	overrideContent, err := m.readOptionalFile(file.OverridePath)
	if err != nil {
		return domain.ModConfigReadResult{}, err
	}

	return domain.ModConfigReadResult{
		File:            file,
		DiskContent:     string(diskContent),
		OverrideContent: string(overrideContent),
	}, nil
}

func (m Manager) SaveModConfigOverride(_ context.Context, mod domain.Mod, relativePath, content string) (domain.ModConfigWriteResult, error) {
	file, err := m.resolveModConfigFile(mod, relativePath)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	runDir, err := m.newRunDir("mod-config")
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	backup, err := m.writeFileWithBackup(runDir, file.OverridePath, []byte(content), 0)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}
	file.HasOverride = true

	manifestPath, err := m.writeManifest(runDir, "", []domain.ConfigBackup{backup})
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	return domain.ModConfigWriteResult{
		Action:       "save",
		File:         file,
		Backups:      []domain.ConfigBackup{backup},
		ManifestPath: manifestPath,
	}, nil
}

func (m Manager) ApplyModConfigOverride(_ context.Context, mod domain.Mod, relativePath string) (domain.ModConfigWriteResult, error) {
	file, err := m.resolveModConfigFile(mod, relativePath)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	overrideContent, err := m.fs.ReadFile(file.OverridePath)
	if err != nil {
		if errorsIsNotExist(err) {
			return domain.ModConfigWriteResult{}, fmt.Errorf("no saved override exists for %s", file.RelativePath)
		}
		return domain.ModConfigWriteResult{}, err
	}

	runDir, err := m.newRunDir("mod-config")
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	backup, err := m.writeFileWithBackup(runDir, file.Path, overrideContent, 0)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}
	file.HasOverride = true

	manifestPath, err := m.writeManifest(runDir, "", []domain.ConfigBackup{backup})
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	return domain.ModConfigWriteResult{
		Action:       "apply",
		File:         file,
		Backups:      []domain.ConfigBackup{backup},
		ManifestPath: manifestPath,
	}, nil
}

func (m Manager) RemoveModConfigOverride(_ context.Context, mod domain.Mod, relativePath string) (domain.ModConfigWriteResult, error) {
	file, err := m.resolveModConfigFile(mod, relativePath)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}
	if _, err := m.fs.Stat(file.OverridePath); err != nil {
		if errorsIsNotExist(err) {
			return domain.ModConfigWriteResult{}, fmt.Errorf("no saved override exists for %s", file.RelativePath)
		}
		return domain.ModConfigWriteResult{}, err
	}

	runDir, err := m.newRunDir("mod-config")
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	backup, err := m.removeFileWithBackup(runDir, file.OverridePath, 0)
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}
	file.HasOverride = false

	manifestPath, err := m.writeManifest(runDir, "", []domain.ConfigBackup{backup})
	if err != nil {
		return domain.ModConfigWriteResult{}, err
	}

	return domain.ModConfigWriteResult{
		Action:       "remove",
		File:         file,
		Backups:      []domain.ConfigBackup{backup},
		ManifestPath: manifestPath,
	}, nil
}

func (m Manager) Apply(ctx context.Context, install domain.GameInstall, profile domain.Profile, selected []domain.Mod) (domain.ConfigApplyResult, error) {
	previews, warnings, err := m.Preview(ctx, install, profile, selected)
	if err != nil {
		return domain.ConfigApplyResult{}, err
	}

	runDir, err := m.newRunDir("")
	if err != nil {
		return domain.ConfigApplyResult{}, err
	}

	backups := make([]domain.ConfigBackup, 0, len(previews))
	for i, preview := range previews {
		backup, err := m.writeFileWithBackup(runDir, preview.Path, []byte(preview.Content), i)
		if err != nil {
			return domain.ConfigApplyResult{}, err
		}
		backups = append(backups, backup)
	}

	manifestPath, err := m.writeManifest(runDir, profile.Name, backups)
	if err != nil {
		return domain.ConfigApplyResult{}, err
	}

	return domain.ConfigApplyResult{
		Profile:      profile,
		GameInstall:  install,
		Writes:       previews,
		Backups:      backups,
		ManifestPath: manifestPath,
		Warnings:     warnings,
	}, nil
}

func (m Manager) Rollback(_ context.Context, manifestPath string) (domain.ConfigRollbackResult, error) {
	data, err := m.fs.ReadFile(manifestPath)
	if err != nil {
		return domain.ConfigRollbackResult{}, err
	}

	var manifest struct {
		Backups []domain.ConfigBackup `json:"backups"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return domain.ConfigRollbackResult{}, fmt.Errorf("parse rollback manifest %s: %w", manifestPath, err)
	}

	for _, backup := range manifest.Backups {
		if backup.Existed {
			body, err := m.fs.ReadFile(backup.BackupPath)
			if err != nil {
				return domain.ConfigRollbackResult{}, err
			}
			if err := m.fs.MkdirAll(filepath.Dir(backup.OriginalPath), 0o755); err != nil {
				return domain.ConfigRollbackResult{}, err
			}
			if err := m.fs.WriteFile(backup.OriginalPath, body, 0o644); err != nil {
				return domain.ConfigRollbackResult{}, err
			}
			continue
		}

		if err := m.fs.Remove(backup.OriginalPath); err != nil && !errorsIsNotExist(err) {
			return domain.ConfigRollbackResult{}, err
		}
	}

	return domain.ConfigRollbackResult{
		ManifestPath: manifestPath,
		Restored:     manifest.Backups,
	}, nil
}

func (m Manager) newRunDir(prefix string) (string, error) {
	stamp := m.now().UTC().Format("20060102T150405.000000000Z")
	root := m.backupRoot
	if prefix != "" {
		root = filepath.Join(root, prefix)
	}
	runDir := filepath.Join(root, stamp)
	if err := m.fs.MkdirAll(runDir, 0o755); err != nil {
		return "", err
	}
	return runDir, nil
}

func (m Manager) writeManifest(runDir, profile string, backups []domain.ConfigBackup) (string, error) {
	manifestPath := filepath.Join(runDir, "manifest.json")
	manifestBody, err := json.MarshalIndent(struct {
		Profile string                `json:"profile,omitempty"`
		Backups []domain.ConfigBackup `json:"backups"`
	}{
		Profile: profile,
		Backups: backups,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	manifestBody = append(manifestBody, '\n')
	if err := m.fs.WriteFile(manifestPath, manifestBody, 0o644); err != nil {
		return "", err
	}
	return manifestPath, nil
}

func (m Manager) writeFileWithBackup(runDir, path string, content []byte, index int) (domain.ConfigBackup, error) {
	backup := domain.ConfigBackup{
		OriginalPath: path,
	}

	if current, err := m.fs.ReadFile(path); err == nil {
		backup.Existed = true
		backup.BackupPath = filepath.Join(runDir, fmt.Sprintf("file-%02d.bak", index))
		if err := m.fs.WriteFile(backup.BackupPath, current, 0o644); err != nil {
			return domain.ConfigBackup{}, err
		}
	} else if !errorsIsNotExist(err) {
		return domain.ConfigBackup{}, err
	}

	if err := m.fs.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return domain.ConfigBackup{}, err
	}
	if err := m.fs.WriteFile(path, content, 0o644); err != nil {
		return domain.ConfigBackup{}, err
	}

	return backup, nil
}

func (m Manager) removeFileWithBackup(runDir, path string, index int) (domain.ConfigBackup, error) {
	current, err := m.fs.ReadFile(path)
	if err != nil {
		return domain.ConfigBackup{}, err
	}

	backup := domain.ConfigBackup{
		OriginalPath: path,
		Existed:      true,
		BackupPath:   filepath.Join(runDir, fmt.Sprintf("file-%02d.bak", index)),
	}
	if err := m.fs.WriteFile(backup.BackupPath, current, 0o644); err != nil {
		return domain.ConfigBackup{}, err
	}
	if err := m.fs.Remove(path); err != nil {
		return domain.ConfigBackup{}, err
	}
	return backup, nil
}

func (m Manager) collectINIPaths(root string) ([]string, error) {
	entries, err := m.fs.ReadDir(root)
	if err != nil {
		return nil, err
	}

	var out []string
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		if entry.IsDir() {
			child, err := m.collectINIPaths(path)
			if err != nil {
				return nil, err
			}
			out = append(out, child...)
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".ini") {
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (m Manager) resolveModConfigFile(mod domain.Mod, relativePath string) (domain.ModConfigFile, error) {
	return m.modConfigFile(mod, filepath.Join(mod.Path, relativePath))
}

func (m Manager) modConfigFile(mod domain.Mod, path string) (domain.ModConfigFile, error) {
	cleaned := filepath.Clean(path)
	relativePath, err := filepath.Rel(mod.Path, cleaned)
	if err != nil {
		return domain.ModConfigFile{}, err
	}
	slashedRelative := filepath.ToSlash(relativePath)
	switch {
	case relativePath == ".":
		return domain.ModConfigFile{}, fmt.Errorf("mod config path must point to a file")
	case strings.HasPrefix(slashedRelative, "../"):
		return domain.ModConfigFile{}, fmt.Errorf("mod config path %q escapes mod root", path)
	case !strings.EqualFold(filepath.Ext(cleaned), ".ini"):
		return domain.ModConfigFile{}, fmt.Errorf("mod config path %q is not an ini file", path)
	case slashedRelative != "Config" && !strings.HasPrefix(slashedRelative, "Config/"):
		return domain.ModConfigFile{}, fmt.Errorf("mod config path %q is outside the mod Config directory", path)
	}

	if _, err := m.fs.Stat(cleaned); err != nil {
		return domain.ModConfigFile{}, err
	}

	overridePath := filepath.Join(m.overrideRoot, safePathSegment(mod.ID), filepath.FromSlash(slashedRelative))
	file := domain.ModConfigFile{
		ModID:        mod.ID,
		ModName:      mod.DisplayName,
		ModPath:      mod.Path,
		RelativePath: slashedRelative,
		Path:         cleaned,
		OverridePath: overridePath,
	}
	if _, err := m.fs.Stat(overridePath); err == nil {
		file.HasOverride = true
	} else if err != nil && !errorsIsNotExist(err) {
		return domain.ModConfigFile{}, err
	}
	return file, nil
}

func modOptionsPath(install domain.GameInstall) string {
	if install.ConfigRoot != "" {
		return filepath.Join(install.ConfigRoot, "XComModOptions.ini")
	}
	return installModOptionsPath(install)
}

func installModOptionsPath(install domain.GameInstall) string {
	return filepath.Join(defaultConfigRoot(install), "XComModOptions.ini")
}

func enginePath(install domain.GameInstall) string {
	if install.ConfigRoot != "" {
		return filepath.Join(install.ConfigRoot, "XComEngine.ini")
	}
	if install.Variant == domain.GameVariantWOTC {
		return filepath.Join(install.Root, "XCom2-WarOfTheChosen", "XComGame", "Config", "XComEngine.ini")
	}
	return filepath.Join(install.Root, "XComGame", "Config", "XComEngine.ini")
}

func errorsIsNotExist(err error) bool {
	return err != nil && os.IsNotExist(err)
}

func safePathSegment(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "mod"
	}

	var builder strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			builder.WriteRune(r)
			lastDash = false
		default:
			if lastDash {
				continue
			}
			builder.WriteByte('-')
			lastDash = true
		}
	}

	out := strings.Trim(builder.String(), "-")
	if out == "" {
		return "mod"
	}
	return out
}
