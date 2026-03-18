package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func TestDoctorLogsCollectsCrashAndLauncherLogs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	configRoot := filepath.Join(root, "XComGame", "Config")
	logRoot := filepath.Join(root, "XComGame", "Logs")
	crashDir := filepath.Join(logRoot, "XCom-test-Crash")
	launcherDir := filepath.Join(root, "Launcher")

	for _, dir := range []string{configRoot, logRoot, crashDir, launcherDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	files := []struct {
		path    string
		content string
	}{
		{
			path: filepath.Join(logRoot, "Launch.log"),
			content: "[0045.93] Critical: appError called: Assertion failed\n" +
				"Failed to find function AddEntryStatic in X2LootTableManager\n",
		},
		{
			path: filepath.Join(crashDir, "XCom-crash_Logfile.log"),
			content: "[0045.93] Critical: appError called: Assertion failed\n" +
				"Failed to find function AddEntryStatic in X2LootTableManager\n",
		},
		{
			path:    filepath.Join(launcherDir, "launcher_log.txt"),
			content: "2026-03-16T13:16:12\tDEBUG\tdefault\tFail open ini file:  \"C:/users/steamuser/Documents/My Games/XCOM2 War of the Chosen/XComGame/Config/XComEngine.ini\"\n",
		},
	}

	for _, file := range files {
		if err := os.WriteFile(file.path, []byte(file.content), 0o644); err != nil {
			t.Fatalf("write %s: %v", file.path, err)
		}
	}

	logs := doctorLogs(common.OSFS{}, domain.GameInstall{
		Root:       root,
		ConfigRoot: configRoot,
	})

	if len(logs) != 3 {
		t.Fatalf("expected three logs, got %#v", logs)
	}

	var crashLog domain.DoctorLog
	for _, log := range logs {
		if log.Kind == "crash-log" {
			crashLog = log
			break
		}
	}
	if crashLog.Kind == "" {
		t.Fatalf("expected crash log, got %#v", logs)
	}
	if len(crashLog.Highlights) == 0 || crashLog.Highlights[0] != "[0045.93] Critical: appError called: Assertion failed" {
		t.Fatalf("expected crash highlight, got %#v", crashLog.Highlights)
	}

	checks := doctorChecksFromLogs(logs)
	if len(checks) == 0 {
		t.Fatalf("expected checks from logs, got %#v", checks)
	}
	foundCrashCheck := false
	for _, check := range checks {
		if check.Name == "log_crash-log" && check.Severity == domain.WarningSeverityError {
			foundCrashCheck = true
			break
		}
	}
	if !foundCrashCheck {
		t.Fatalf("expected error severity for crash log, got %#v", checks)
	}
}

func TestExtractDoctorLogHighlightsKeepsContext(t *testing.T) {
	t.Parallel()

	content := "[0045.93] Critical: appError called: Assertion failed\n" +
		"Failed to find function AddEntryStatic in X2LootTableManager\n" +
		"Stack: Address = 0x40183d2c\n"

	highlights := extractDoctorLogHighlights(content)
	if len(highlights) != 2 {
		t.Fatalf("expected two highlights, got %#v", highlights)
	}
	if highlights[1] != "Failed to find function AddEntryStatic in X2LootTableManager" {
		t.Fatalf("expected context line, got %#v", highlights)
	}
}
