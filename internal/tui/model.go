package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/david-torres/dml/internal/app"
	"github.com/david-torres/dml/internal/domain"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type focusArea int

const (
	focusProfiles focusArea = iota
	focusMods
	focusWarnings
	focusInspector
	focusPlan
)

type workspaceTab int

const (
	workspaceMods workspaceTab = iota
	workspaceDiagnostics
	workspaceProfiles
)

type inspectorSubview int

const (
	inspectorDetails inspectorSubview = iota
	inspectorConfig
	inspectorDependencies
	inspectorConflicts
	inspectorWarnings
)

type modFilterMode int

const (
	modFilterAll modFilterMode = iota
	modFilterEnabled
	modFilterIssues
	modFilterConflicts
	modFilterWorkshop
	modFilterLocal
)

type profilePromptMode int

const (
	profilePromptNone profilePromptMode = iota
	profilePromptCreate
	profilePromptImportCreate
)

type dashboardMsg struct {
	data app.Dashboard
	err  error
}

type applyMsg struct {
	result domain.ConfigApplyResult
	err    error
}

type launchMsg struct {
	result domain.LaunchExecutionResult
	err    error
}

type profileEditMsg struct {
	result     domain.ProfileModTreeEditResult
	data       app.Dashboard
	err        error
	refreshErr error
}

type profileLifecycleMsg struct {
	action      string
	profile     domain.Profile
	deletedPath string
	warnings    []domain.ScanWarning
	activeMods  int
	activeFiles int
	data        app.Dashboard
	err         error
	refreshErr  error
}

type doctorMsg struct {
	result      domain.DoctorResult
	profilePath string
	err         error
}

type modConfigListMsg struct {
	modID string
	files []domain.ModConfigFile
	err   error
}

type modConfigReadMsg struct {
	modID        string
	relativePath string
	result       domain.ModConfigReadResult
	err          error
}

type modConfigWriteMsg struct {
	action       string
	modID        string
	relativePath string
	result       domain.ModConfigWriteResult
	err          error
}

type modConfigRollbackMsg struct {
	result domain.ConfigRollbackResult
	err    error
}

type Model struct {
	service            *app.Service
	ctx                context.Context
	table              table.Model
	layout             layoutMetrics
	profilesViewport   viewport.Model
	warningsViewport   viewport.Model
	inspectorViewport  viewport.Model
	planViewport       viewport.Model
	data               app.Dashboard
	filteredMods       []domain.Mod
	width              int
	height             int
	workspace          workspaceTab
	focus              focusArea
	inspectorTab       inspectorSubview
	profileIndex       int
	status             string
	busy               bool
	lastManifestPath   string
	lastLaunchExitCode *int
	modFilter          modFilterMode
	modCursorID        string
	searchQuery        string
	searchMode         bool
	profilePrompt      profilePromptMode
	profilePromptValue string
	deleteConfirmPath  string
	doctor             *domain.DoctorResult
	doctorErr          string
	configFiles        []domain.ModConfigFile
	configFileIndex    int
	configRead         *domain.ModConfigReadResult
	configErr          string
	lastConfigManifest string
}

