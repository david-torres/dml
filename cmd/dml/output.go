package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/david-torres/dml/internal/domain"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

type cliRenderer struct {
	styled        bool
	appStyle      lipgloss.Style
	titleStyle    lipgloss.Style
	subtitleStyle lipgloss.Style
	sectionStyle  lipgloss.Style
	labelStyle    lipgloss.Style
	valueStyle    lipgloss.Style
	mutedStyle    lipgloss.Style
	codeStyle     lipgloss.Style
	okStyle       lipgloss.Style
	infoStyle     lipgloss.Style
	warnStyle     lipgloss.Style
	errorStyle    lipgloss.Style
}

type detailRow struct {
	Label string
	Value string
}

func stdoutRenderer() cliRenderer {
	return newCLIRenderer(shouldStyleOutput(os.Stdout))
}

func stderrRenderer() cliRenderer {
	return newCLIRenderer(shouldStyleOutput(os.Stderr))
}

func shouldStyleOutput(file *os.File) bool {
	if file == nil {
		return false
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return term.IsTerminal(int(file.Fd()))
}

func newCLIRenderer(styled bool) cliRenderer {
	return cliRenderer{
		styled: styled,
		appStyle: lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#c9b27c")),
		titleStyle: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#e7e1d3")),
		subtitleStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#aeb8c1")),
		sectionStyle: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, false, true).
			BorderForeground(lipgloss.Color("#7c8f74")).
			PaddingLeft(1),
		labelStyle: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#c9b27c")),
		valueStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#e7e1d3")),
		mutedStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#aeb8c1")),
		codeStyle: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#3f4b57")).
			Padding(0, 1),
		okStyle: lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#7c8f74")),
		infoStyle: lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#7fa4a8")),
		warnStyle: lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#d1a25f")),
		errorStyle: lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#c46b4f")),
	}
}

func (r cliRenderer) renderError(err error) string {
	text := "error: " + err.Error()
	if !r.styled {
		return text
	}
	return lipgloss.JoinHorizontal(lipgloss.Center, r.errorStyle.Render("error"), " ", r.valueStyle.Render(err.Error()))
}

func (r cliRenderer) document(title, subtitle string, rows []detailRow, sections ...string) string {
	parts := []string{r.header(title, subtitle)}
	if block := r.details(rows); block != "" {
		parts = append(parts, block)
	}
	for _, section := range sections {
		if strings.TrimSpace(section) == "" {
			continue
		}
		parts = append(parts, section)
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func (r cliRenderer) header(title, subtitle string) string {
	if !r.styled {
		if subtitle == "" {
			return title
		}
		return title + "\n" + subtitle
	}
	line := lipgloss.JoinHorizontal(lipgloss.Center, r.appStyle.Render("dml"), " ", r.titleStyle.Render(title))
	if subtitle == "" {
		return line
	}
	return lipgloss.JoinVertical(lipgloss.Left, line, r.subtitleStyle.Render(subtitle))
}

func (r cliRenderer) details(rows []detailRow) string {
	if len(rows) == 0 {
		return ""
	}
	width := 0
	for _, row := range rows {
		if row.Label == "" || row.Value == "" {
			continue
		}
		if len(row.Label) > width {
			width = len(row.Label)
		}
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Label == "" || row.Value == "" {
			continue
		}
		label := padRight(row.Label, width)
		if r.styled {
			lines = append(lines, r.labelStyle.Render(label)+"  "+r.valueStyle.Render(row.Value))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %s", row.Label, row.Value))
	}
	return strings.Join(lines, "\n")
}

func (r cliRenderer) section(title string, lines ...string) string {
	content := r.lines(lines...)
	if content == "" {
		return ""
	}
	if !r.styled {
		return title + ":\n" + content
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		r.labelStyle.Render(title),
		r.sectionStyle.Render(content),
	)
}

func (r cliRenderer) lines(lines ...string) string {
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		filtered = append(filtered, line)
	}
	return strings.Join(filtered, "\n")
}

func (r cliRenderer) bullet(text string) string {
	parts := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		return ""
	}
	lines := []string{"- " + parts[0]}
	for _, line := range parts[1:] {
		lines = append(lines, "  "+line)
	}
	return strings.Join(lines, "\n")
}

func (r cliRenderer) bullets(items []string) string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		lines = append(lines, r.bullet(item))
	}
	return strings.Join(lines, "\n")
}

