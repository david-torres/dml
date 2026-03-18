package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/david-torres/dml/internal/app"
	"github.com/david-torres/dml/internal/domain"
	"github.com/david-torres/dml/internal/launchargs"
	"github.com/david-torres/dml/internal/platform/common"
	"github.com/david-torres/dml/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
)

type stringSliceFlag []string

func (f *stringSliceFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *stringSliceFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, stderrRenderer().renderError(err))
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			fmt.Print(renderUsage())
			return nil
		case "version":
			return runVersion(args[1:])
		}
	}

	service, profileDir, err := app.NewDefaultService(common.OSFS{})
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return runTUI(ctx, service, "")
	}

	switch args[0] {
	case "detect":
		result, err := service.Detect(ctx)
		if err != nil {
			return err
		}
		return printDetect(result)
	case "scan":
		return runScan(ctx, service, args[1:])
	case "profiles":
		return runProfiles(ctx, service, profileDir, args[1:])
	case "modconfig":
		return runModConfig(ctx, service, args[1:])
	case "doctor":
		return runDoctor(ctx, service, args[1:])
	case "plan":
		return runPlan(ctx, service, args[1:])
	case "apply":
		return runApply(ctx, service, args[1:])
	case "rollback":
		return runRollback(ctx, service, args[1:])
	case "launch":
		return runLaunch(ctx, service, args[1:])
	case "steam":
		return runSteam(ctx, service, args[1:])
	case "tui":
		profilePath := ""
		if len(args) > 1 {
			profilePath = args[1]
		}
		return runTUI(ctx, service, profilePath)
	default:
		return usageError(args[0])
	}
}

func runScan(ctx context.Context, service *app.Service, args []string) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}

	result, err := service.Scan(ctx)
	if err != nil {
		return err
	}

	if *jsonOut {
		return printJSON(result)
	}

	fmt.Print(stdoutRenderer().renderScan(result))
	return nil
}

