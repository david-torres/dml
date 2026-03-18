package tui

import (
	"fmt"
	"strings"

	"github.com/david-torres/dml/internal/domain"

	"github.com/charmbracelet/lipgloss"
)

type layoutMetrics struct {
	bodyWidth  int
	bodyHeight int
	wide       bool
}

func computeLayout(totalWidth, totalHeight int) layoutMetrics {
	bodyWidth := 112
	if totalWidth > 0 {
		bodyWidth = maxInt(76, totalWidth-6)
	}

	bodyHeight := 24
	if totalHeight > 0 {
		bodyHeight = maxInt(14, totalHeight-14)
	}

	return layoutMetrics{
		bodyWidth:  bodyWidth,
		bodyHeight: bodyHeight,
		wide:       bodyWidth >= 118,
	}
}

func (l layoutMetrics) contentWidth(panelWidth int) int {
	return maxInt(18, panelWidth-6)
}

func (l layoutMetrics) modListWidth() int {
	if !l.wide {
		return l.bodyWidth
	}
	return clampInt(42, 72, l.bodyWidth*56/100)
}

func (l layoutMetrics) inspectorWidth() int {
	if !l.wide {
		return l.bodyWidth
	}
	return maxInt(34, l.bodyWidth-l.modListWidth()-1)
}

func (l layoutMetrics) profileListWidth() int {
	if !l.wide {
		return l.bodyWidth
	}
	return clampInt(34, 52, l.bodyWidth*34/100)
}

func (l layoutMetrics) planWidth() int {
	if !l.wide {
		return l.bodyWidth
	}
	return maxInt(40, l.bodyWidth-l.profileListWidth()-1)
}

func (l layoutMetrics) diagnosticsWidth() int {
	if !l.wide {
		return l.bodyWidth
	}
	return clampInt(54, 76, l.bodyWidth*62/100)
}

func (l layoutMetrics) diagnosticsSideWidth() int {
	if !l.wide {
		return l.bodyWidth
	}
	return maxInt(30, l.bodyWidth-l.diagnosticsWidth()-1)
}

func (l layoutMetrics) modListViewportHeight() int {
	if l.wide {
		return maxInt(8, l.bodyHeight-8)
	}
	return maxInt(7, l.bodyHeight/2-5)
}

func (l layoutMetrics) inspectorViewportHeight() int {
	if l.wide {
		return maxInt(8, l.bodyHeight-8)
	}
	return maxInt(7, l.bodyHeight-l.modListViewportHeight()-10)
}

func (l layoutMetrics) profileListViewportHeight() int {
	if l.wide {
		return maxInt(8, l.bodyHeight-8)
	}
	return maxInt(6, l.bodyHeight/2-5)
}

func (l layoutMetrics) planViewportHeight() int {
	if l.wide {
		return maxInt(8, l.bodyHeight-16)
	}
	return maxInt(7, l.bodyHeight-l.profileListViewportHeight()-12)
}

func (l layoutMetrics) diagnosticsViewportHeight() int {
	if l.wide {
		return maxInt(10, l.bodyHeight-8)
	}
	return maxInt(10, l.bodyHeight-8)
}

var (
	tabStyle = lipgloss.NewStyle().
			Padding(0, 1).
			MarginRight(1).
			Foreground(lipgloss.Color("#d8d1be")).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#54606b"))

	activeTabStyle = tabStyle.
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#c9b27c")).
			BorderForeground(lipgloss.Color("#c9b27c")).
			Bold(true)

	chipStyle = lipgloss.NewStyle().
			Padding(0, 1).
			MarginRight(1).
			Foreground(lipgloss.Color("#c3ccd5")).
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("#485562"))

	activeChipStyle = chipStyle.
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#7c8f74")).
			BorderForeground(lipgloss.Color("#7c8f74")).
			Bold(true)

	subtleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#aeb8c1"))

	sectionTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#e7e1d3"))
)

func renderAppView(m Model) string {
	header := headerStyle.Width(m.layout.bodyWidth).Render("dml | responsive launcher workflow")
	tabs := renderWorkspaceTabs(m)
	lane := renderStatusLane(m)
	body := renderWorkspaceBody(m)
	footer := footerStyle.Width(m.layout.bodyWidth).Render(renderKeyHelp(m))

	return docStyle.Render(lipgloss.JoinVertical(lipgloss.Left, header, tabs, lane, body, footer))
}