func (r cliRenderer) badge(label string, severity domain.WarningSeverity) string {
	if !r.styled {
		return "[" + label + "]"
	}
	switch severity {
	case domain.WarningSeverityError:
		return r.errorStyle.Render(label)
	case domain.WarningSeverityWarning:
		return r.warnStyle.Render(label)
	case domain.WarningSeverityInfo:
		return r.infoStyle.Render(label)
	default:
		return r.okStyle.Render(label)
	}
}

func (r cliRenderer) warningText(warning domain.ScanWarning) string {
	head := fmt.Sprintf("%s %s", r.badge(string(warning.Severity), warning.Severity), warning.Message)
	if !r.styled {
		head = fmt.Sprintf("[%s] %s", warning.Code, warning.Message)
	}
	meta := []string{}
	if warning.Code != "" && r.styled {
		meta = append(meta, "code="+warning.Code)
	}
	if warning.ModID != "" {
		meta = append(meta, "mod="+warning.ModID)
	}
	if warning.Path != "" {
		meta = append(meta, warning.Path)
	}
	if len(meta) == 0 {
		return head
	}
	extra := strings.Join(meta, " | ")
	if r.styled {
		return head + "\n" + r.mutedStyle.Render(extra)
	}
	return head + " (" + extra + ")"
}

func (r cliRenderer) warningsSection(warnings []domain.ScanWarning) string {
	if len(warnings) == 0 {
		return ""
	}
	items := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		items = append(items, r.warningText(warning))
	}
	return r.section("Warnings", r.bullets(items))
}

func (r cliRenderer) codeBlock(title, body string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	if !r.styled {
		return fmt.Sprintf("== %s ==\n%s", title, body)
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		r.mutedStyle.Render(title),
		r.codeStyle.Render(strings.TrimRight(body, "\n")),
	)
}

func (r cliRenderer) renderScan(result domain.ScanResult) string {
	warnings := append([]domain.ScanWarning{}, result.Detected.Warnings...)
	warnings = append(warnings, result.Warnings...)

	modItems := make([]string, 0, len(result.Mods))
	for _, mod := range result.Mods {
		label := mod.DisplayName
		if label == "" {
			label = mod.ID
		}
		meta := []string{mod.ID, string(mod.Source.Kind)}
		if mod.WorkshopID != "" {
			meta = append(meta, "workshop:"+mod.WorkshopID)
		}
		if mod.Version != "" {
			meta = append(meta, "version "+mod.Version)
		}
		if len(mod.ParseWarnings) > 0 {
			meta = append(meta, strconv.Itoa(len(mod.ParseWarnings))+" parse warnings")
		}
		modItems = append(modItems, label+"\n"+strings.Join(meta, " | "))
	}

	recoverableItems := make([]string, 0, len(result.RecoverableMods))
	for _, mod := range result.RecoverableMods {
		label := mod.DisplayName
		if label == "" {
			label = mod.ID
		}
		meta := []string{mod.ID}
		if mod.WorkshopID != "" {
			meta = append(meta, "workshop:"+mod.WorkshopID)
		}
		if mod.Installed {
			meta = append(meta, "installed")
		}
		if mod.Loaded {
			meta = append(meta, "loaded")
		}
		if !mod.LastSeenAt.IsZero() {
			meta = append(meta, "last-seen "+mod.LastSeenAt.Format("2006-01-02"))
		}
		recoverableItems = append(recoverableItems, label+"\n"+strings.Join(meta, " | "))
	}

	return r.document(
		"scan",
		"Inventory summary across detected installs and mod roots.",
		[]detailRow{
			{Label: "Installs", Value: formatInstallSummary(result.Detected.Installs)},
			{Label: "Mods", Value: strconv.Itoa(len(result.Mods))},
			{Label: "Recoverable", Value: strconv.Itoa(len(result.RecoverableMods))},
			{Label: "Warnings", Value: strconv.Itoa(len(warnings))},
		},
		r.section("Mods", r.bullets(modItems)),
		r.section("Recoverable Workshop Matches", r.bullets(recoverableItems)),
		r.warningsSection(warnings),
	)
}