func runProfiles(ctx context.Context, service *app.Service, profileDir string, args []string) error {
	if len(args) == 0 {
		return errors.New("profiles requires a subcommand: list, validate, create, import-active, tree, or delete")
	}

	switch args[0] {
	case "list":
		profiles, err := service.ListProfiles(ctx)
		if err != nil {
			return err
		}
		if len(profiles) == 0 {
			fmt.Print(stdoutRenderer().renderProfilesList(profileDir, profiles))
			return nil
		}
		fmt.Print(stdoutRenderer().renderProfilesList(profileDir, profiles))
		return nil
	case "validate":
		if len(args) < 2 {
			return errors.New("profiles validate requires a profile path")
		}
		profile, warnings, err := service.ValidateProfile(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Print(stdoutRenderer().renderProfileValidation(profile, warnings))
		return nil
	case "create":
		fs := flag.NewFlagSet("profiles create", flag.ContinueOnError)
		name := fs.String("name", "", "profile name")
		game := fs.String("game", "wotc", "game variant: xcom2 or wotc")
		runtime := fs.String("runtime", "", "preferred runtime: linux-native or proton")
		description := fs.String("description", "", "profile description")
		output := fs.String("output", "", "profile path override")
		var mods stringSliceFlag
		var launchArgs stringSliceFlag
		var presets stringSliceFlag
		fs.Var(&mods, "mod", "enabled mod id (repeatable)")
		fs.Var(&launchArgs, "arg", "launch argument (repeatable)")
		fs.Var(&presets, "preset", "launch preset (repeatable): "+strings.Join(launchargs.PresetNames(), ", "))
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *name == "" {
			return errors.New("profiles create requires --name")
		}

		profile, warnings, err := service.CreateProfile(ctx, domain.Profile{
			Name:             *name,
			Path:             *output,
			Game:             domain.GameVariant(*game),
			PreferredRuntime: domain.RuntimeKind(*runtime),
			EnabledModIDs:    mods,
			LaunchArguments:  launchArgs,
			LaunchPresets:    presets,
			Description:      *description,
		})
		if err != nil {
			return err
		}
		fmt.Print(stdoutRenderer().renderProfileSaved("create", profile, warnings))
		return nil
	case "import-active":
		fs := flag.NewFlagSet("profiles import-active", flag.ContinueOnError)
		profilePath := fs.String("profile", "", "existing profile path to update")
		name := fs.String("name", "", "profile name to create")
		game := fs.String("game", "wotc", "game variant when creating: xcom2 or wotc")
		runtime := fs.String("runtime", "", "preferred runtime when creating: linux-native or proton")
		description := fs.String("description", "", "profile description when creating")
		output := fs.String("output", "", "profile path override when creating")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}

		var gameSet, runtimeSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "game":
				gameSet = true
			case "runtime":
				runtimeSet = true
			}
		})

		result, err := service.ImportActiveMods(ctx, app.ImportActiveModsRequest{
			ProfilePath:      *profilePath,
			Name:             *name,
			Game:             domain.GameVariant(*game),
			GameSet:          gameSet,
			PreferredRuntime: domain.RuntimeKind(*runtime),
			RuntimeSet:       runtimeSet,
			Description:      *description,
			OutputPath:       *output,
		})
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}

		fmt.Print(stdoutRenderer().renderActiveImport(result))
		return nil
	case "tree":
		fs := flag.NewFlagSet("profiles tree", flag.ContinueOnError)
		profilePath := fs.String("profile", "", "existing profile path to update")
		modID := fs.String("mod", "", "mod id to enable or disable")
		mode := fs.String("mode", "disable", "tree edit mode: enable or disable")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *profilePath == "" {
			return errors.New("profiles tree requires --profile")
		}
		if *modID == "" {
			return errors.New("profiles tree requires --mod")
		}

		result, err := service.EditProfileModTree(ctx, *profilePath, *modID, *mode)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}

		fmt.Print(stdoutRenderer().renderProfileTreeEdit(result))
		return nil
	case "delete":
		if len(args) < 2 {
			return errors.New("profiles delete requires a profile path")
		}
		if err := service.DeleteProfile(ctx, args[1]); err != nil {
			return err
		}
		fmt.Print(stdoutRenderer().document(
			"profiles delete",
			"Removed a launcher-owned profile from disk.",
			[]detailRow{{Label: "Path", Value: args[1]}},
		))
		return nil
	default:
		return errors.New("profiles subcommand must be list, validate, create, import-active, tree, or delete")
	}
}

func runPlan(ctx context.Context, service *app.Service, args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	profilePath := fs.String("profile", "", "profile path")
	dryRun := fs.Bool("dry-run", true, "do not launch, only emit plan")
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profilePath == "" {
		return errors.New("plan requires --profile")
	}

	plan, err := service.Plan(ctx, *profilePath, *dryRun)
	if err != nil {
		return err
	}

	if *jsonOut {
		return printJSON(plan)
	}

	fmt.Print(stdoutRenderer().renderPlan(plan))
	return nil
}

func runDoctor(ctx context.Context, service *app.Service, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	profilePath := fs.String("profile", "", "profile path")
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profilePath == "" {
		return errors.New("doctor requires --profile")
	}

	result, err := service.Doctor(ctx, *profilePath)
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(result)
	}

	fmt.Print(stdoutRenderer().renderDoctorStyled(result))
	return nil
}