func NewModel(ctx context.Context, service *app.Service, data app.Dashboard) Model {
	m := Model{
		service:      service,
		ctx:          ctx,
		data:         data,
		workspace:    workspaceMods,
		focus:        focusMods,
		inspectorTab: inspectorDetails,
		status:       "ready",
		modFilter:    modFilterAll,
	}
	m.profileIndex = selectedProfileIndex(data)
	m.syncLayout()
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.doctorCmd(m.currentProfilePath()), m.loadCurrentModConfigCmd())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.busy {
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			}
			return m, nil
		}

		if m.profilePrompt != profilePromptNone {
			switch msg.Type {
			case tea.KeyEsc:
				m.clearProfilePrompt()
				m.status = "profile action canceled"
				return m, nil
			case tea.KeyEnter:
				return m.submitProfilePrompt()
			case tea.KeyBackspace, tea.KeyDelete, tea.KeyCtrlH:
				m.profilePromptValue = trimLastRune(m.profilePromptValue)
				return m, nil
			case tea.KeySpace:
				if len(m.profilePromptValue) < 128 {
					m.profilePromptValue += " "
				}
				return m, nil
			case tea.KeyRunes:
				if len(m.profilePromptValue)+len(msg.Runes) <= 128 {
					m.profilePromptValue += string(msg.Runes)
				}
				return m, nil
			default:
				return m, nil
			}
		}

		if m.focus == focusMods && m.searchMode {
			switch msg.Type {
			case tea.KeyEsc, tea.KeyEnter:
				m.searchMode = false
				m.syncFocusState()
				return m, nil
			case tea.KeyBackspace, tea.KeyDelete, tea.KeyCtrlH:
				m.searchQuery = trimLastRune(m.searchQuery)
			case tea.KeySpace:
				if len(m.searchQuery) < 128 {
					m.searchQuery += " "
				}
			case tea.KeyRunes:
				if len(m.searchQuery)+len(msg.Runes) <= 128 {
					m.searchQuery += string(msg.Runes)
				}
			default:
				return m, nil
			}
			m.syncLayout()
			m.status = fmt.Sprintf("search updated: %d matching mods", len(m.filteredMods))
			return m, nil
		}

		if m.focus == focusMods && !m.searchMode {
			switch msg.Type {
			case tea.KeySpace:
				return m.startCurrentModToggle()
			}
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "1":
			m.setWorkspace(workspaceMods)
			return m, nil
		case "2":
			m.setWorkspace(workspaceDiagnostics)
			return m, nil
		case "3":
			m.setWorkspace(workspaceProfiles)
			return m, nil
		case "tab":
			m.cycleFocus(1)
			return m, nil
		case "shift+tab":
			m.cycleFocus(-1)
			return m, nil
		case "r":
			return m.startBusy("reloading dashboard", m.reloadSelectedProfileCmd())
		case "g":
			if path := m.currentProfilePath(); path != "" {
				m.status = "refreshing doctor diagnostics"
				return m, m.doctorCmd(path)
			}
			m.status = "no profile selected"
			return m, nil
		case "c":
			if m.focus == focusInspector {
				m.resetModConfigState()
				m.status = "refreshing mod config files"
				return m, m.loadCurrentModConfigCmd()
			}
		case "p":
			return m.startBusy("refreshing plan preview", m.reloadSelectedProfileCmd())
		case "a":
			if path := m.currentProfilePath(); path != "" {
				return m.startBusy("applying config preview", m.applyCmd(path))
			}
			m.status = "no profile selected"
			return m, nil
		case "l":
			if path := m.currentProfilePath(); path != "" {
				return m.startBusy("launching selected profile", m.launchCmd(path))
			}
			m.status = "no profile selected"
			return m, nil
		case "/":
			if m.focus == focusMods {
				m.searchMode = true
				m.syncFocusState()
				m.status = "typing search query"
				return m, nil
			}
		case "esc":
			if m.focus == focusMods && m.searchQuery != "" {
				m.searchQuery = ""
				m.syncLayout()
				m.status = "search cleared"
				return m, nil
			}
		case "f":
			if m.focus == focusMods {
				m.modFilter = m.modFilter.next()
				m.syncLayout()
				m.status = fmt.Sprintf("mod filter: %s", m.modFilter.label())
				return m, nil
			}
		case "F":
			if m.focus == focusMods {
				m.modFilter = m.modFilter.prev()
				m.syncLayout()
				m.status = fmt.Sprintf("mod filter: %s", m.modFilter.label())
				return m, nil
			}
		case "t":
			if m.focus == focusInspector {
				m.inspectorTab = m.inspectorTab.next()
				m.syncLayout()
				m.status = fmt.Sprintf("inspector view: %s", m.inspectorTab.label())
				return m, nil
			}
		case "T":
			if m.focus == focusInspector {
				m.inspectorTab = m.inspectorTab.prev()
				m.syncLayout()
				m.status = fmt.Sprintf("inspector view: %s", m.inspectorTab.label())
				return m, nil
			}
		case "e":
			if m.focus == focusMods {
				return m.startCurrentModEdit("enable")
			}
		case "d":
			if m.focus == focusMods {
				return m.startCurrentModEdit("disable")
			}
		case "[":
			if m.focus == focusInspector && m.configFileIndex > 0 {
				m.configFileIndex--
				m.configRead = nil
				m.configErr = ""
				m.syncLayout()
				return m, m.readCurrentModConfigCmd()
			}
		case "]":
			if m.focus == focusInspector && m.configFileIndex < len(m.configFiles)-1 {
				m.configFileIndex++
				m.configRead = nil
				m.configErr = ""
				m.syncLayout()
				return m, m.readCurrentModConfigCmd()
			}
		case "s":
			if m.focus == focusInspector {
				mod := m.currentFilteredMod()
				file := m.currentConfigFile()
				if mod == nil || file == nil {
					m.status = "no config file selected"
					return m, nil
				}
				return m.startBusy("saving launcher-owned override", m.modConfigSaveCmd(mod.ID, file.RelativePath))
			}
		case "o":
			if m.focus == focusInspector {
				mod := m.currentFilteredMod()
				file := m.currentConfigFile()
				if mod == nil || file == nil {
					m.status = "no config file selected"
					return m, nil
				}
				return m.startBusy("applying saved mod override", m.modConfigApplyCmd(mod.ID, file.RelativePath))
			}
		case "u":
			if m.focus == focusInspector {
				mod := m.currentFilteredMod()
				file := m.currentConfigFile()
				if mod == nil || file == nil {
					m.status = "no config file selected"
					return m, nil
				}
				return m.startBusy("removing saved mod override", m.modConfigRemoveCmd(mod.ID, file.RelativePath))
			}
		case "b":
			if m.focus == focusInspector {
				if m.lastConfigManifest == "" {
					m.status = "no mod config manifest available to roll back"
					return m, nil
				}
				return m.startBusy("rolling back mod config action", m.modConfigRollbackCmd(m.lastConfigManifest))
			}
		case "enter":
			if m.focus == focusProfiles {
				if path := m.currentProfilePath(); path != "" {
					return m.startBusy("loading selected profile", m.reloadSelectedProfileCmd())
				}
			}
		case "up", "k":
			if m.focus == focusProfiles && m.profileIndex > 0 {
				m.profileIndex--
				m.deleteConfirmPath = ""
				m.syncLayout()
				return m, nil
			}
		case "down", "j":
			if m.focus == focusProfiles && m.profileIndex < len(m.data.Profiles)-1 {
				m.profileIndex++
				m.deleteConfirmPath = ""
				m.syncLayout()
				return m, nil
			}
		case "n":
			if m.focus == focusProfiles {
				m.profilePrompt = profilePromptCreate
				m.profilePromptValue = ""
				m.deleteConfirmPath = ""
				m.status = "enter a name for the new profile"
				return m, nil
			}
		case "I":
			if m.focus == focusProfiles {
				m.profilePrompt = profilePromptImportCreate
				m.profilePromptValue = ""
				m.deleteConfirmPath = ""
				m.status = "enter a name for the imported profile"
				return m, nil
			}
		case "i":
			if m.focus == focusProfiles {
				if path := m.currentProfilePath(); path != "" {
					return m.startBusy("refreshing profile from live ActiveMods", m.importActiveCmd(app.ImportActiveModsRequest{
						ProfilePath: path,
					}, path))
				}
				m.profilePrompt = profilePromptImportCreate
				m.profilePromptValue = ""
				m.status = "enter a name for the imported profile"
				return m, nil
			}
		case "x":
			if m.focus == focusProfiles {
				path := m.currentProfilePath()
				if path == "" {
					m.status = "no profile selected"
					return m, nil
				}
				if m.deleteConfirmPath == path {
					m.deleteConfirmPath = ""
					return m.startBusy("deleting selected profile", m.deleteProfileCmd(path))
				}
				m.deleteConfirmPath = path
				m.status = "press x again to delete the selected profile"
				return m, nil
			}
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncLayout()
	case dashboardMsg:
		m.busy = false
		if msg.err != nil {
			m.status = "reload failed: " + msg.err.Error()
			return m, nil
		}
		m.data = msg.data
		m.profileIndex = selectedProfileIndex(msg.data)
		m.ensureWorkspaceFocus()
		m.doctor = nil
		m.doctorErr = ""
		m.resetModConfigState()
		m.syncLayout()
		m.status = "dashboard refreshed"
		return m, tea.Batch(m.doctorCmd(m.currentProfilePath()), m.loadCurrentModConfigCmd())
	case applyMsg:
		m.busy = false
		if msg.err != nil {
			m.status = "apply failed: " + msg.err.Error()
			return m, nil
		}
		m.lastManifestPath = msg.result.ManifestPath
		m.syncLayout()
		m.status = "config applied: " + msg.result.ManifestPath
		return m, m.reloadSelectedProfileCmd()
	case launchMsg:
		m.busy = false
		if msg.result.AppliedConfig != nil {
			m.lastManifestPath = msg.result.AppliedConfig.ManifestPath
		}
		m.lastLaunchExitCode = &msg.result.ExitCode
		m.syncLayout()
		if msg.err != nil {
			m.status = fmt.Sprintf("launch failed: %v", msg.err)
			return m, nil
		}
		m.status = fmt.Sprintf("launch finished with exit code %d", msg.result.ExitCode)
		return m, nil
	case profileEditMsg:
		m.busy = false
		if msg.err != nil {
			m.status = "profile edit failed: " + msg.err.Error()
			return m, nil
		}
		if msg.refreshErr != nil {
			m.updateDashboardProfile(msg.result.Profile)
			m.syncLayout()
			m.status = profileEditStatus(msg.result) + " (refresh failed: " + msg.refreshErr.Error() + ")"
			return m, nil
		}
		m.data = msg.data
		m.profileIndex = selectedProfileIndex(msg.data)
		m.ensureWorkspaceFocus()
		m.doctor = nil
		m.doctorErr = ""
		m.resetModConfigState()
		m.syncLayout()
		m.status = profileEditStatus(msg.result)
		return m, tea.Batch(m.doctorCmd(m.currentProfilePath()), m.loadCurrentModConfigCmd())
	case profileLifecycleMsg:
		m.busy = false
		if msg.err != nil {
			m.status = "profile action failed: " + msg.err.Error()
			return m, nil
		}
		m.clearProfilePrompt()
		m.deleteConfirmPath = ""
		switch {
		case msg.refreshErr == nil:
			m.data = msg.data
			m.profileIndex = selectedProfileIndex(msg.data)
			m.ensureWorkspaceFocus()
			m.doctor = nil
			m.doctorErr = ""
			m.resetModConfigState()
		case msg.action == "delete":
			m.removeDashboardProfile(msg.deletedPath)
		default:
			m.updateDashboardProfile(msg.profile)
		}
		m.syncLayout()
		m.status = profileLifecycleStatus(msg)
		if msg.refreshErr != nil {
			m.status += " (refresh failed: " + msg.refreshErr.Error() + ")"
			return m, nil
		}
		return m, tea.Batch(m.doctorCmd(m.currentProfilePath()), m.loadCurrentModConfigCmd())
	case doctorMsg:
		if msg.profilePath != m.currentProfilePath() {
			return m, nil
		}
		if msg.err != nil {
			m.doctor = nil
			m.doctorErr = msg.err.Error()
			m.syncLayout()
			return m, nil
		}
		m.doctor = &msg.result
		m.doctorErr = ""
		m.syncLayout()
		return m, nil
	case modConfigListMsg:
		mod := m.currentFilteredMod()
		if mod == nil || msg.modID != mod.ID {
			return m, nil
		}
		if msg.err != nil {
			m.configFiles = nil
			m.configRead = nil
			m.configErr = msg.err.Error()
			m.syncLayout()
			return m, nil
		}
		m.configFiles = msg.files
		if len(m.configFiles) == 0 {
			m.configFileIndex = 0
			m.configRead = nil
			m.configErr = ""
			m.syncLayout()
			return m, nil
		}
		if m.configFileIndex >= len(m.configFiles) {
			m.configFileIndex = len(m.configFiles) - 1
		}
		m.configRead = nil
		m.configErr = ""
		m.syncLayout()
		return m, m.readCurrentModConfigCmd()
	case modConfigReadMsg:
		mod := m.currentFilteredMod()
		file := m.currentConfigFile()
		if mod == nil || file == nil || msg.modID != mod.ID || msg.relativePath != file.RelativePath {
			return m, nil
		}
		if msg.err != nil {
			m.configRead = nil
			m.configErr = msg.err.Error()
			m.syncLayout()
			return m, nil
		}
		m.configRead = &msg.result
		m.configErr = ""
		m.syncLayout()
		return m, nil
	case modConfigWriteMsg:
		m.busy = false
		if msg.err != nil {
			m.status = "mod config " + msg.action + " failed: " + msg.err.Error()
			return m, nil
		}
		m.lastConfigManifest = msg.result.ManifestPath
		m.status = "mod config " + msg.action + " completed: " + msg.result.File.RelativePath
		m.resetModConfigState()
		return m, m.loadCurrentModConfigCmd()
	case modConfigRollbackMsg:
		m.busy = false
		if msg.err != nil {
			m.status = "mod config rollback failed: " + msg.err.Error()
			return m, nil
		}
		m.status = "mod config rollback completed: " + msg.result.ManifestPath
		m.resetModConfigState()
		return m, m.loadCurrentModConfigCmd()
	}

	var cmd tea.Cmd
	switch m.focus {
	case focusMods:
		before := m.table.Cursor()
		m.table, cmd = m.table.Update(msg)
		if m.table.Cursor() != before {
			m.resetModConfigState()
			m.syncCurrentModSelection()
			return m, tea.Batch(cmd, m.loadCurrentModConfigCmd())
		}
	case focusWarnings:
		m.warningsViewport, cmd = m.warningsViewport.Update(msg)
	case focusInspector:
		m.inspectorViewport, cmd = m.inspectorViewport.Update(msg)
	case focusPlan:
		m.planViewport, cmd = m.planViewport.Update(msg)
	}
	return m, cmd
}