func (r cliRenderer) renderProfilesList(profileDir string, profiles []domain.Profile) string {
	if len(profiles) == 0 {
		return r.document(
			"profiles list",
			"Launcher-owned profiles in the local dml store.",
			[]detailRow{{Label: "Directory", Value: profileDir}},
			r.section("Profiles", "No profiles found."),
		)
	}

	items := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		meta := []string{string(profile.Game), formatRuntime(profile.PreferredRuntime), strconv.Itoa(len(profile.EnabledModIDs)) + " mods"}
		items = append(items, profile.Name+"\n"+strings.Join(meta, " | ")+"\n"+profile.Path)
	}

	return r.document(
		"profiles list",
		"Launcher-owned profiles in the local dml store.",
		[]detailRow{
			{Label: "Directory", Value: profileDir},
			{Label: "Profiles", Value: strconv.Itoa(len(profiles))},
		},
		r.section("Profiles", r.bullets(items)),
	)
}

func (r cliRenderer) renderProfileValidation(profile domain.Profile, warnings []domain.ScanWarning) string {
	status := "ok"
	if len(warnings) > 0 {
		status = "warnings"
	}
	return r.document(
		"profiles validate",
		"Schema and launcher-owned profile validation.",
		[]detailRow{
			{Label: "Name", Value: profile.Name},
			{Label: "Game", Value: string(profile.Game)},
			{Label: "Runtime", Value: formatRuntime(profile.PreferredRuntime)},
			{Label: "Enabled Mods", Value: strconv.Itoa(len(profile.EnabledModIDs))},
			{Label: "Status", Value: status},
		},
		r.warningsSection(warnings),
	)
}

func (r cliRenderer) renderProfileSaved(action string, profile domain.Profile, warnings []domain.ScanWarning) string {
	rows := []detailRow{
		{Label: "Action", Value: action},
		{Label: "Name", Value: profile.Name},
		{Label: "Game", Value: string(profile.Game)},
		{Label: "Runtime", Value: formatRuntime(profile.PreferredRuntime)},
		{Label: "Path", Value: profile.Path},
		{Label: "Enabled Mods", Value: strconv.Itoa(len(profile.EnabledModIDs))},
	}
	if len(profile.LaunchPresets) > 0 {
		rows = append(rows, detailRow{Label: "Presets", Value: strings.Join(profile.LaunchPresets, ", ")})
	}
	if len(profile.LaunchArguments) > 0 {
		rows = append(rows, detailRow{Label: "Args", Value: strings.Join(profile.LaunchArguments, " ")})
	}
	return r.document("profiles "+action, "Profile write completed.", rows, r.warningsSection(warnings))
}

func (r cliRenderer) renderActiveImport(result domain.ActiveModsImportResult) string {
	rows := []detailRow{
		{Label: "Mode", Value: result.Mode},
		{Label: "Name", Value: result.Profile.Name},
		{Label: "Game", Value: string(result.Profile.Game)},
		{Label: "Runtime", Value: formatRuntime(result.Profile.PreferredRuntime)},
		{Label: "Path", Value: result.Profile.Path},
		{Label: "Imported Mods", Value: strconv.Itoa(len(result.ActiveMods.ModIDs))},
	}
	if len(result.ActiveMods.Sources) > 0 {
		rows = append(rows, detailRow{Label: "Sources", Value: strings.Join(result.ActiveMods.Sources, ", ")})
	}
	items := make([]string, 0, len(result.ActiveMods.ModIDs))
	for _, modID := range result.ActiveMods.ModIDs {
		items = append(items, modID)
	}
	return r.document(
		"profiles import-active",
		"Imported the currently active game config into a launcher-owned profile.",
		rows,
		r.section("Imported Mods", r.bullets(items)),
		r.warningsSection(result.ActiveMods.Warnings),
	)
}