func runModConfig(ctx context.Context, service *app.Service, args []string) error {
	if len(args) == 0 {
		return errors.New("modconfig requires a subcommand: list, show, save, apply, remove, or rollback")
	}

	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("modconfig list", flag.ContinueOnError)
		modID := fs.String("mod", "", "mod id")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *modID == "" {
			return errors.New("modconfig list requires --mod")
		}

		files, err := service.ListModConfigFiles(ctx, *modID)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(files)
		}
		fmt.Print(stdoutRenderer().renderModConfigList(*modID, files))
		return nil
	case "show":
		fs := flag.NewFlagSet("modconfig show", flag.ContinueOnError)
		modID := fs.String("mod", "", "mod id")
		relativePath := fs.String("file", "", "relative mod config path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *modID == "" || *relativePath == "" {
			return errors.New("modconfig show requires --mod and --file")
		}

		result, err := service.ReadModConfig(ctx, *modID, *relativePath)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}

		fmt.Print(stdoutRenderer().renderModConfigRead(result))
		return nil
	case "save":
		fs := flag.NewFlagSet("modconfig save", flag.ContinueOnError)
		modID := fs.String("mod", "", "mod id")
		relativePath := fs.String("file", "", "relative mod config path")
		contentFile := fs.String("content-file", "", "path to replacement content; defaults to current disk file")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *modID == "" || *relativePath == "" {
			return errors.New("modconfig save requires --mod and --file")
		}

		content := ""
		if *contentFile != "" {
			body, err := os.ReadFile(*contentFile)
			if err != nil {
				return err
			}
			content = string(body)
		} else {
			current, err := service.ReadModConfig(ctx, *modID, *relativePath)
			if err != nil {
				return err
			}
			content = current.DiskContent
		}

		result, err := service.SaveModConfigOverride(ctx, *modID, *relativePath, content)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}
		fmt.Print(stdoutRenderer().renderModConfigWrite(
			"modconfig save",
			"Saved a launcher-owned override for a mod config file.",
			result,
		))
		return nil
	case "apply":
		fs := flag.NewFlagSet("modconfig apply", flag.ContinueOnError)
		modID := fs.String("mod", "", "mod id")
		relativePath := fs.String("file", "", "relative mod config path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *modID == "" || *relativePath == "" {
			return errors.New("modconfig apply requires --mod and --file")
		}

		result, err := service.ApplyModConfigOverride(ctx, *modID, *relativePath)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}
		fmt.Print(stdoutRenderer().renderModConfigWrite(
			"modconfig apply",
			"Applied a saved mod config override onto disk.",
			result,
		))
		return nil
	case "remove":
		fs := flag.NewFlagSet("modconfig remove", flag.ContinueOnError)
		modID := fs.String("mod", "", "mod id")
		relativePath := fs.String("file", "", "relative mod config path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *modID == "" || *relativePath == "" {
			return errors.New("modconfig remove requires --mod and --file")
		}

		result, err := service.RemoveModConfigOverride(ctx, *modID, *relativePath)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}
		fmt.Print(stdoutRenderer().renderModConfigWrite(
			"modconfig remove",
			"Removed a saved launcher-owned override for a mod config file.",
			result,
		))
		return nil
	case "rollback":
		fs := flag.NewFlagSet("modconfig rollback", flag.ContinueOnError)
		manifestPath := fs.String("manifest", "", "rollback manifest path")
		jsonOut := fs.Bool("json", false, "emit JSON")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *manifestPath == "" {
			return errors.New("modconfig rollback requires --manifest")
		}

		result, err := service.RollbackConfig(ctx, *manifestPath)
		if err != nil {
			return err
		}
		if *jsonOut {
			return printJSON(result)
		}
		fmt.Print(stdoutRenderer().renderConfigRollback(
			"modconfig rollback",
			"Rolled back a prior mod config apply/remove operation.",
			result,
		))
		return nil
	default:
		return errors.New("modconfig subcommand must be list, show, save, apply, remove, or rollback")
	}
}

func runApply(ctx context.Context, service *app.Service, args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	profilePath := fs.String("profile", "", "profile path")
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profilePath == "" {
		return errors.New("apply requires --profile")
	}

	result, err := service.ApplyConfig(ctx, *profilePath)
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(result)
	}

	fmt.Print(stdoutRenderer().renderConfigApply(result))
	return nil
}