func (m Model) View() string {
	return renderAppView(m)
}

func (m Model) startBusy(status string, cmd tea.Cmd) (Model, tea.Cmd) {
	m.busy = true
	m.clearProfilePrompt()
	m.status = status
	return m, cmd
}

func (m *Model) setFocus(next focusArea) {
	m.focus = next
	m.ensureWorkspaceForFocus()
	if m.focus != focusMods {
		m.searchMode = false
	}
	if m.focus != focusProfiles {
		m.deleteConfirmPath = ""
	}
	m.syncFocusState()
}

func (m *Model) cycleFocus(step int) {
	areas := m.workspaceFocuses()
	if len(areas) == 0 {
		return
	}

	current := 0
	for i, area := range areas {
		if area == m.focus {
			current = i
			break
		}
	}
	current = (current + step + len(areas)) % len(areas)
	m.setFocus(areas[current])
}

func (m *Model) setWorkspace(tab workspaceTab) {
	m.workspace = tab
	m.ensureWorkspaceFocus()
	m.status = fmt.Sprintf("workspace: %s", tab.label())
	m.syncLayout()
}

func (m *Model) workspaceFocuses() []focusArea {
	switch m.workspace {
	case workspaceDiagnostics:
		return []focusArea{focusWarnings}
	case workspaceProfiles:
		return []focusArea{focusProfiles, focusPlan}
	default:
		return []focusArea{focusMods, focusInspector}
	}
}

func (m *Model) ensureWorkspaceFocus() {
	areas := m.workspaceFocuses()
	for _, area := range areas {
		if area == m.focus {
			m.syncFocusState()
			return
		}
	}
	if len(areas) > 0 {
		m.focus = areas[0]
	}
	m.syncFocusState()
}

func (m *Model) ensureWorkspaceForFocus() {
	switch m.focus {
	case focusWarnings:
		m.workspace = workspaceDiagnostics
	case focusProfiles, focusPlan:
		m.workspace = workspaceProfiles
	default:
		m.workspace = workspaceMods
	}
}

func (m *Model) syncFocusState() {
	if m.focus == focusMods && !m.searchMode {
		m.table.Focus()
		return
	}
	m.table.Blur()
}

func (m Model) currentProfilePath() string {
	if len(m.data.Profiles) == 0 || m.profileIndex < 0 || m.profileIndex >= len(m.data.Profiles) {
		return ""
	}
	return m.data.Profiles[m.profileIndex].Path
}

func (m Model) reloadSelectedProfileCmd() tea.Cmd {
	path := m.currentProfilePath()
	return func() tea.Msg {
		data, err := m.service.Dashboard(m.ctx, path)
		return dashboardMsg{data: data, err: err}
	}
}

func (m Model) doctorCmd(path string) tea.Cmd {
	if path == "" {
		return nil
	}
	return func() tea.Msg {
		result, err := m.service.Doctor(m.ctx, path)
		return doctorMsg{result: result, profilePath: path, err: err}
	}
}

func (m Model) loadCurrentModConfigCmd() tea.Cmd {
	mod := m.currentFilteredMod()
	if mod == nil {
		return nil
	}
	modID := mod.ID
	return func() tea.Msg {
		files, err := m.service.ListModConfigFiles(m.ctx, modID)
		return modConfigListMsg{modID: modID, files: files, err: err}
	}
}

func (m Model) readCurrentModConfigCmd() tea.Cmd {
	mod := m.currentFilteredMod()
	file := m.currentConfigFile()
	if mod == nil || file == nil {
		return nil
	}
	modID := mod.ID
	relativePath := file.RelativePath
	return func() tea.Msg {
		result, err := m.service.ReadModConfig(m.ctx, modID, relativePath)
		return modConfigReadMsg{modID: modID, relativePath: relativePath, result: result, err: err}
	}
}

func (m Model) applyCmd(path string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.service.ApplyConfig(m.ctx, path)
		return applyMsg{result: result, err: err}
	}
}

func (m Model) launchCmd(path string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.service.Launch(m.ctx, path)
		return launchMsg{result: result, err: err}
	}
}

func (m Model) createProfileCmd(profile domain.Profile) tea.Cmd {
	return func() tea.Msg {
		created, warnings, err := m.service.CreateProfile(m.ctx, profile)
		if err != nil {
			return profileLifecycleMsg{action: "create", warnings: warnings, err: err}
		}
		data, refreshErr := m.service.Dashboard(m.ctx, created.Path)
		return profileLifecycleMsg{
			action:     "create",
			profile:    created,
			warnings:   warnings,
			activeMods: len(created.EnabledModIDs),
			data:       data,
			refreshErr: refreshErr,
		}
	}
}

func (m Model) deleteProfileCmd(path string) tea.Cmd {
	return func() tea.Msg {
		err := m.service.DeleteProfile(m.ctx, path)
		if err != nil {
			return profileLifecycleMsg{action: "delete", deletedPath: path, err: err}
		}
		data, refreshErr := m.service.Dashboard(m.ctx, "")
		return profileLifecycleMsg{
			action:      "delete",
			deletedPath: path,
			data:        data,
			refreshErr:  refreshErr,
		}
	}
}