func (r cliRenderer) renderProfileTreeEdit(result domain.ProfileModTreeEditResult) string {
	added := make([]string, 0, len(result.AddedModIDs))
	for _, modID := range result.AddedModIDs {
		added = append(added, modID)
	}
	removed := make([]string, 0, len(result.RemovedModIDs))
	for _, modID := range result.RemovedModIDs {
		removed = append(removed, modID)
	}
	return r.document(
		"profiles tree",
		"Dependency-aware enable and disable edits for a profile's mod tree.",
		[]detailRow{
			{Label: "Profile", Value: result.Profile.Name},
			{Label: "Path", Value: result.Profile.Path},
			{Label: "Mode", Value: result.Mode},
			{Label: "Requested Mod", Value: result.RequestedModID},
			{Label: "Changed", Value: strconv.FormatBool(result.Changed)},
		},
		r.section("Added Mods", r.bullets(added)),
		r.section("Removed Mods", r.bullets(removed)),
		r.warningsSection(result.Warnings),
	)
}

func (r cliRenderer) renderPlan(plan domain.LaunchPlan) string {
	rows := []detailRow{
		{Label: "Profile", Value: plan.Profile.Name},
		{Label: "Game", Value: string(plan.Profile.Game)},
		{Label: "Runtime", Value: string(plan.GameInstall.Runtime)},
		{Label: "Dry Run", Value: strconv.FormatBool(plan.DryRun)},
		{Label: "Selected Mods", Value: strconv.Itoa(len(plan.SelectedMods))},
	}
	if plan.WorkingDir != "" {
		rows = append(rows, detailRow{Label: "Working Dir", Value: plan.WorkingDir})
	}

	commandBody := "unresolved"
	if len(plan.Command) > 0 {
		commandBody = strings.Join(plan.Command, " ")
	}

	var envLines []string
	if len(plan.Environment) > 0 {
		keys := make([]string, 0, len(plan.Environment))
		for key := range plan.Environment {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			envLines = append(envLines, key+"="+plan.Environment[key])
		}
	}

	var missing []string
	for _, item := range plan.MissingDetails {
		label := item.ID
		if item.DisplayName != "" {
			label = item.DisplayName
		}
		meta := []string{}
		if item.WorkshopID != "" {
			meta = append(meta, "workshop:"+item.WorkshopID)
		}
		if item.Recoverable {
			meta = append(meta, "recoverable")
		}
		if len(meta) > 0 {
			label += "\n" + strings.Join(meta, " | ")
		}
		missing = append(missing, label)
	}

	previews := make([]string, 0, len(plan.ConfigPreview))
	for _, preview := range plan.ConfigPreview {
		previews = append(previews, r.codeBlock(preview.Path, preview.Content))
	}

	return r.document(
		"plan",
		"Launch plan preview, config diff, and runtime wiring.",
		rows,
		r.section("Command", commandBody),
		r.section("Environment", strings.Join(envLines, "\n")),
		r.section("Missing Dependencies", r.bullets(missing)),
		r.section("Config Preview", strings.Join(previews, "\n\n")),
		r.warningsSection(plan.Warnings),
	)
}