func runRollback(ctx context.Context, service *app.Service, args []string) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "", "rollback manifest path")
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *manifestPath == "" {
		return errors.New("rollback requires --manifest")
	}

	result, err := service.RollbackConfig(ctx, *manifestPath)
	if err != nil {
		return err
	}
	if *jsonOut {
		return printJSON(result)
	}

	fmt.Print(stdoutRenderer().renderConfigRollback(
		"rollback",
		"Rolled back a launcher config manifest.",
		result,
	))
	return nil
}

func runLaunch(ctx context.Context, service *app.Service, args []string) error {
	fs := flag.NewFlagSet("launch", flag.ContinueOnError)
	profilePath := fs.String("profile", "", "profile path")
	jsonOut := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *profilePath == "" {
		return errors.New("launch requires --profile")
	}

	result, err := service.Launch(ctx, *profilePath)
	if *jsonOut {
		if jsonErr := printJSON(result); jsonErr != nil {
			return jsonErr
		}
		return err
	}

	fmt.Print(stdoutRenderer().renderLaunch(result))
	return err
}

func runTUI(ctx context.Context, service *app.Service, profilePath string) error {
	data, err := service.Dashboard(ctx, profilePath)
	if err != nil {
		return err
	}
	options := []tea.ProgramOption{}
	if os.Getenv("TMUX") == "" {
		options = append(options, tea.WithAltScreen())
	}
	_, err = tea.NewProgram(tui.NewModel(ctx, service, data), options...).Run()
	return err
}

func printDetect(result domain.DetectionResult) error {
	fmt.Print(stdoutRenderer().renderDetectStyled(result))
	return nil
}

