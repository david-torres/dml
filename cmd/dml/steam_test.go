package main

import (
	"strings"
	"testing"

	"github.com/david-torres/dml/internal/domain"
)

func TestShellQuoteCommandQuotesSteamWrapperArguments(t *testing.T) {
	t.Parallel()

	command := []string{
		"/home/dave/.local/bin/dml",
		"steam",
		"wrap",
		"--profile",
		"/home/dave/.config/dml/profiles/war of the chosen.json",
		"--",
		"%command%",
	}

	got := shellQuoteCommand(command)
	want := "'/home/dave/.local/bin/dml' 'steam' 'wrap' '--profile' '/home/dave/.config/dml/profiles/war of the chosen.json' '--' %command%"
	if got != want {
		t.Fatalf("unexpected launch options %q", got)
	}
}

func TestRenderSteamLaunchOptionsIncludesPasteableValue(t *testing.T) {
	t.Parallel()

	rendered := renderSteamLaunchOptions(domain.SteamLaunchOptionsResult{
		Profile: domain.Profile{
			Path: "/profiles/wotc.json",
		},
		GameInstall: domain.GameInstall{
			Variant:    domain.GameVariantWOTC,
			Runtime:    domain.RuntimeProton,
			SteamAppID: "268500",
		},
		BinaryPath:    "/usr/local/bin/dml",
		LaunchOptions: "'/usr/local/bin/dml' 'steam' 'wrap' '--profile' '/profiles/wotc.json' '--' '%command%'",
	})

	for _, expected := range []string{
		"Profile: /profiles/wotc.json",
		"Runtime: proton",
		"Steam app: 268500",
		"Binary: /usr/local/bin/dml",
		"%command%",
	} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("expected steam launch-options output to contain %q, got:\n%s", expected, rendered)
		}
	}
}