func (r cliRenderer) renderModConfigList(modID string, files []domain.ModConfigFile) string {
	if len(files) == 0 {
		return r.document(
			"modconfig list",
			"Enumerated editable config files for a specific mod.",
			[]detailRow{{Label: "Mod", Value: modID}},
			r.section("Files", "No mod config files found."),
		)
	}
	items := make([]string, 0, len(files))
	for _, file := range files {
		label := file.RelativePath
		meta := []string{file.Path}
		if file.HasOverride {
			meta = append(meta, "saved override")
		}
		items = append(items, label+"\n"+strings.Join(meta, " | "))
	}
	return r.document(
		"modconfig list",
		"Enumerated editable config files for a specific mod.",
		[]detailRow{
			{Label: "Mod", Value: modID},
			{Label: "Files", Value: strconv.Itoa(len(files))},
		},
		r.section("Files", r.bullets(items)),
	)
}

func (r cliRenderer) renderModConfigRead(result domain.ModConfigReadResult) string {
	rows := []detailRow{
		{Label: "File", Value: result.File.Path},
		{Label: "Override", Value: strconv.FormatBool(result.File.HasOverride)},
	}
	return r.document(
		"modconfig show",
		"Disk content and launcher-saved override for a mod config file.",
		rows,
		r.section("Disk", r.codeBlock(result.File.RelativePath, result.DiskContent)),
		r.section("Saved Override", r.codeBlock(result.File.OverridePath, result.OverrideContent)),
	)
}

func (r cliRenderer) renderModConfigWrite(title, subtitle string, result domain.ModConfigWriteResult) string {
	backupItems := make([]string, 0, len(result.Backups))
	for _, backup := range result.Backups {
		if backup.Existed {
			backupItems = append(backupItems, backup.OriginalPath+"\n"+backup.BackupPath)
			continue
		}
		backupItems = append(backupItems, backup.OriginalPath+"\ncreated without previous file")
	}
	return r.document(
		title,
		subtitle,
		[]detailRow{
			{Label: "Action", Value: result.Action},
			{Label: "File", Value: result.File.Path},
			{Label: "Manifest", Value: result.ManifestPath},
		},
		r.section("Backups", r.bullets(backupItems)),
	)
}

func (r cliRenderer) renderConfigApply(result domain.ConfigApplyResult) string {
	writeItems := make([]string, 0, len(result.Writes))
	for _, write := range result.Writes {
		writeItems = append(writeItems, write.Path)
	}
	backupItems := make([]string, 0, len(result.Backups))
	for _, backup := range result.Backups {
		if backup.Existed {
			backupItems = append(backupItems, backup.OriginalPath+"\n"+backup.BackupPath)
			continue
		}
		backupItems = append(backupItems, backup.OriginalPath+"\ncreated without previous file")
	}
	return r.document(
		"apply",
		"Applied launcher-owned config files to the selected install.",
		[]detailRow{
			{Label: "Profile", Value: result.Profile.Name},
			{Label: "Game", Value: string(result.Profile.Game)},
			{Label: "Runtime", Value: string(result.GameInstall.Runtime)},
			{Label: "Manifest", Value: result.ManifestPath},
		},
		r.section("Writes", r.bullets(writeItems)),
		r.section("Backups", r.bullets(backupItems)),
		r.warningsSection(result.Warnings),
	)
}

func (r cliRenderer) renderConfigRollback(title, subtitle string, result domain.ConfigRollbackResult) string {
	items := make([]string, 0, len(result.Restored))
	for _, restored := range result.Restored {
		action := "removed"
		if restored.Existed {
			action = "restored"
		}
		items = append(items, restored.OriginalPath+"\n"+action)
	}
	return r.document(
		title,
		subtitle,
		[]detailRow{
			{Label: "Manifest", Value: result.ManifestPath},
			{Label: "Entries", Value: strconv.Itoa(len(result.Restored))},
		},
		r.section("Changes", r.bullets(items)),
	)
}

