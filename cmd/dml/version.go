package main

import (
	"flag"
	"fmt"
	"runtime"
	"runtime/debug"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

type versionInfo struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	BuildDate  string `json:"buildDate"`
	GoVersion  string `json:"goVersion"`
	ModulePath string `json:"modulePath,omitempty"`
}

func runVersion(args []string) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	info := currentVersionInfo()
	if *jsonOut {
		return printJSON(info)
	}

	fmt.Print(renderVersion(info))
	return nil
}

func currentVersionInfo() versionInfo {
	info := versionInfo{
		Version:   normalizeBuildValue(version, "dev"),
		Commit:    normalizeBuildValue(commit, "unknown"),
		BuildDate: normalizeBuildValue(buildDate, "unknown"),
		GoVersion: runtime.Version(),
	}

	if buildInfo, ok := debug.ReadBuildInfo(); ok {
		if buildInfo.Main.Path != "" {
			info.ModulePath = buildInfo.Main.Path
		}
		if info.Version == "dev" && buildInfo.Main.Version != "" && buildInfo.Main.Version != "(devel)" {
			info.Version = buildInfo.Main.Version
		}
		for _, setting := range buildInfo.Settings {
			switch setting.Key {
			case "vcs.revision":
				if info.Commit == "unknown" {
					info.Commit = shortCommit(setting.Value)
				}
			case "vcs.time":
				if info.BuildDate == "unknown" {
					info.BuildDate = setting.Value
				}
			}
		}
	}

	return info
}

func normalizeBuildValue(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func shortCommit(value string) string {
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

func renderVersion(info versionInfo) string {
	rows := []detailRow{
		{Label: "Version", Value: info.Version},
		{Label: "Commit", Value: info.Commit},
		{Label: "Build date", Value: info.BuildDate},
		{Label: "Go", Value: info.GoVersion},
	}
	if info.ModulePath != "" {
		rows = append(rows, detailRow{Label: "Module", Value: info.ModulePath})
	}

	return stdoutRenderer().document(
		"version",
		"Build metadata for this dml binary.",
		rows,
	)
}

func renderUsage() string {
	renderer := stdoutRenderer()
	return renderer.document(
		"dml",
		"Detour's Mod Loader for Linux-native XCOM 2 workflows.",
		[]detailRow{
			{Label: "Usage", Value: "dml <command> [flags]"},
		},
		renderer.section(
			"Commands",
			renderer.bullet("help\nShow top-level usage."),
			renderer.bullet("version\nPrint build metadata for the current binary."),
			renderer.bullet("detect\nResolve XCOM 2 installs, runtimes, and mod roots."),
			renderer.bullet("scan [--json]\nEnumerate mods and normalize metadata."),
			renderer.bullet("profiles <subcommand>\nManage launcher-owned profile documents."),
			renderer.bullet("modconfig <subcommand>\nInspect, save, apply, and roll back mod config overrides."),
			renderer.bullet("doctor --profile <path>\nDiagnose a profile against the current install and logs."),
			renderer.bullet("plan --profile <path> [--dry-run] [--json]\nGenerate a launch/config plan."),
			renderer.bullet("apply --profile <path>\nApply config changes for a profile."),
			renderer.bullet("rollback --manifest <path>\nRoll back a config manifest."),
			renderer.bullet("launch --profile <path>\nApply and execute a launch plan."),
			renderer.bullet("steam <subcommand>\nGenerate Steam launch options or wrap Steam's launch command."),
			renderer.bullet("tui [profile-path]\nOpen the Bubble Tea dashboard."),
		),
		renderer.section(
			"Examples",
			renderer.bullet("dml version"),
			renderer.bullet("dml detect"),
			renderer.bullet("dml scan --json"),
			renderer.bullet("dml profiles list"),
			renderer.bullet("dml plan --profile ./testdata/fixtures/profiles/valid_profile.json --dry-run"),
		),
	)
}