func renderWorkspaceTabs(m Model) string {
	tabs := []string{
		renderWorkspaceTab("1 Mods", workspaceMods, m.workspace),
		renderWorkspaceTab("2 Diagnostics", workspaceDiagnostics, m.workspace),
		renderWorkspaceTab("3 Profiles", workspaceProfiles, m.workspace),
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, tabs...)
}

func renderWorkspaceTab(label string, current, active workspaceTab) string {
	style := tabStyle
	if current == active {
		style = activeTabStyle
	}
	return style.Render(label)
}

func renderStatusLane(m Model) string {
	statusWidth := m.layout.bodyWidth
	summaryWidth := m.layout.bodyWidth
	if m.layout.wide {
		statusWidth = clampInt(42, 68, m.layout.bodyWidth*58/100)
		summaryWidth = maxInt(28, m.layout.bodyWidth-statusWidth-1)
	}

	statusLines := []string{
		sectionTitleStyle.Render("Status"),
		m.statusLine(),
	}
	if m.busy {
		statusLines = append(statusLines, subtleStyle.Render("Background task in progress; only quit is available."))
	}

	statusPanel := panelWidthStyle(statusWidth, false).Render(strings.Join(statusLines, "\n\n"))
	summaryPanel := panelWidthStyle(summaryWidth, false).Render(statusSummaryView(m.data, m.lastManifestPath, m.lastLaunchExitCode))
	if m.layout.wide {
		return lipgloss.JoinHorizontal(lipgloss.Top, statusPanel, summaryPanel)
	}
	return lipgloss.JoinVertical(lipgloss.Left, statusPanel, summaryPanel)
}

func renderWorkspaceBody(m Model) string {
	switch m.workspace {
	case workspaceDiagnostics:
		return renderDiagnosticsWorkspace(m)
	case workspaceProfiles:
		return renderProfilesWorkspace(m)
	default:
		return renderModsWorkspace(m)
	}
}

func renderModsWorkspace(m Model) string {
	filters := []string{
		renderFilterChip(m, modFilterAll),
		renderFilterChip(m, modFilterEnabled),
		renderFilterChip(m, modFilterIssues),
		renderFilterChip(m, modFilterConflicts),
		renderFilterChip(m, modFilterWorkshop),
		renderFilterChip(m, modFilterLocal),
	}

	listLines := []string{
		sectionTitleStyle.Render("Mods Workspace"),
		subtleStyle.Render("tab focus | / search | f/F filters | space toggle | e enable | d disable"),
		lipgloss.JoinHorizontal(lipgloss.Top, filters...),
		searchInputView(m.searchQuery, m.searchMode),
		fmt.Sprintf("Matches %d of %d scanned mods", len(m.filteredMods), len(m.data.Scan.Mods)),
		"",
		m.table.View(),
	}
	listPanel := panelWidthStyle(m.layout.modListWidth(), m.focus == focusMods).Render(strings.Join(listLines, "\n"))

	inspectorLines := []string{
		sectionTitleStyle.Render("Inspector"),
		subtleStyle.Render("t/T view | c refresh | [/] files | s save | o apply | u remove | b rollback"),
		renderInspectorTabs(m),
		"",
		m.inspectorViewport.View(),
	}
	inspectorPanel := panelWidthStyle(m.layout.inspectorWidth(), m.focus == focusInspector).Render(strings.Join(inspectorLines, "\n"))

	if m.layout.wide {
		return lipgloss.JoinHorizontal(lipgloss.Top, listPanel, inspectorPanel)
	}
	return lipgloss.JoinVertical(lipgloss.Left, listPanel, inspectorPanel)
}

func renderDiagnosticsWorkspace(m Model) string {
	mainLines := []string{
		sectionTitleStyle.Render("Diagnostics Workspace"),
		subtleStyle.Render("g refresh doctor diagnostics"),
		"",
		m.warningsViewport.View(),
	}
	mainPanel := panelWidthStyle(m.layout.diagnosticsWidth(), m.focus == focusWarnings).Render(strings.Join(mainLines, "\n"))

	sideLines := []string{
		sectionTitleStyle.Render("Health Summary"),
		fmt.Sprintf("Selected profile: %s", selectedProfileName(m)),
		fmt.Sprintf("Scan warnings: %d", len(scanWarnings(m.data))),
		fmt.Sprintf("Filtered mods: %d", len(m.filteredMods)),
		"",
		rawWarningSummary(scanWarnings(m.data), 8),
	}
	sidePanel := panelWidthStyle(m.layout.diagnosticsSideWidth(), false).Render(strings.Join(sideLines, "\n"))

	if m.layout.wide {
		return lipgloss.JoinHorizontal(lipgloss.Top, mainPanel, sidePanel)
	}
	return lipgloss.JoinVertical(lipgloss.Left, mainPanel, sidePanel)
}

