package detect

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
	linuxpaths "github.com/david-torres/dml/internal/platform/linux"
)

const steamAppID = "268500"

type Detector struct {
	fs  common.FS
	now func() time.Time
}

func NewDetector(fs common.FS) Detector {
	return Detector{
		fs:  fs,
		now: time.Now,
	}
}

func (d Detector) Detect(_ context.Context) (domain.DetectionResult, error) {
	configPath, _ := linuxpaths.XDGConfigDir(d.fs)
	statePath, _ := linuxpaths.XDGStateDir(d.fs)
	cachePath, _ := linuxpaths.XDGCacheDir(d.fs)

	home, err := d.fs.UserHomeDir()
	if err != nil {
		return domain.DetectionResult{}, err
	}

	libraries := d.findSteamLibraries(home)
	workshopRoots := d.findWorkshopRoots(libraries)
	protonBinary := d.findProtonBinary(libraries)

	var installs []domain.GameInstall
	var warnings []domain.ScanWarning
	seenInstalls := map[string]struct{}{}

	for _, library := range libraries {
		gameRoot := filepath.Join(library, "steamapps", "common", "XCOM 2")
		if !d.exists(gameRoot) {
			continue
		}

		detectedAt := d.now().UTC()

		xcom2Native := domain.GameInstall{
			ID:             "steam-xcom2-linux",
			Variant:        domain.GameVariantXCOM2,
			Runtime:        domain.RuntimeLinuxNative,
			Root:           gameRoot,
			ExecutablePath: resolveExecutable(d.fs, xcom2LinuxExecutables(gameRoot), xcom2LinuxExecutableDirs(gameRoot), linuxExecutableCandidate),
			ConfigRoot:     filepath.Join(gameRoot, "XComGame", "Config"),
			SteamAppID:     steamAppID,
			DetectedAt:     detectedAt,
			ModRoots:       append(localRoots(gameRoot, false, d.exists), workshopRoots...),
		}
		installs = appendUniqueInstall(installs, seenInstalls, xcom2Native)

		if hasWOTC(gameRoot, d.fs) {
			installs = appendUniqueInstall(installs, seenInstalls, domain.GameInstall{
				ID:             "steam-wotc-linux",
				Variant:        domain.GameVariantWOTC,
				Runtime:        domain.RuntimeLinuxNative,
				Root:           gameRoot,
				ExecutablePath: resolveExecutable(d.fs, wotcLinuxExecutables(gameRoot), wotcLinuxExecutableDirs(gameRoot), linuxExecutableCandidate),
				ConfigRoot:     filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "XComGame", "Config"),
				SteamAppID:     steamAppID,
				DetectedAt:     detectedAt,
				ModRoots:       append(localRoots(gameRoot, true, d.exists), workshopRoots...),
			})
		}

		proton := d.protonState(library, protonBinary)
		if proton != nil {
			installs = appendUniqueInstall(installs, seenInstalls, domain.GameInstall{
				ID:             "steam-xcom2-proton",
				Variant:        domain.GameVariantXCOM2,
				Runtime:        domain.RuntimeProton,
				Root:           gameRoot,
				ExecutablePath: resolveExecutable(d.fs, xcom2WindowsExecutables(gameRoot), xcom2WindowsExecutableDirs(gameRoot), windowsExecutableCandidate),
				ConfigRoot:     filepath.Join(proton.PrefixPath, "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2", "XComGame", "Config"),
				SteamAppID:     steamAppID,
				DetectedAt:     detectedAt,
				ModRoots:       append(localRoots(gameRoot, false, d.exists), workshopRoots...),
				Proton:         proton,
			})
		}

		if proton != nil && hasWOTC(gameRoot, d.fs) {
			installs = appendUniqueInstall(installs, seenInstalls, domain.GameInstall{
				ID:             "steam-wotc-proton",
				Variant:        domain.GameVariantWOTC,
				Runtime:        domain.RuntimeProton,
				Root:           gameRoot,
				ExecutablePath: resolveExecutable(d.fs, wotcWindowsExecutables(gameRoot), wotcWindowsExecutableDirs(gameRoot), windowsExecutableCandidate),
				ConfigRoot:     filepath.Join(proton.PrefixPath, "drive_c", "users", "steamuser", "Documents", "My Games", "XCOM2 War of the Chosen", "XComGame", "Config"),
				SteamAppID:     steamAppID,
				DetectedAt:     detectedAt,
				ModRoots:       append(localRoots(gameRoot, true, d.exists), workshopRoots...),
				Proton:         proton,
			})
		}
	}

	if len(installs) == 0 {
		warnings = append(warnings, domain.ScanWarning{
			Code:     "game_not_found",
			Severity: domain.WarningSeverityWarning,
			Message:  "no XCOM 2 installs were detected in Steam libraries",
		})
	}

	return domain.DetectionResult{
		Installs:   installs,
		Warnings:   warnings,
		StatePath:  statePath,
		ConfigPath: configPath,
		CachePath:  cachePath,
	}, nil
}