func (m Model) importActiveCmd(req app.ImportActiveModsRequest, selectedPath string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.service.ImportActiveMods(m.ctx, req)
		if err != nil {
			return profileLifecycleMsg{action: "import", err: err}
		}
		path := selectedPath
		if path == "" {
			path = result.Profile.Path
		}
		data, refreshErr := m.service.Dashboard(m.ctx, path)
		return profileLifecycleMsg{
			action:      "import",
			profile:     result.Profile,
			warnings:    result.ActiveMods.Warnings,
			activeMods:  len(result.ActiveMods.ModIDs),
			activeFiles: len(result.ActiveMods.Sources),
			data:        data,
			refreshErr:  refreshErr,
		}
	}
}

func (m Model) modConfigSaveCmd(modID, relativePath string) tea.Cmd {
	return func() tea.Msg {
		current, err := m.service.ReadModConfig(m.ctx, modID, relativePath)
		if err != nil {
			return modConfigWriteMsg{action: "save", modID: modID, relativePath: relativePath, err: err}
		}
		result, err := m.service.SaveModConfigOverride(m.ctx, modID, relativePath, current.DiskContent)
		return modConfigWriteMsg{action: "save", modID: modID, relativePath: relativePath, result: result, err: err}
	}
}

func (m Model) modConfigApplyCmd(modID, relativePath string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.service.ApplyModConfigOverride(m.ctx, modID, relativePath)
		return modConfigWriteMsg{action: "apply", modID: modID, relativePath: relativePath, result: result, err: err}
	}
}

func (m Model) modConfigRemoveCmd(modID, relativePath string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.service.RemoveModConfigOverride(m.ctx, modID, relativePath)
		return modConfigWriteMsg{action: "remove", modID: modID, relativePath: relativePath, result: result, err: err}
	}
}

func (m Model) modConfigRollbackCmd(manifestPath string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.service.RollbackConfig(m.ctx, manifestPath)
		return modConfigRollbackMsg{result: result, err: err}
	}
}

func (m Model) editProfileModCmd(path, modID, mode string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.service.EditProfileModTree(m.ctx, path, modID, mode)
		if err != nil {
			return profileEditMsg{result: result, err: err}
		}
		data, refreshErr := m.service.Dashboard(m.ctx, result.Profile.Path)
		return profileEditMsg{result: result, data: data, refreshErr: refreshErr}
	}
}

func (m Model) submitProfilePrompt() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.profilePromptValue)
	if name == "" {
		m.status = "profile name is required"
		return m, nil
	}

	switch m.profilePrompt {
	case profilePromptCreate:
		return m.startBusy("creating profile "+name, m.createProfileCmd(domain.Profile{
			Name:             name,
			Game:             m.defaultProfileGame(),
			PreferredRuntime: m.defaultProfileRuntime(),
		}))
	case profilePromptImportCreate:
		return m.startBusy("importing live ActiveMods into "+name, m.importActiveCmd(app.ImportActiveModsRequest{
			Name:             name,
			Game:             m.defaultProfileGame(),
			PreferredRuntime: m.defaultProfileRuntime(),
		}, ""))
	default:
		return m, nil
	}
}

func (m Model) startCurrentModToggle() (Model, tea.Cmd) {
	mod := m.currentFilteredMod()
	if mod == nil {
		m.status = "no mod selected"
		return m, nil
	}
	mode := "enable"
	if modEnabledInProfile(m.data.Profile, mod.ID) {
		mode = "disable"
	}
	return m.startCurrentModEdit(mode)
}

func (m Model) startCurrentModEdit(mode string) (Model, tea.Cmd) {
	path := m.currentProfilePath()
	if path == "" {
		m.status = "no profile selected"
		return m, nil
	}

	mod := m.currentFilteredMod()
	if mod == nil {
		m.status = "no mod selected"
		return m, nil
	}

	enabled := modEnabledInProfile(m.data.Profile, mod.ID)
	switch mode {
	case "enable":
		if enabled {
			m.status = mod.ID + " is already enabled"
			return m, nil
		}
	case "disable":
		if !enabled {
			m.status = mod.ID + " is not enabled in the selected profile"
			return m, nil
		}
	default:
		m.status = "unsupported profile edit mode: " + mode
		return m, nil
	}

	return m.startBusy(profileEditBusyStatus(mode, mod.ID), m.editProfileModCmd(path, mod.ID, mode))
}

func (m *Model) syncLayout() {
	m.layout = computeLayout(m.width, m.height)
	m.filteredMods = filterMods(m.data, m.searchQuery, m.modFilter)
	m.ensureWorkspaceFocus()

	cursor := selectedFilteredModIndex(m.filteredMods, m.modCursorID)
	m.table = newModTable(
		m.data,
		m.filteredMods,
		m.layout.contentWidth(m.layout.modListWidth()),
		m.layout.modListViewportHeight(),
		m.focus == focusMods && !m.searchMode,
	)
	if len(m.filteredMods) > 0 {
		m.table.SetCursor(cursor)
	}
	m.table.UpdateViewport()
	m.syncCurrentModSelection()

	m.profilesViewport = viewport.New(m.layout.contentWidth(m.layout.profileListWidth()), m.layout.profileListViewportHeight())
	m.profilesViewport.SetContent(profileListView(m.data.Profiles, m.profileIndex))
	m.syncProfileViewport()

	m.warningsViewport = viewport.New(m.layout.contentWidth(m.layout.diagnosticsWidth()), m.layout.diagnosticsViewportHeight())
	m.warningsViewport.SetContent(diagnosticsView(m.doctor, m.doctorErr, m.data))

	m.inspectorViewport = viewport.New(m.layout.contentWidth(m.layout.inspectorWidth()), m.layout.inspectorViewportHeight())
	m.inspectorViewport.SetContent(modInspectorView(
		m.currentFilteredMod(),
		m.data,
		len(m.filteredMods) > 0,
		m.inspectorTab,
		m.configFiles,
		m.currentConfigFile(),
		m.configRead,
		m.configErr,
		m.lastConfigManifest,
	))

	m.planViewport = viewport.New(m.layout.contentWidth(m.layout.planWidth()), m.layout.planViewportHeight())
	m.planViewport.SetContent(planView(m.data.Plan, m.lastManifestPath, m.lastLaunchExitCode))

	m.syncFocusState()
}

func (m *Model) updateDashboardProfile(profile domain.Profile) {
	m.data.SelectedProfile = profile.Path
	m.data.Profile = &profile
	for i := range m.data.Profiles {
		if m.data.Profiles[i].Path != profile.Path {
			continue
		}
		m.data.Profiles[i] = profile
		m.profileIndex = i
		return
	}
	m.data.Profiles = append(m.data.Profiles, profile)
	m.profileIndex = len(m.data.Profiles) - 1
}

func (m *Model) removeDashboardProfile(path string) {
	if path == "" {
		return
	}

	filtered := make([]domain.Profile, 0, len(m.data.Profiles))
	for _, profile := range m.data.Profiles {
		if profile.Path == path {
			continue
		}
		filtered = append(filtered, profile)
	}
	m.data.Profiles = filtered

	if m.data.Profile != nil && m.data.Profile.Path == path {
		m.data.Profile = nil
		m.data.SelectedProfile = ""
		m.data.Plan = nil
		if len(filtered) > 0 {
			m.data.Profile = &filtered[0]
			m.data.SelectedProfile = filtered[0].Path
		}
	}

	if m.profileIndex >= len(filtered) {
		m.profileIndex = maxInt(0, len(filtered)-1)
	}
}

func (m *Model) syncProfileViewport() {
	height := m.layout.profileListViewportHeight()
	if m.profileIndex >= height {
		m.profilesViewport.YOffset = m.profileIndex - height + 1
	} else {
		m.profilesViewport.YOffset = 0
	}
}

