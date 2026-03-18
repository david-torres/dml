package app

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func doctorLogs(fs common.FS, install domain.GameInstall) []domain.DoctorLog {
	if fs == nil {
		return nil
	}

	logRoot := doctorLogsRoot(install)
	entries := make([]domain.DoctorLog, 0)

	if logRoot != "" {
		entries = append(entries, collectDoctorLogFile(fs, "launch", filepath.Join(logRoot, "Launch.log"))...)

		matches, err := fs.Glob(filepath.Join(logRoot, "Launch-backup-*.log"))
		if err == nil {
			for _, path := range matches {
				entries = append(entries, collectDoctorLogFile(fs, "launch-backup", path)...)
			}
		}

		entries = append(entries, collectDoctorLogFile(fs, "ctp-http", filepath.Join(logRoot, "ctpHttp.log"))...)
		entries = append(entries, collectCrashLogs(fs, logRoot)...)
	}

	entries = append(entries, collectDoctorLogFile(fs, "launcher", filepath.Join(install.Root, "Launcher", "launcher_log.txt"))...)
	sortDoctorLogs(entries)
	if len(entries) > 8 {
		entries = entries[:8]
	}
	return entries
}

func doctorChecksFromLogs(logs []domain.DoctorLog) []domain.DoctorCheck {
	checks := make([]domain.DoctorCheck, 0)
	for _, log := range logs {
		if len(log.Highlights) == 0 {
			continue
		}

		severity := domain.WarningSeverityInfo
		message := "log file found"
		switch {
		case log.Kind == "crash-log":
			severity = domain.WarningSeverityError
			message = "recent crash log found"
		case logHasHighSeverity(log.Highlights):
			severity = domain.WarningSeverityError
			message = "log contains critical or error lines"
		case logHasMediumSeverity(log.Highlights):
			severity = domain.WarningSeverityWarning
			message = "log contains warning or failure lines"
		}

		if len(log.Highlights) > 0 {
			message += ": " + log.Highlights[0]
		}
		checks = append(checks, domain.DoctorCheck{
			Name:     "log_" + log.Kind,
			Severity: severity,
			Message:  message,
			Path:     log.Path,
		})
	}
	return checks
}

func collectCrashLogs(fs common.FS, logRoot string) []domain.DoctorLog {
	entries, err := fs.ReadDir(logRoot)
	if err != nil {
		return nil
	}

	logs := make([]domain.DoctorLog, 0)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasSuffix(entry.Name(), "-Crash") {
			continue
		}

		crashDir := filepath.Join(logRoot, entry.Name())
		files, err := fs.ReadDir(crashDir)
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(strings.ToLower(file.Name()), ".log") {
				continue
			}
			logs = append(logs, collectDoctorLogFile(fs, "crash-log", filepath.Join(crashDir, file.Name()))...)
		}
	}
	return logs
}

func collectDoctorLogFile(fs common.FS, kind, path string) []domain.DoctorLog {
	info, err := fs.Stat(path)
	if err != nil || info.IsDir() {
		return nil
	}

	log := domain.DoctorLog{
		Kind:       kind,
		Path:       path,
		ModifiedAt: info.ModTime().UTC(),
		SizeBytes:  info.Size(),
	}

	if isTextLog(path) {
		if data, err := fs.ReadFile(path); err == nil {
			log.Highlights = extractDoctorLogHighlights(string(data))
		}
	}

	return []domain.DoctorLog{log}
}

func sortDoctorLogs(logs []domain.DoctorLog) {
	slices.SortFunc(logs, func(a, b domain.DoctorLog) int {
		if !a.ModifiedAt.Equal(b.ModifiedAt) {
			if a.ModifiedAt.After(b.ModifiedAt) {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
}

func doctorLogsRoot(install domain.GameInstall) string {
	if install.ConfigRoot == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(install.ConfigRoot), "Logs")
}

func isTextLog(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".log") || strings.HasSuffix(lower, ".txt")
}

func extractDoctorLogHighlights(content string) []string {
	lines := strings.Split(content, "\n")
	highlights := make([]string, 0, 6)

	captureContext := false
	for i := len(lines) - 1; i >= 0 && len(highlights) < 6; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		lower := strings.ToLower(line)
		if captureContext && !looksLikeStackNoise(lower) {
			highlights = append(highlights, line)
			captureContext = false
			continue
		}

		if !looksInterestingLogLine(lower) {
			continue
		}
		highlights = append(highlights, line)
		captureContext = isContextAnchor(lower)
	}

	slices.Reverse(highlights)
	return dedupeStrings(highlights)
}

func looksInterestingLogLine(lower string) bool {
	return strings.Contains(lower, "critical:") ||
		strings.Contains(lower, " error") ||
		strings.HasPrefix(lower, "error") ||
		strings.Contains(lower, "assertion failed") ||
		strings.Contains(lower, "failed to") ||
		strings.Contains(lower, "fail open") ||
		strings.Contains(lower, "crash detected") ||
		strings.Contains(lower, "crash:") ||
		strings.Contains(lower, "warning")
}

func isContextAnchor(lower string) bool {
	return strings.Contains(lower, "critical:") ||
		strings.Contains(lower, "assertion failed") ||
		strings.Contains(lower, "failed to")
}

func looksLikeStackNoise(lower string) bool {
	return strings.HasPrefix(lower, "stack:") ||
		strings.HasPrefix(lower, "address =") ||
		strings.Contains(lower, "filename not found")
}

func logHasHighSeverity(highlights []string) bool {
	for _, line := range highlights {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "critical:") || strings.Contains(lower, "assertion failed") || strings.Contains(lower, "crash detected") || strings.HasPrefix(lower, "error") {
			return true
		}
	}
	return false
}

func logHasMediumSeverity(highlights []string) bool {
	for _, line := range highlights {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "failed to") || strings.Contains(lower, "fail open") || strings.Contains(lower, "warning") {
			return true
		}
	}
	return false
}

func dedupeStrings(values []string) []string {
	if len(values) < 2 {
		return values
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
	return out
}