func renderDoctor(result domain.DoctorResult) string {
	var out strings.Builder

	fmt.Fprintf(&out, "Profile: %s\n", result.Profile.Name)
	fmt.Fprintf(&out, "Game: %s\n", result.Profile.Game)
	fmt.Fprintf(&out, "Runtime: %s\n", result.GameInstall.Runtime)
	fmt.Fprintf(&out, "Enabled mods: %d\n", result.EnabledMods)
	fmt.Fprintf(&out, "Scanned mods: %d\n", result.ScannedMods)
	status := "OK"
	if !result.Healthy {
		status = "issues found"
	}
	fmt.Fprintf(&out, "Status: %s\n", status)

	if len(result.Diagnoses) > 0 {
		fmt.Fprintln(&out, "Diagnoses:")
		for _, diagnosis := range result.Diagnoses {
			fmt.Fprintf(&out, "- [%s] %s\n", diagnosis.Severity, diagnosis.Title)
			if diagnosis.Summary != "" {
				fmt.Fprintf(&out, "  %s\n", diagnosis.Summary)
			}
			if len(diagnosis.LikelyMods) > 0 {
				fmt.Fprintf(&out, "  likely culprit: %s\n", formatDoctorDiagnosisMods(diagnosis.LikelyMods))
			}
			if len(diagnosis.AffectedMods) > 0 {
				fmt.Fprintf(&out, "  affected mods: %s\n", formatDoctorDiagnosisMods(diagnosis.AffectedMods))
			}
			for _, evidence := range diagnosis.Evidence {
				fmt.Fprintf(&out, "  evidence: %s\n", evidence)
			}
			for _, suggestion := range diagnosis.Suggestions {
				fmt.Fprintf(&out, "  try: %s\n", suggestion)
			}
		}
	}

	if len(result.BrokenEntries) > 0 {
		fmt.Fprintf(&out, "Broken entries: %d\n", len(result.BrokenEntries))
		for _, entry := range result.BrokenEntries {
			label := entry.ID
			if entry.DisplayName != "" && entry.DisplayName != entry.ID {
				label = fmt.Sprintf("%s (%s)", entry.DisplayName, entry.ID)
			}
			var flags []string
			if entry.Enabled {
				flags = append(flags, "enabled")
			}
			if entry.Missing {
				flags = append(flags, "missing")
			}
			if entry.Recoverable {
				flags = append(flags, "recoverable")
			}
			if entry.WorkshopID != "" {
				flags = append(flags, "workshop:"+entry.WorkshopID)
			}
			if entry.SourceKind != "" {
				flags = append(flags, string(entry.SourceKind))
			}
			if len(flags) > 0 {
				fmt.Fprintf(&out, "- %s [%s]\n", label, strings.Join(flags, ", "))
			} else {
				fmt.Fprintf(&out, "- %s\n", label)
			}
			if entry.Summary != "" {
				fmt.Fprintf(&out, "  %s\n", entry.Summary)
			}
			if entry.Path != "" {
				fmt.Fprintf(&out, "  path: %s\n", entry.Path)
			}
			for _, warning := range entry.Warnings {
				fmt.Fprintf(&out, "  [%s] %s\n", warning.Code, warning.Message)
			}
		}
	}

	if result.WorkingDir != "" || len(result.Command) > 0 || len(result.Environment) > 0 {
		fmt.Fprintln(&out, "Launch debug:")
		if result.WorkingDir != "" {
			fmt.Fprintf(&out, "- working dir: %s\n", result.WorkingDir)
		}
		if len(result.Command) > 0 {
			fmt.Fprintf(&out, "- command: %s\n", strings.Join(result.Command, " "))
		}
		if len(result.Environment) > 0 {
			keys := make([]string, 0, len(result.Environment))
			for key := range result.Environment {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				fmt.Fprintf(&out, "- env %s=%s\n", key, result.Environment[key])
			}
		}
	}

	if len(result.Checks) > 0 {
		fmt.Fprintln(&out, "Checks:")
		for _, check := range result.Checks {
			line := fmt.Sprintf("- [%s] %s: %s", check.Severity, check.Name, check.Message)
			if check.Path != "" {
				line += " (" + check.Path + ")"
			}
			fmt.Fprintln(&out, line)
		}
	}

	if len(result.Logs) > 0 {
		fmt.Fprintln(&out, "Recent logs:")
		for _, log := range result.Logs {
			fmt.Fprintf(&out, "- %s: %s", log.Kind, log.Path)
			if !log.ModifiedAt.IsZero() {
				fmt.Fprintf(&out, " (%s)", log.ModifiedAt.Format("2006-01-02 15:04:05Z"))
			}
			fmt.Fprintln(&out)
			for _, highlight := range log.Highlights {
				fmt.Fprintf(&out, "  %s\n", highlight)
			}
		}
	}

	if len(result.Warnings) > 0 {
		fmt.Fprintln(&out, "Warnings:")
		for _, warning := range result.Warnings {
			fmt.Fprintf(&out, "- [%s] %s\n", warning.Code, warning.Message)
		}
	}

	return out.String()
}