func (d Detector) findSteamLibraries(home string) []string {
	libraries := map[string]struct{}{}
	for _, base := range linuxpaths.SteamBaseCandidates(home) {
		if !d.exists(base) {
			continue
		}
		libraries[canonicalPath(base)] = struct{}{}

		libraryFile := filepath.Join(base, "steamapps", "libraryfolders.vdf")
		data, err := d.fs.ReadFile(libraryFile)
		if err != nil {
			continue
		}
		for _, path := range parseLibraryFolders(string(data)) {
			if d.exists(path) {
				libraries[canonicalPath(path)] = struct{}{}
			}
		}
	}

	out := make([]string, 0, len(libraries))
	for path := range libraries {
		out = append(out, path)
	}
	slices.Sort(out)
	return out
}

func (d Detector) findWorkshopRoots(libraries []string) []domain.ModSource {
	var roots []domain.ModSource
	for _, library := range libraries {
		root := filepath.Join(library, "steamapps", "workshop", "content", steamAppID)
		if !d.exists(root) {
			continue
		}
		roots = append(roots, domain.ModSource{
			Kind:        domain.ModSourceWorkshop,
			Root:        root,
			Description: "Steam workshop content",
		})
	}
	return roots
}

func (d Detector) protonState(library, protonBinary string) *domain.ProtonState {
	compatDataPath := filepath.Join(library, "steamapps", "compatdata", steamAppID)
	if !d.exists(compatDataPath) {
		return nil
	}

	return &domain.ProtonState{
		CompatDataPath:    compatDataPath,
		PrefixPath:        filepath.Join(compatDataPath, "pfx"),
		ProtonPath:        protonBinary,
		ClientInstallPath: steamClientInstallPath(protonBinary, library),
	}
}

func (d Detector) findProtonBinary(libraries []string) string {
	var candidates []string
	for _, library := range libraries {
		matches, err := d.fs.Glob(filepath.Join(library, "steamapps", "common", "Proton*", "proton"))
		if err != nil {
			continue
		}
		candidates = append(candidates, matches...)
	}
	slices.Sort(candidates)
	return firstExisting(d.fs, candidates)
}

func parseLibraryFolders(raw string) []string {
	var out []string
	pathPattern := regexp.MustCompile(`"path"\s*"([^"]+)"`)
	legacyPattern := regexp.MustCompile(`"\d+"\s*"([^"]+)"`)

	for _, match := range pathPattern.FindAllStringSubmatch(raw, -1) {
		out = append(out, normalizeVDFPath(match[1]))
	}
	for _, match := range legacyPattern.FindAllStringSubmatch(raw, -1) {
		candidate := normalizeVDFPath(match[1])
		if strings.Contains(candidate, "steamapps") {
			continue
		}
		out = append(out, candidate)
	}

	return uniq(out)
}