func (r cliRenderer) renderLaunch(result domain.LaunchExecutionResult) string {
	rows := []detailRow{
		{Label: "Profile", Value: result.Plan.Profile.Name},
		{Label: "Runtime", Value: string(result.Plan.GameInstall.Runtime)},
		{Label: "Exit Code", Value: strconv.Itoa(result.ExitCode)},
	}
	if !result.StartedAt.IsZero() {
		rows = append(rows, detailRow{Label: "Started", Value: result.StartedAt.Format(time.RFC3339)})
	}
	if !result.FinishedAt.IsZero() {
		rows = append(rows, detailRow{Label: "Finished", Value: result.FinishedAt.Format(time.RFC3339)})
	}
	if !result.StartedAt.IsZero() && !result.FinishedAt.IsZero() {
		rows = append(rows, detailRow{Label: "Duration", Value: result.FinishedAt.Sub(result.StartedAt).Round(time.Second).String()})
	}
	if result.AppliedConfig != nil {
		rows = append(rows, detailRow{Label: "Manifest", Value: result.AppliedConfig.ManifestPath})
	}

	var envLines []string
	if len(result.Plan.Environment) > 0 {
		keys := make([]string, 0, len(result.Plan.Environment))
		for key := range result.Plan.Environment {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			envLines = append(envLines, key+"="+result.Plan.Environment[key])
		}
	}

	return r.document(
		"launch",
		"Executed the selected plan and captured the launcher result.",
		rows,
		r.section("Command", strings.Join(result.Plan.Command, " ")),
		r.section("Working Directory", result.Plan.WorkingDir),
		r.section("Environment", strings.Join(envLines, "\n")),
		r.warningsSection(result.Plan.Warnings),
	)
}

func (r cliRenderer) renderDetectStyled(result domain.DetectionResult) string {
	installSections := make([]string, 0, len(result.Installs))
	for index, group := range groupInstalls(result.Installs) {
		targets := make([]string, 0, len(group.Targets))
		for _, install := range group.Targets {
			lines := []string{fmt.Sprintf("%s | %s", install.Variant, install.Runtime)}
			if install.ExecutablePath != "" {
				lines = append(lines, "executable: "+install.ExecutablePath)
			}
			if install.ConfigRoot != "" {
				lines = append(lines, "config: "+install.ConfigRoot)
			}
			if install.Proton != nil {
				lines = append(lines, "proton-prefix: "+install.Proton.PrefixPath)
				if install.Proton.ProtonPath != "" {
					lines = append(lines, "proton-binary: "+install.Proton.ProtonPath)
				}
			}
			targets = append(targets, strings.Join(lines, "\n"))
		}

		lines := []string{"root: " + group.Root}
		if targetBlock := r.bullets(targets); targetBlock != "" {
			lines = append(lines, "targets:", targetBlock)
		}
		modRoots := groupModRoots(group.Targets)
		if len(modRoots) > 0 {
			rootLines := make([]string, 0, len(modRoots))
			for _, source := range modRoots {
				rootLines = append(rootLines, fmt.Sprintf("%s | %s", source.Kind, source.Root))
			}
			lines = append(lines, "mod-roots:", r.bullets(rootLines))
		}
		installSections = append(installSections, r.section(fmt.Sprintf("Install %d", index+1), r.lines(lines...)))
	}

	sections := append([]string{}, installSections...)
	if warnings := r.warningsSection(result.Warnings); warnings != "" {
		sections = append(sections, warnings)
	}

	return r.document(
		"detect",
		"Resolved config paths, install roots, runtimes, and mod sources.",
		[]detailRow{
			{Label: "Config", Value: result.ConfigPath},
			{Label: "State", Value: result.StatePath},
			{Label: "Cache", Value: result.CachePath},
			{Label: "Installs", Value: formatInstallSummary(result.Installs)},
		},
		sections...,
	)
}