func formatDoctorDiagnosisMods(mods []domain.DoctorDiagnosisMod) string {
	labels := make([]string, 0, len(mods))
	for _, mod := range mods {
		label := mod.ID
		if mod.DisplayName != "" && mod.DisplayName != mod.ID {
			label = fmt.Sprintf("%s (%s)", mod.DisplayName, mod.ID)
		}
		if mod.WorkshopID != "" {
			label += " [workshop:" + mod.WorkshopID + "]"
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, ", ")
}

type installGroup struct {
	Root    string
	Targets []domain.GameInstall
}

func renderDetect(result domain.DetectionResult) string {
	var out strings.Builder

	fmt.Fprintf(&out, "Config: %s\n", result.ConfigPath)
	fmt.Fprintf(&out, "State: %s\n", result.StatePath)
	fmt.Fprintf(&out, "Cache: %s\n", result.CachePath)
	fmt.Fprintf(&out, "Detected installs: %s\n", formatInstallSummary(result.Installs))

	for index, group := range groupInstalls(result.Installs) {
		fmt.Fprintf(&out, "\nInstall %d\t%s\n", index+1, group.Root)
		fmt.Fprintln(&out, "  targets:")
		for _, install := range group.Targets {
			fmt.Fprintf(&out, "  - %s\t%s\n", install.Variant, install.Runtime)
			if install.ExecutablePath != "" {
				fmt.Fprintf(&out, "    executable\t%s\n", install.ExecutablePath)
			}
			if install.ConfigRoot != "" {
				fmt.Fprintf(&out, "    config\t%s\n", install.ConfigRoot)
			}
			if install.Proton != nil {
				fmt.Fprintf(&out, "    proton-prefix\t%s\n", install.Proton.PrefixPath)
				if install.Proton.ProtonPath != "" {
					fmt.Fprintf(&out, "    proton-binary\t%s\n", install.Proton.ProtonPath)
				}
			}
		}

		modRoots := groupModRoots(group.Targets)
		if len(modRoots) > 0 {
			fmt.Fprintln(&out, "  mod-roots:")
			for _, source := range modRoots {
				fmt.Fprintf(&out, "  - %s\t%s\n", source.Kind, source.Root)
			}
		}
	}

	if len(result.Warnings) > 0 {
		fmt.Fprintln(&out, "Warnings:")
		for _, warning := range result.Warnings {
			fmt.Fprintf(&out, "- [%s] %s\n", warning.Code, warning.Message)
		}
	}

	return out.String()
}

func formatInstallSummary(installs []domain.GameInstall) string {
	return fmt.Sprintf("%d physical, %d launch targets", len(groupInstalls(installs)), len(installs))
}

func groupInstalls(installs []domain.GameInstall) []installGroup {
	grouped := map[string][]domain.GameInstall{}
	for _, install := range installs {
		grouped[install.Root] = append(grouped[install.Root], install)
	}

	roots := make([]string, 0, len(grouped))
	for root := range grouped {
		roots = append(roots, root)
	}
	sort.Strings(roots)

	out := make([]installGroup, 0, len(roots))
	for _, root := range roots {
		targets := grouped[root]
		slices.SortFunc(targets, compareInstallTargets)
		out = append(out, installGroup{
			Root:    root,
			Targets: targets,
		})
	}

	return out
}

func compareInstallTargets(a, b domain.GameInstall) int {
	if cmp := compareGameVariant(a.Variant, b.Variant); cmp != 0 {
		return cmp
	}
	if cmp := compareRuntime(a.Runtime, b.Runtime); cmp != 0 {
		return cmp
	}
	return strings.Compare(a.ExecutablePath, b.ExecutablePath)
}

func compareGameVariant(a, b domain.GameVariant) int {
	return compareByOrder(string(a), string(b), []string{
		string(domain.GameVariantXCOM2),
		string(domain.GameVariantWOTC),
	})
}

func compareRuntime(a, b domain.RuntimeKind) int {
	return compareByOrder(string(a), string(b), []string{
		string(domain.RuntimeLinuxNative),
		string(domain.RuntimeProton),
	})
}

func compareByOrder(a, b string, order []string) int {
	index := map[string]int{}
	for i, value := range order {
		index[value] = i
	}

	aIndex, aOK := index[a]
	bIndex, bOK := index[b]
	switch {
	case aOK && bOK && aIndex != bIndex:
		if aIndex < bIndex {
			return -1
		}
		return 1
	case aOK && !bOK:
		return -1
	case !aOK && bOK:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

func groupModRoots(installs []domain.GameInstall) []domain.ModSource {
	seen := map[string]struct{}{}
	out := make([]domain.ModSource, 0)
	for _, install := range installs {
		for _, source := range install.ModRoots {
			key := string(source.Kind) + "|" + source.Root
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, source)
		}
	}

	slices.SortFunc(out, func(a, b domain.ModSource) int {
		if cmp := strings.Compare(string(a.Kind), string(b.Kind)); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Root, b.Root)
	})
	return out
}

func printJSON(value any) error {
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func usageError(command string) error {
	return fmt.Errorf("unknown command %q (supported: help, version, detect, scan, profiles, modconfig, doctor, plan, apply, rollback, launch, steam, tui)", command)
}