func normalizeVDFPath(path string) string {
	return strings.ReplaceAll(path, `\\`, `\`)
}

func localRoots(gameRoot string, includeWOTC bool, exists func(string) bool) []domain.ModSource {
	var roots []domain.ModSource

	baseRoot := filepath.Join(gameRoot, "XComGame", "Mods")
	if exists(baseRoot) {
		roots = append(roots, domain.ModSource{
			Kind:        domain.ModSourceLocal,
			Root:        baseRoot,
			Description: "Base game local mods",
		})
	}

	if includeWOTC {
		wotcRoot := filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "XComGame", "Mods")
		if exists(wotcRoot) {
			roots = append(roots, domain.ModSource{
				Kind:        domain.ModSourceLocal,
				Root:        wotcRoot,
				Description: "War of the Chosen local mods",
			})
		}
	}

	return roots
}

func canonicalPath(path string) string {
	if path == "" {
		return ""
	}

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return filepath.Clean(path)
		}
		return filepath.Clean(path)
	}
	return filepath.Clean(resolved)
}

func xcom2LinuxExecutables(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "Binaries", "Linux", "XCOM2"),
		filepath.Join(gameRoot, "XCOM2", "Binaries", "Linux", "XCOM2"),
	}
}

func xcom2LinuxExecutableDirs(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "Binaries", "Linux"),
		filepath.Join(gameRoot, "XCOM2", "Binaries", "Linux"),
	}
}

func wotcLinuxExecutables(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux", "XCOM2WOTC"),
		filepath.Join(gameRoot, "Binaries", "Linux", "XCOM2WOTC"),
	}
}

func wotcLinuxExecutableDirs(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Linux"),
		filepath.Join(gameRoot, "Binaries", "Linux"),
	}
}

func xcom2WindowsExecutables(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "Binaries", "Win64", "XCom2.exe"),
		filepath.Join(gameRoot, "Binaries", "Win64", "XCOM2.exe"),
		filepath.Join(gameRoot, "XCOM2", "Binaries", "Win64", "XCom2.exe"),
		filepath.Join(gameRoot, "XCOM2", "Binaries", "Win64", "XCOM2.exe"),
	}
}

func xcom2WindowsExecutableDirs(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "Binaries", "Win64"),
		filepath.Join(gameRoot, "XCOM2", "Binaries", "Win64"),
	}
}

func wotcWindowsExecutables(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Win64", "XCom2-WarOfTheChosen.exe"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Win64", "XCOM2-WarOfTheChosen.exe"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Win64", "XCom2.exe"),
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Win64", "XCOM2.exe"),
	}
}

func wotcWindowsExecutableDirs(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, "XCom2-WarOfTheChosen", "Binaries", "Win64"),
	}
}

func hasWOTC(gameRoot string, fs common.FS) bool {
	_, err := fs.Stat(filepath.Join(gameRoot, "XCom2-WarOfTheChosen"))
	return err == nil
}

func resolveExecutable(filesystem common.FS, candidates, dirs []string, accept func(string, fs.FileInfo) bool) string {
	if path := firstExisting(filesystem, candidates); path != "" {
		return path
	}

	for _, dir := range dirs {
		path, ok := firstExecutableInDir(filesystem, dir, accept)
		if ok {
			return path
		}
	}

	return ""
}

func firstExisting(filesystem common.FS, candidates []string) string {
	for _, candidate := range candidates {
		if _, err := filesystem.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func firstExecutableInDir(filesystem common.FS, dir string, accept func(string, fs.FileInfo) bool) (string, bool) {
	entries, err := filesystem.ReadDir(dir)
	if err != nil {
		return "", false
	}

	names := make([]string, 0, len(entries))
	byName := make(map[string]fs.DirEntry, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
		byName[entry.Name()] = entry
	}
	slices.Sort(names)

	for _, name := range names {
		entry := byName[name]
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if accept(name, info) {
			return filepath.Join(dir, name), true
		}
	}

	return "", false
}

func steamClientInstallPath(protonBinary, library string) string {
	if protonBinary != "" {
		path := filepath.Clean(protonBinary)
		for i := 0; i < 4; i++ {
			path = filepath.Dir(path)
		}
		return path
	}
	return filepath.Clean(library)
}

func linuxExecutableCandidate(name string, info fs.FileInfo) bool {
	if info.Mode()&0o111 == 0 {
		return false
	}

	lower := strings.ToLower(name)
	return !strings.HasSuffix(lower, ".debug")
}

func windowsExecutableCandidate(name string, info fs.FileInfo) bool {
	return strings.EqualFold(filepath.Ext(name), ".exe")
}

func (d Detector) exists(path string) bool {
	_, err := d.fs.Stat(path)
	return err == nil
}

func uniq(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	slices.Sort(out)
	return out
}

func appendUniqueInstall(installs []domain.GameInstall, seen map[string]struct{}, install domain.GameInstall) []domain.GameInstall {
	key := string(install.Variant) + "|" + string(install.Runtime) + "|" + install.Root
	if _, ok := seen[key]; ok {
		return installs
	}
	seen[key] = struct{}{}
	return append(installs, install)
}