func (m *Model) syncCurrentModSelection() {
	current := m.currentFilteredMod()
	if current == nil {
		m.modCursorID = ""
		if m.inspectorViewport.Height > 0 {
			m.inspectorViewport.SetContent(modInspectorView(nil, m.data, len(m.filteredMods) > 0, m.inspectorTab, m.configFiles, m.currentConfigFile(), m.configRead, m.configErr, m.lastConfigManifest))
		}
		return
	}
	m.modCursorID = current.ID
	if m.inspectorViewport.Height > 0 {
		m.inspectorViewport.SetContent(modInspectorView(current, m.data, true, m.inspectorTab, m.configFiles, m.currentConfigFile(), m.configRead, m.configErr, m.lastConfigManifest))
	}
}

func (m Model) currentFilteredMod() *domain.Mod {
	cursor := m.table.Cursor()
	if len(m.filteredMods) == 0 || cursor < 0 || cursor >= len(m.filteredMods) {
		return nil
	}
	return &m.filteredMods[cursor]
}

func (m Model) currentConfigFile() *domain.ModConfigFile {
	if len(m.configFiles) == 0 || m.configFileIndex < 0 || m.configFileIndex >= len(m.configFiles) {
		return nil
	}
	return &m.configFiles[m.configFileIndex]
}

func (m *Model) resetModConfigState() {
	m.configFiles = nil
	m.configFileIndex = 0
	m.configRead = nil
	m.configErr = ""
}

func newModTable(data app.Dashboard, mods []domain.Mod, width, height int, focused bool) table.Model {
	rows := make([]table.Row, 0, len(mods))
	selected := selectedModIDs(data.Profile)
	for _, mod := range mods {
		enabled := ""
		if _, ok := selected[mod.ID]; ok {
			enabled = "on"
		}

		issues := len(modWarningContext(data, mod))
		links := fmt.Sprintf("%d/%d", len(mod.Dependencies), len(mod.Conflicts))
		rows = append(rows, table.Row{
			enabled,
			shortSourceLabel(mod.Source.Kind),
			fmt.Sprintf("%d", issues),
			links,
			mod.ID,
			mod.DisplayName,
		})
	}

	idWidth := clampInt(14, 28, width/4)
	nameWidth := maxInt(18, width-(4+5+5+7+idWidth))

	tbl := table.New(
		table.WithColumns([]table.Column{
			{Title: "On", Width: 4},
			{Title: "Src", Width: 5},
			{Title: "Warn", Width: 5},
			{Title: "D/C", Width: 7},
			{Title: "ID", Width: idWidth},
			{Title: "Name", Width: nameWidth},
		}),
		table.WithRows(rows),
		table.WithHeight(height),
	)
	if focused {
		tbl.Focus()
	} else {
		tbl.Blur()
	}
	tbl.SetStyles(table.DefaultStyles())
	return tbl
}

func selectedModIDs(profile *domain.Profile) map[string]struct{} {
	ids := make(map[string]struct{})
	if profile == nil {
		return ids
	}
	for _, modID := range profile.EnabledModIDs {
		ids[modID] = struct{}{}
	}
	return ids
}

func modEnabledInProfile(profile *domain.Profile, modID string) bool {
	_, ok := selectedModIDs(profile)[modID]
	return ok
}

func selectedProfileIndex(data app.Dashboard) int {
	if len(data.Profiles) == 0 {
		return 0
	}
	if data.SelectedProfile == "" {
		return 0
	}
	for i, profile := range data.Profiles {
		if profile.Path == data.SelectedProfile {
			return i
		}
	}
	return 0
}

func selectedFilteredModIndex(mods []domain.Mod, selectedID string) int {
	if len(mods) == 0 {
		return 0
	}
	if selectedID == "" {
		return 0
	}
	for i, mod := range mods {
		if mod.ID == selectedID {
			return i
		}
	}
	return 0
}

func profileListView(profiles []domain.Profile, selected int) string {
	if len(profiles) == 0 {
		return "No profiles found"
	}

	lines := make([]string, 0, len(profiles))
	for i, profile := range profiles {
		cursor := " "
		if i == selected {
			cursor = ">"
		}
		runtime := string(profile.PreferredRuntime)
		if runtime == "" {
			runtime = "auto"
		}
		lines = append(lines, fmt.Sprintf("%s %s [%s/%s]", cursor, profile.Name, profile.Game, runtime))
	}
	return strings.Join(lines, "\n")
}

func (m Model) profilePromptView() string {
	switch m.profilePrompt {
	case profilePromptCreate:
		return "New profile> " + profilePromptInput(m.profilePromptValue)
	case profilePromptImportCreate:
		return "Import profile> " + profilePromptInput(m.profilePromptValue)
	default:
		return ""
	}
}

func profilePromptInput(value string) string {
	if value == "" {
		return "_"
	}
	return value + "_"
}

func searchInputView(query string, editing bool) string {
	if query == "" {
		if editing {
			return "Search> _"
		}
		return "Search> "
	}
	if editing {
		return "Search> " + query + "_"
	}
	return "Search> " + query
}

func filterMods(data app.Dashboard, query string, mode modFilterMode) []domain.Mod {
	filtered := make([]domain.Mod, 0, len(data.Scan.Mods))
	for _, mod := range data.Scan.Mods {
		if !matchesModFilter(data, mod, mode) {
			continue
		}
		if !matchesModQuery(mod, query) {
			continue
		}
		filtered = append(filtered, mod)
	}
	return filtered
}

func matchesModFilter(data app.Dashboard, mod domain.Mod, mode modFilterMode) bool {
	switch mode {
	case modFilterEnabled:
		_, ok := selectedModIDs(data.Profile)[mod.ID]
		return ok
	case modFilterIssues:
		return len(modWarningContext(data, mod)) > 0
	case modFilterConflicts:
		if len(mod.Conflicts) > 0 {
			return true
		}
		for _, warning := range modWarningContext(data, mod) {
			if warning.Code == "declared_conflict" || warning.Code == "runtime_override_conflict" {
				return true
			}
		}
		return false
	case modFilterWorkshop:
		return mod.Source.Kind == domain.ModSourceWorkshop
	case modFilterLocal:
		return mod.Source.Kind == domain.ModSourceLocal
	default:
		return true
	}
}

func matchesModQuery(mod domain.Mod, query string) bool {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return true
	}

	haystack := []string{
		strings.ToLower(mod.ID),
		strings.ToLower(mod.DisplayName),
		strings.ToLower(mod.Description),
		strings.ToLower(mod.WorkshopID),
		strings.ToLower(string(mod.Source.Kind)),
	}
	haystack = append(haystack, lowerStrings(mod.Tags)...)
	for _, dep := range mod.Dependencies {
		haystack = append(haystack, strings.ToLower(dep.ID), strings.ToLower(dep.Reason))
	}
	for _, conflict := range mod.Conflicts {
		haystack = append(haystack, strings.ToLower(conflict.ID), strings.ToLower(conflict.Reason))
	}

	for _, field := range haystack {
		if strings.Contains(field, query) {
			return true
		}
	}
	return false
}