func (r cliRenderer) renderDoctorStyled(result domain.DoctorResult) string {
	status := "ok"
	if !result.Healthy {
		status = "issues found"
	}

	diagnoses := make([]string, 0, len(result.Diagnoses))
	for _, diagnosis := range result.Diagnoses {
		lines := []string{fmt.Sprintf("%s %s", r.badge(string(diagnosis.Severity), diagnosis.Severity), diagnosis.Title)}
		if diagnosis.Summary != "" {
			lines = append(lines, diagnosis.Summary)
		}
		if len(diagnosis.LikelyMods) > 0 {
			lines = append(lines, "likely culprit: "+formatDoctorDiagnosisMods(diagnosis.LikelyMods))
		}
		if len(diagnosis.AffectedMods) > 0 {
			lines = append(lines, "affected mods: "+formatDoctorDiagnosisMods(diagnosis.AffectedMods))
		}
		for _, evidence := range diagnosis.Evidence {
			lines = append(lines, "evidence: "+evidence)
		}
		for _, suggestion := range diagnosis.Suggestions {
			lines = append(lines, "try: "+suggestion)
		}
		diagnoses = append(diagnoses, strings.Join(lines, "\n"))
	}

	broken := make([]string, 0, len(result.BrokenEntries))
	for _, entry := range result.BrokenEntries {
		label := entry.ID
		if entry.DisplayName != "" && entry.DisplayName != entry.ID {
			label = fmt.Sprintf("%s (%s)", entry.DisplayName, entry.ID)
		}
		flags := []string{}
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
		lines := []string{label}
		if len(flags) > 0 {
			lines = append(lines, strings.Join(flags, " | "))
		}
		if entry.Summary != "" {
			lines = append(lines, entry.Summary)
		}
		if entry.Path != "" {
			lines = append(lines, entry.Path)
		}
		for _, warning := range entry.Warnings {
			lines = append(lines, warning.Message)
		}
		broken = append(broken, strings.Join(lines, "\n"))
	}

	launch := []string{}
	if result.WorkingDir != "" {
		launch = append(launch, "working dir: "+result.WorkingDir)
	}
	if len(result.Command) > 0 {
		launch = append(launch, "command: "+strings.Join(result.Command, " "))
	}
	if len(result.Environment) > 0 {
		keys := make([]string, 0, len(result.Environment))
		for key := range result.Environment {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			launch = append(launch, key+"="+result.Environment[key])
		}
	}

	checks := make([]string, 0, len(result.Checks))
	for _, check := range result.Checks {
		line := fmt.Sprintf("%s %s: %s", r.badge(string(check.Severity), check.Severity), check.Name, check.Message)
		if check.Path != "" {
			line += "\n" + check.Path
		}
		checks = append(checks, line)
	}

	logs := make([]string, 0, len(result.Logs))
	for _, log := range result.Logs {
		lines := []string{log.Kind + ": " + log.Path}
		if !log.ModifiedAt.IsZero() {
			lines = append(lines, log.ModifiedAt.Format("2006-01-02 15:04:05Z"))
		}
		lines = append(lines, log.Highlights...)
		logs = append(logs, strings.Join(lines, "\n"))
	}

	return r.document(
		"doctor",
		"Health checks, broken entries, recent log hints, and launch diagnostics.",
		[]detailRow{
			{Label: "Profile", Value: result.Profile.Name},
			{Label: "Game", Value: string(result.Profile.Game)},
			{Label: "Runtime", Value: string(result.GameInstall.Runtime)},
			{Label: "Enabled Mods", Value: strconv.Itoa(result.EnabledMods)},
			{Label: "Scanned Mods", Value: strconv.Itoa(result.ScannedMods)},
			{Label: "Status", Value: status},
		},
		r.section("Diagnoses", r.bullets(diagnoses)),
		r.section("Broken Entries", r.bullets(broken)),
		r.section("Launch Debug", strings.Join(launch, "\n")),
		r.section("Checks", r.bullets(checks)),
		r.section("Recent Logs", r.bullets(logs)),
		r.warningsSection(result.Warnings),
	)
}

func formatRuntime(runtime domain.RuntimeKind) string {
	if runtime == "" {
		return "auto"
	}
	return string(runtime)
}

func padRight(value string, width int) string {
	padding := width - lipgloss.Width(value)
	if padding <= 0 {
		return value
	}
	return value + strings.Repeat(" ", padding)
}
