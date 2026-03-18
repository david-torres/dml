package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/david-torres/dml/internal/app"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/platform/common"
)

func runSteam(ctx context.Context, service *app.Service, args []string) error {
	if len(args) == 0 {
		return errors.New("steam requires a subcommand: launch-options or wrap")
	}

	switch args[0] {
	case "launch-options":
		fs := flag.NewFlagSet("steam launch-options", flag.ContinueOnError)
		fs.SetOutput(os.Stdout)
		profilePath := fs.String("profile", "", "profile path")
		binaryPath := fs.String("binary", "", "path to the dml binary to embed in the Steam launch options")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if wantsFlagHelp(args[1:]) {
			fs.Usage()
			return nil
		}
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *profilePath == "" {
			return errors.New("steam launch-options requires --profile")
		}

		result, err := buildSteamLaunchOptionsResult(ctx, service, *profilePath, *binaryPath)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}

		fmt.Print(renderSteamLaunchOptions(result))
		return nil
	case "wrap":
		fs := flag.NewFlagSet("steam wrap", flag.ContinueOnError)
		fs.SetOutput(os.Stdout)
		profilePath := fs.String("profile", "", "profile path")
		if wantsFlagHelp(args[1:]) {
			fs.Usage()
			return nil
		}
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *profilePath == "" {
			return errors.New("steam wrap requires --profile")
		}
		command := fs.Args()
		if len(command) == 0 {
			return errors.New("steam wrap requires a Steam-provided command after --")
		}

		if _, err := service.ApplyConfig(ctx, *profilePath); err != nil {
			return err
		}

		_, err := common.OSCommandRunner{}.Run(ctx, common.CommandSpec{
			Path: command[0],
			Args: append([]string(nil), command[1:]...),
		})
		return err
	default:
		return errors.New("steam subcommand must be launch-options or wrap")
	}
}

func wantsFlagHelp(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

func buildSteamLaunchOptionsResult(ctx context.Context, service *app.Service, profilePath, binaryPath string) (domain.SteamLaunchOptionsResult, error) {
	plan, err := service.Plan(ctx, profilePath, true)
	if err != nil {
		return domain.SteamLaunchOptionsResult{}, err
	}
	if plan.GameInstall.SteamAppID == "" {
		return domain.SteamLaunchOptionsResult{}, errors.New("selected install does not expose a Steam app id")
	}

	resolvedBinary, err := resolveSteamBinaryPath(binaryPath)
	if err != nil {
		return domain.SteamLaunchOptionsResult{}, err
	}

	command := []string{
		resolvedBinary,
		"steam",
		"wrap",
		"--profile",
		plan.Profile.Path,
		"--",
		"%command%",
	}

	return domain.SteamLaunchOptionsResult{
		Profile:       plan.Profile,
		GameInstall:   plan.GameInstall,
		BinaryPath:    resolvedBinary,
		Command:       command,
		LaunchOptions: shellQuoteCommand(command),
		Warnings:      plan.Warnings,
	}, nil
}

func resolveSteamBinaryPath(explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return filepath.Abs(explicit)
	}

	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Abs(executable)
}

func shellQuoteCommand(command []string) string {
	quoted := make([]string, 0, len(command))
	for _, arg := range command {
		if arg == "%command%" {
			quoted = append(quoted, arg)
			continue
		}
		quoted = append(quoted, shellQuote(arg))
	}
	return strings.Join(quoted, " ")
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func renderSteamLaunchOptions(result domain.SteamLaunchOptionsResult) string {
	return stdoutRenderer().document(
		"steam launch-options",
		"Paste this into Steam > XCOM 2 > Properties > Launch Options.",
		[]detailRow{
			{Label: "Profile", Value: result.Profile.Path},
			{Label: "Game", Value: string(result.GameInstall.Variant)},
			{Label: "Runtime", Value: string(result.GameInstall.Runtime)},
			{Label: "Steam app", Value: result.GameInstall.SteamAppID},
			{Label: "Binary", Value: result.BinaryPath},
		},
		stdoutRenderer().section("Value", result.LaunchOptions),
	)
}