func modInspectorView(mod *domain.Mod, data app.Dashboard, hasMatches bool, view inspectorSubview, configFiles []domain.ModConfigFile, selectedConfig *domain.ModConfigFile, configRead *domain.ModConfigReadResult, configErr string, lastConfigManifest string) string {
	if mod == nil {
		if len(data.Scan.Mods) == 0 {
			return "No mods scanned"
		}
		if !hasMatches {
			return "No mods match the current search/filter"
		}
		return "No mod selected"
	}

	selected := "no"
	if _, ok := selectedModIDs(data.Profile)[mod.ID]; ok {
		selected = "yes"
	}
	inPlan := "no"
	if modSelectedInPlan(data.Plan, mod.ID) {
		inPlan = "yes"
	}

	lines := []string{
		mod.DisplayName,
		mod.ID,
		"",
		fmt.Sprintf("Source: %s", mod.Source.Kind),
		fmt.Sprintf("Enabled in profile: %s", selected),
		fmt.Sprintf("Included in plan: %s", inPlan),
	}
	if mod.WorkshopID != "" {
		lines = append(lines, fmt.Sprintf("Workshop ID: %s", mod.WorkshopID))
	}
	if mod.Version != "" {
		lines = append(lines, fmt.Sprintf("Version: %s", mod.Version))
	}
	lines = append(lines, fmt.Sprintf("Path: %s", mod.Path))
	if mod.MetadataFile != "" {
		lines = append(lines, fmt.Sprintf("Metadata: %s", mod.MetadataFile))
	}
	if mod.Description != "" {
		lines = append(lines, "", "Description:", mod.Description)
	}
	if len(mod.Tags) > 0 {
		lines = append(lines, "", "Tags:", strings.Join(mod.Tags, ", "))
	}

	switch view {
	case inspectorConfig:
		lines = append(lines, "")
		lines = append(lines, modConfigSummaryLines(configFiles, selectedConfig, configRead, configErr, lastConfigManifest)...)
	case inspectorDependencies:
		lines = append(lines, "")
		lines = append(lines, dependencySummaryLines(data, *mod)...)
	case inspectorConflicts:
		lines = append(lines, "")
		lines = append(lines, conflictSummaryLines(*mod)...)
		lines = append(lines, "")
		lines = append(lines, runtimeOverrideSummaryLines(*mod)...)
	case inspectorWarnings:
		warnings := modWarningContext(data, *mod)
		if len(warnings) == 0 {
			lines = append(lines, "", "Warning context:", "No mod-specific warnings")
		} else {
			lines = append(lines, "", "Warning context:")
			for _, warning := range warnings {
				lines = append(lines, fmt.Sprintf("[%s] %s", warning.Code, warning.Message))
				if warning.Path != "" && !pathWithin(mod.Path, warning.Path) {
					lines = append(lines, "  "+warning.Path)
				}
			}
		}
	default:
		lines = append(lines, "")
		lines = append(lines, dependencySummaryLines(data, *mod)...)
		lines = append(lines, "")
		lines = append(lines, conflictSummaryLines(*mod)...)
		lines = append(lines, "")
		lines = append(lines, runtimeOverrideSummaryLines(*mod)...)
	}

	return strings.Join(lines, "\n")
}

func modConfigSummaryLines(files []domain.ModConfigFile, selected *domain.ModConfigFile, read *domain.ModConfigReadResult, configErr, lastManifest string) []string {
	lines := []string{"Mod config files:"}
	if configErr != "" {
		lines = append(lines, "Config error: "+configErr)
		return lines
	}
	if len(files) == 0 {
		lines = append(lines, "No Config/*.ini files discovered")
		if lastManifest != "" {
			lines = append(lines, "Last mod config manifest: "+lastManifest)
		}
		return lines
	}

	for i, file := range files {
		cursor := " "
		if selected != nil && file.RelativePath == selected.RelativePath {
			cursor = ">"
		}
		meta := "disk"
		if file.HasOverride {
			meta = "override saved"
		}
		lines = append(lines, fmt.Sprintf("%s %d. %s [%s]", cursor, i+1, file.RelativePath, meta))
	}
	if selected == nil {
		return lines
	}

	lines = append(lines,
		"",
		"Selected config:",
		selected.RelativePath,
		"Disk path: "+selected.Path,
	)
	if selected.OverridePath != "" {
		lines = append(lines, "Override path: "+selected.OverridePath)
	}
	if lastManifest != "" {
		lines = append(lines, "Last mod config manifest: "+lastManifest)
	}
	if read == nil {
		lines = append(lines, "Loading config contents...")
		return lines
	}

	lines = append(lines, "", "Disk content:")
	lines = append(lines, blockPreview(read.DiskContent, 16)...)
	lines = append(lines, "", "Saved override:")
	if read.OverrideContent == "" {
		lines = append(lines, "(none)")
	} else {
		lines = append(lines, blockPreview(read.OverrideContent, 16)...)
	}
	return lines
}

func blockPreview(content string, maxLines int) []string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return []string{"(empty)"}
	}
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], fmt.Sprintf("... (%d more lines)", len(lines)-maxLines))
	}
	return lines
}

func dependencySummaryLines(data app.Dashboard, mod domain.Mod) []string {
	if len(mod.Dependencies) == 0 {
		return []string{"Dependencies: none"}
	}

	lines := []string{"Dependencies:"}
	for _, dep := range mod.Dependencies {
		status := "present"
		if !dependencyKnown(data, dep.ID) {
			status = "missing"
		}
		label := dep.ID
		if dep.Optional {
			label += " (optional)"
		}
		if dep.Reason != "" {
			label += " - " + dep.Reason
		}
		lines = append(lines, fmt.Sprintf("  - %s [%s]", label, status))
	}
	return lines
}

func conflictSummaryLines(mod domain.Mod) []string {
	if len(mod.Conflicts) == 0 {
		return []string{"Conflicts: none"}
	}

	lines := []string{"Declared conflicts:"}
	for _, conflict := range mod.Conflicts {
		label := conflict.ID
		if conflict.Reason != "" {
			label += " - " + conflict.Reason
		}
		lines = append(lines, "  - "+label)
	}
	return lines
}

func runtimeOverrideSummaryLines(mod domain.Mod) []string {
	if len(mod.RuntimeOverrides) == 0 {
		return []string{"Runtime overrides: none"}
	}

	lines := []string{fmt.Sprintf("Runtime overrides: %d", len(mod.RuntimeOverrides))}
	for _, override := range mod.RuntimeOverrides {
		label := fmt.Sprintf("  - %s -> %s", override.Kind, override.BaseClass)
		if override.ModClass != "" {
			label += " => " + override.ModClass
		}
		lines = append(lines, label)
	}
	return lines
}

func dependencyKnown(data app.Dashboard, depID string) bool {
	for _, mod := range data.Scan.Mods {
		if mod.ID == depID || mod.WorkshopID == depID {
			return true
		}
	}
	for _, item := range data.Scan.WorkshopCatalog {
		if item.WorkshopID == depID {
			return true
		}
		for _, known := range item.KnownMods {
			if known.ID == depID {
				return true
			}
		}
	}
	return false
}

func modWarningContext(data app.Dashboard, mod domain.Mod) []domain.ScanWarning {
	warnings := append([]domain.ScanWarning{}, mod.ParseWarnings...)
	for _, warning := range scanWarnings(data) {
		if warning.ModID == mod.ID || pathWithin(mod.Path, warning.Path) {
			warnings = append(warnings, warning)
		}
	}
	return dedupeScanWarnings(warnings)
}

func dedupeScanWarnings(warnings []domain.ScanWarning) []domain.ScanWarning {
	if len(warnings) < 2 {
		return warnings
	}

	seen := make(map[string]struct{}, len(warnings))
	out := make([]domain.ScanWarning, 0, len(warnings))
	for _, warning := range warnings {
		key := warning.Code + "\x00" + string(warning.Severity) + "\x00" + warning.Message + "\x00" + warning.Path + "\x00" + warning.ModID
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, warning)
	}
	return out
}

func pathWithin(root, candidate string) bool {
	if root == "" || candidate == "" {
		return false
	}

	cleanRoot := filepath.Clean(root)
	cleanPath := filepath.Clean(candidate)
	if cleanRoot == cleanPath {
		return true
	}
	prefix := cleanRoot + string(filepath.Separator)
	return strings.HasPrefix(cleanPath, prefix)
}