func renderProfilesWorkspace(m Model) string {
	profileLines := []string{
		sectionTitleStyle.Render("Profiles Workspace"),
		subtleStyle.Render("n new | I import new | i refresh active | x delete | enter load"),
	}
	if prompt := m.profilePromptView(); prompt != "" {
		profileLines = append(profileLines, prompt)
	}
	if m.deleteConfirmPath != "" && m.deleteConfirmPath == m.currentProfilePath() {
		profileLines = append(profileLines, "Delete armed: press x again")
	}
	profileLines = append(profileLines, "", m.profilesViewport.View())
	profilesPanel := panelWidthStyle(m.layout.profileListWidth(), m.focus == focusProfiles).Render(strings.Join(profileLines, "\n"))

	planLines := []string{
		sectionTitleStyle.Render("Plan And Launch"),
		subtleStyle.Render("p refresh plan | a apply config | l launch"),
		"",
		statusSummaryView(m.data, m.lastManifestPath, m.lastLaunchExitCode),
		"",
		sectionTitleStyle.Render("Resolved Plan"),
		m.planViewport.View(),
	}
	planPanel := panelWidthStyle(m.layout.planWidth(), m.focus == focusPlan).Render(strings.Join(planLines, "\n"))

	if m.layout.wide {
		return lipgloss.JoinHorizontal(lipgloss.Top, profilesPanel, planPanel)
	}
	return lipgloss.JoinVertical(lipgloss.Left, profilesPanel, planPanel)
}

func renderFilterChip(m Model, mode modFilterMode) string {
	label := fmt.Sprintf("%s %d", mode.label(), len(filterMods(m.data, m.searchQuery, mode)))
	style := chipStyle
	if m.modFilter == mode {
		style = activeChipStyle
	}
	return style.Render(label)
}

func renderInspectorTabs(m Model) string {
	tabs := []inspectorSubview{
		inspectorDetails,
		inspectorConfig,
		inspectorDependencies,
		inspectorConflicts,
		inspectorWarnings,
	}
	parts := make([]string, 0, len(tabs))
	for _, tab := range tabs {
		style := chipStyle
		if tab == m.inspectorTab {
			style = activeChipStyle
		}
		parts = append(parts, style.Render(tab.label()))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func renderKeyHelp(m Model) string {
	if m.profilePrompt != profilePromptNone {
		return "enter submit | esc cancel | backspace delete"
	}
	if m.focus == focusMods && m.searchMode {
		return "search mode | type to filter inventory | enter or esc finish"
	}

	common := "1 mods | 2 diagnostics | 3 profiles | tab focus | j/k move | r reload | q quit"
	switch m.focus {
	case focusInspector:
		return common + " | t/T inspector view | c refresh config | [/] file select | s save | o apply | u remove | b rollback"
	case focusProfiles:
		return common + " | n new | I import new | i refresh active | x delete | enter load"
	case focusPlan:
		return common + " | p plan | a apply | l launch"
	case focusWarnings:
		return common + " | g doctor refresh"
	default:
		return common + " | / search | f/F filter | space toggle | e enable | d disable"
	}
}

func rawWarningSummary(warnings []domain.ScanWarning, maxLines int) string {
	if len(warnings) == 0 {
		return "No scan or plan warnings."
	}

	lines := make([]string, 0, minInt(len(warnings), maxLines)+1)
	for i, warning := range warnings {
		if i >= maxLines {
			lines = append(lines, fmt.Sprintf("... %d more warnings", len(warnings)-maxLines))
			break
		}
		lines = append(lines, fmt.Sprintf("[%s] %s", warning.Code, warning.Message))
	}
	return strings.Join(lines, "\n")
}

func selectedProfileName(m Model) string {
	if m.data.Profile == nil {
		return "none"
	}
	return m.data.Profile.Name
}

func panelWidthStyle(width int, focused bool) lipgloss.Style {
	style := focusedPanelStyle(focused)
	return style.Width(width).MaxWidth(width)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