func modSelectedInPlan(plan *domain.LaunchPlan, modID string) bool {
	if plan == nil {
		return false
	}
	for _, mod := range plan.SelectedMods {
		if mod.ID == modID {
			return true
		}
	}
	return false
}

func lowerStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, strings.ToLower(value))
	}
	return out
}

func shortSourceLabel(kind domain.ModSourceKind) string {
	switch kind {
	case domain.ModSourceWorkshop:
		return "ws"
	case domain.ModSourceLocal:
		return "loc"
	default:
		return string(kind)
	}
}

func (w workspaceTab) label() string {
	switch w {
	case workspaceDiagnostics:
		return "diagnostics"
	case workspaceProfiles:
		return "profiles"
	default:
		return "mods"
	}
}

func (s inspectorSubview) label() string {
	switch s {
	case inspectorConfig:
		return "config"
	case inspectorDependencies:
		return "dependencies"
	case inspectorConflicts:
		return "conflicts"
	case inspectorWarnings:
		return "warnings"
	default:
		return "details"
	}
}

func (s inspectorSubview) next() inspectorSubview {
	return (s + 1) % 5
}

func (s inspectorSubview) prev() inspectorSubview {
	return (s + 4) % 5
}

func (m modFilterMode) label() string {
	switch m {
	case modFilterEnabled:
		return "enabled"
	case modFilterIssues:
		return "issues"
	case modFilterConflicts:
		return "conflicts"
	case modFilterWorkshop:
		return "workshop"
	case modFilterLocal:
		return "local"
	default:
		return "all"
	}
}

func (m modFilterMode) next() modFilterMode {
	return (m + 1) % 6
}

func (m modFilterMode) prev() modFilterMode {
	return (m + 5) % 6
}

func (m Model) statusLine() string {
	parts := []string{
		m.status,
		fmt.Sprintf("tab=%s", m.workspace.label()),
		fmt.Sprintf("focus=%s", m.focus.label()),
		fmt.Sprintf("filter=%s", m.modFilter.label()),
	}
	if query := strings.TrimSpace(m.searchQuery); query != "" {
		parts = append(parts, "search="+query)
	}
	if m.busy {
		parts = append(parts, "busy")
	}
	if m.lastManifestPath != "" {
		parts = append(parts, "manifest="+m.lastManifestPath)
	}
	if m.lastLaunchExitCode != nil {
		parts = append(parts, fmt.Sprintf("last-exit=%d", *m.lastLaunchExitCode))
	}
	return strings.Join(parts, " | ")
}

func profileEditBusyStatus(mode, modID string) string {
	switch mode {
	case "enable":
		return "enabling " + modID
	case "disable":
		return "disabling " + modID
	default:
		return "editing " + modID
	}
}

func profileEditStatus(result domain.ProfileModTreeEditResult) string {
	var changed []string
	switch result.Mode {
	case "enable":
		changed = result.AddedModIDs
	case "disable":
		changed = result.RemovedModIDs
	}

	action := result.Mode + "d"
	if result.Mode == "disable" {
		action = "disabled"
	}
	if result.Mode == "enable" {
		action = "enabled"
	}

	status := action + " " + result.RequestedModID
	if result.Changed {
		if len(changed) > 1 {
			status += fmt.Sprintf(" (%d mods updated)", len(changed))
		}
	} else {
		status += " (no changes)"
	}
	if len(result.Warnings) > 0 {
		status += " | warnings: " + strings.Join(scanWarningCodes(result.Warnings), ", ")
	}
	return status
}

func scanWarningCodes(warnings []domain.ScanWarning) []string {
	if len(warnings) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(warnings))
	codes := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		if _, ok := seen[warning.Code]; ok {
			continue
		}
		seen[warning.Code] = struct{}{}
		codes = append(codes, warning.Code)
	}
	sort.Strings(codes)
	return codes
}

func profileLifecycleStatus(msg profileLifecycleMsg) string {
	switch msg.action {
	case "create":
		status := "created profile " + msg.profile.Name
		if len(msg.warnings) > 0 {
			status += " | warnings: " + strings.Join(scanWarningCodes(msg.warnings), ", ")
		}
		return status
	case "delete":
		return "deleted profile " + filepath.Base(msg.deletedPath)
	case "import":
		status := fmt.Sprintf("refreshed ActiveMods into %s (%d mods from %d files)", msg.profile.Name, msg.activeMods, msg.activeFiles)
		if len(msg.warnings) > 0 {
			status += " | warnings: " + strings.Join(scanWarningCodes(msg.warnings), ", ")
		}
		return status
	default:
		return "profile action completed"
	}
}

func (m *Model) clearProfilePrompt() {
	m.profilePrompt = profilePromptNone
	m.profilePromptValue = ""
}

func (m Model) defaultProfileGame() domain.GameVariant {
	if m.data.Profile != nil && m.data.Profile.Game != "" {
		return m.data.Profile.Game
	}
	if len(m.data.Detected.Installs) > 0 && m.data.Detected.Installs[0].Variant != "" {
		return m.data.Detected.Installs[0].Variant
	}
	return domain.GameVariantWOTC
}

func (m Model) defaultProfileRuntime() domain.RuntimeKind {
	if m.data.Profile != nil && m.data.Profile.PreferredRuntime != "" {
		return m.data.Profile.PreferredRuntime
	}
	if len(m.data.Detected.Installs) > 0 {
		return m.data.Detected.Installs[0].Runtime
	}
	return ""
}

func (f focusArea) label() string {
	switch f {
	case focusProfiles:
		return "profiles"
	case focusMods:
		return "mods"
	case focusWarnings:
		return "diagnostics"
	case focusInspector:
		return "inspector"
	case focusPlan:
		return "plan"
	default:
		return "unknown"
	}
}

var (
	docStyle = lipgloss.NewStyle().
			Padding(1, 2).
			Background(lipgloss.Color("#11161c")).
			Foreground(lipgloss.Color("#e7e1d3"))

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.Color("#11161c")).
			Background(lipgloss.Color("#c9b27c")).
			MarginBottom(1)

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#7c8f74")).
			Padding(1).
			MarginRight(1).
			MarginBottom(1)

	footerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#aeb8c1")).
			PaddingTop(1)
)

func focusedPanelStyle(focused bool) lipgloss.Style {
	style := panelStyle
	if focused {
		style = style.BorderForeground(lipgloss.Color("#c9b27c"))
	}
	return style
}

func statusSummaryView(data app.Dashboard, manifestPath string, exitCode *int) string {
	lines := []string{
		"Status",
		"",
		fmt.Sprintf("Config: %s", data.Detected.ConfigPath),
		fmt.Sprintf("State:  %s", data.Detected.StatePath),
	}
	if data.Profile == nil {
		lines = append(lines, "", "No profile loaded")
		return strings.Join(lines, "\n")
	}

	profile := data.Profile
	lines = append(lines, "", fmt.Sprintf("Profile: %s", profile.Name), fmt.Sprintf("Game: %s", profile.Game))
	if profile.PreferredRuntime != "" {
		lines = append(lines, fmt.Sprintf("Preferred runtime: %s", profile.PreferredRuntime))
	} else {
		lines = append(lines, "Preferred runtime: auto")
	}
	lines = append(lines, fmt.Sprintf("Mods: %d", len(profile.EnabledModIDs)))
	if data.Plan != nil {
		lines = append(lines,
			"",
			fmt.Sprintf("Resolved runtime: %s", data.Plan.GameInstall.Runtime),
			fmt.Sprintf("Selected mods: %d", len(data.Plan.SelectedMods)),
			fmt.Sprintf("Missing mods: %d", len(data.Plan.MissingDetails)+len(data.Plan.MissingMods)),
			fmt.Sprintf("Plan warnings: %d", len(data.Plan.Warnings)),
		)
		if len(data.Plan.Arguments) > 0 {
			lines = append(lines, fmt.Sprintf("Args: %s", strings.Join(data.Plan.Arguments, " ")))
		}
	}
	if manifestPath != "" {
		lines = append(lines, "", fmt.Sprintf("Last manifest: %s", manifestPath))
	}
	if exitCode != nil {
		lines = append(lines, fmt.Sprintf("Last exit: %d", *exitCode))
	}
	return strings.Join(lines, "\n")
}

func planView(plan *domain.LaunchPlan, manifestPath string, exitCode *int) string {
	if plan == nil {
		return "No launch plan available"
	}

	lines := []string{
		fmt.Sprintf("Profile: %s", plan.Profile.Name),
		fmt.Sprintf("Game: %s", plan.Profile.Game),
		fmt.Sprintf("Dry run: %t", plan.DryRun),
		fmt.Sprintf("Working dir: %s", plan.WorkingDir),
		fmt.Sprintf("Runtime: %s", plan.GameInstall.Runtime),
	}
	if plan.Profile.PreferredRuntime != "" {
		lines = append(lines, fmt.Sprintf("Preferred runtime: %s", plan.Profile.PreferredRuntime))
	}
	if len(plan.Arguments) > 0 {
		lines = append(lines, fmt.Sprintf("Arguments: %s", strings.Join(plan.Arguments, " ")))
	} else {
		lines = append(lines, "Arguments: none")
	}
	if len(plan.Command) > 0 {
		lines = append(lines, fmt.Sprintf("Command: %s", strings.Join(plan.Command, " ")))
	} else {
		lines = append(lines, "Command: unresolved")
	}
	if manifestPath != "" {
		lines = append(lines, fmt.Sprintf("Last manifest: %s", manifestPath))
	}
	if exitCode != nil {
		lines = append(lines, fmt.Sprintf("Last exit: %d", *exitCode))
	}
	keys := make([]string, 0, len(plan.Environment))
	for key := range plan.Environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		lines = append(lines, fmt.Sprintf("%s=%s", key, plan.Environment[key]))
	}
	lines = append(lines, fmt.Sprintf("Selected mods: %d", len(plan.SelectedMods)))
	if len(plan.MissingMods) > 0 {
		lines = append(lines, fmt.Sprintf("Missing mods: %s", strings.Join(plan.MissingMods, ", ")))
	}
	if len(plan.Warnings) > 0 {
		lines = append(lines, fmt.Sprintf("Warnings: %d", len(plan.Warnings)))
	}
	for _, preview := range plan.ConfigPreview {
		lines = append(lines, "", preview.Path, preview.Content)
	}
	return strings.Join(lines, "\n")
}

func warningsView(warnings []domain.ScanWarning) string {
	if len(warnings) == 0 {
		return "No warnings"
	}

	lines := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		lines = append(lines, fmt.Sprintf("[%s] %s", warning.Code, warning.Message))
		if warning.Path != "" {
			lines = append(lines, "  "+warning.Path)
		}
	}
	return strings.Join(lines, "\n")
}

func diagnosticsView(result *domain.DoctorResult, doctorErr string, data app.Dashboard) string {
	if data.Profile == nil {
		return "No profile loaded"
	}
	if doctorErr != "" {
		return "Doctor failed: " + doctorErr
	}
	if result == nil {
		return "Loading doctor diagnostics..."
	}

	lines := []string{
		fmt.Sprintf("Healthy: %t", result.Healthy),
		fmt.Sprintf("Diagnoses: %d", len(result.Diagnoses)),
		fmt.Sprintf("Broken entries: %d", len(result.BrokenEntries)),
		fmt.Sprintf("Checks: %d", len(result.Checks)),
	}

	if len(result.Diagnoses) > 0 {
		lines = append(lines, "", "Diagnoses:")
		for _, diagnosis := range result.Diagnoses {
			lines = append(lines, fmt.Sprintf("[%s] %s", diagnosis.Severity, diagnosis.Title))
			if diagnosis.Summary != "" {
				lines = append(lines, "  "+diagnosis.Summary)
			}
			if len(diagnosis.LikelyMods) > 0 {
				lines = append(lines, "  likely: "+doctorDiagnosisModsLabel(diagnosis.LikelyMods))
			}
			if len(diagnosis.AffectedMods) > 0 {
				lines = append(lines, "  affected: "+doctorDiagnosisModsLabel(diagnosis.AffectedMods))
			}
			for _, suggestion := range diagnosis.Suggestions {
				lines = append(lines, "  try: "+suggestion)
			}
		}
	}

	if len(result.BrokenEntries) > 0 {
		lines = append(lines, "", "Broken entries:")
		for _, entry := range result.BrokenEntries {
			lines = append(lines, doctorEntryLabel(entry))
			if entry.Summary != "" {
				lines = append(lines, "  "+entry.Summary)
			}
			for _, warning := range entry.Warnings {
				lines = append(lines, fmt.Sprintf("  [%s] %s", warning.Code, warning.Message))
			}
		}
	}

	if len(result.Warnings) > 0 {
		lines = append(lines, "", "General warnings:")
		for _, warning := range result.Warnings {
			lines = append(lines, fmt.Sprintf("[%s] %s", warning.Code, warning.Message))
		}
	}

	if len(result.Checks) > 0 {
		lines = append(lines, "", "Checks:")
		for _, check := range result.Checks {
			lines = append(lines, fmt.Sprintf("[%s] %s", check.Severity, check.Message))
		}
	}

	return strings.Join(lines, "\n")
}

func doctorDiagnosisModsLabel(mods []domain.DoctorDiagnosisMod) string {
	labels := make([]string, 0, len(mods))
	for _, mod := range mods {
		label := mod.ID
		if mod.DisplayName != "" && mod.DisplayName != mod.ID {
			label = mod.DisplayName + " (" + mod.ID + ")"
		}
		if mod.WorkshopID != "" {
			label += " [workshop:" + mod.WorkshopID + "]"
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, ", ")
}

func doctorEntryLabel(entry domain.DoctorEntry) string {
	label := entry.ID
	if entry.DisplayName != "" && entry.DisplayName != entry.ID {
		label = entry.DisplayName + " (" + entry.ID + ")"
	}

	flags := make([]string, 0, 4)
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
	if len(flags) == 0 {
		return label
	}
	return label + " [" + strings.Join(flags, ", ") + "]"
}

func scanWarnings(data app.Dashboard) []domain.ScanWarning {
	warnings := append([]domain.ScanWarning{}, data.Detected.Warnings...)
	warnings = append(warnings, data.Scan.Warnings...)
	if data.Plan != nil {
		warnings = append(warnings, data.Plan.Warnings...)
	}
	return warnings
}

func profilesViewportHeight(totalHeight int) int {
	return clampInt(6, 10, availableBodyHeight(totalHeight)/4)
}

func warningsViewportHeight(totalHeight int) int {
	return clampInt(6, 12, availableBodyHeight(totalHeight)/3)
}

func modsViewportHeight(totalHeight int) int {
	return clampInt(8, 12, availableBodyHeight(totalHeight)/3)
}

func inspectorViewportHeight(totalHeight int) int {
	return clampInt(8, 12, availableBodyHeight(totalHeight)/3)
}

func planViewportHeight(totalHeight int) int {
	return clampInt(8, 12, availableBodyHeight(totalHeight)/3)
}

func availableBodyHeight(totalHeight int) int {
	if totalHeight <= 0 {
		return 28
	}
	return maxInt(18, totalHeight-10)
}

func clampInt(minimum, maximum, value int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func trimLastRune(value string) string {
	if value == "" {
		return ""
	}
	runes := []rune(value)
	return string(runes[:len(runes)-1])
}
