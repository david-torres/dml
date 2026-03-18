package domain

import "time"

type GameVariant string

const (
	GameVariantXCOM2 GameVariant = "xcom2"
	GameVariantWOTC  GameVariant = "wotc"
)

type RuntimeKind string

const (
	RuntimeLinuxNative RuntimeKind = "linux-native"
	RuntimeProton      RuntimeKind = "proton"
)

type WarningSeverity string

const (
	WarningSeverityInfo    WarningSeverity = "info"
	WarningSeverityWarning WarningSeverity = "warning"
	WarningSeverityError   WarningSeverity = "error"
)

type ModSourceKind string

const (
	ModSourceLocal    ModSourceKind = "local"
	ModSourceWorkshop ModSourceKind = "workshop"
)

type GameInstall struct {
	ID             string       `json:"id"`
	Variant        GameVariant  `json:"variant"`
	Runtime        RuntimeKind  `json:"runtime"`
	Root           string       `json:"root"`
	ExecutablePath string       `json:"executablePath"`
	ConfigRoot     string       `json:"configRoot,omitempty"`
	SteamAppID     string       `json:"steamAppId,omitempty"`
	DetectedAt     time.Time    `json:"detectedAt"`
	ModRoots       []ModSource  `json:"modRoots,omitempty"`
	Proton         *ProtonState `json:"proton,omitempty"`
}

type ProtonState struct {
	CompatDataPath    string `json:"compatDataPath"`
	PrefixPath        string `json:"prefixPath"`
	ProtonPath        string `json:"protonPath,omitempty"`
	ClientInstallPath string `json:"clientInstallPath,omitempty"`
}

type ModSource struct {
	Kind        ModSourceKind `json:"kind"`
	Root        string        `json:"root"`
	Description string        `json:"description,omitempty"`
}

type ModDependency struct {
	ID       string `json:"id"`
	Optional bool   `json:"optional,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type ModConflict struct {
	ID     string `json:"id"`
	Reason string `json:"reason,omitempty"`
}

type ModRuntimeOverrideKind string

const (
	ModRuntimeOverrideClass            ModRuntimeOverrideKind = "class"
	ModRuntimeOverrideUIScreenListener ModRuntimeOverrideKind = "uiScreenListener"
)

type ModRuntimeOverride struct {
	BaseClass   string                 `json:"baseClass"`
	ModClass    string                 `json:"modClass,omitempty"`
	Kind        ModRuntimeOverrideKind `json:"kind"`
	SourceFile  string                 `json:"sourceFile,omitempty"`
	Declaration string                 `json:"declaration,omitempty"`
}

type Mod struct {
	ID               string               `json:"id"`
	DisplayName      string               `json:"displayName"`
	Description      string               `json:"description,omitempty"`
	Path             string               `json:"path"`
	Source           ModSource            `json:"source"`
	Version          string               `json:"version,omitempty"`
	WorkshopID       string               `json:"workshopId,omitempty"`
	Tags             []string             `json:"tags,omitempty"`
	Dependencies     []ModDependency      `json:"dependencies,omitempty"`
	Conflicts        []ModConflict        `json:"conflicts,omitempty"`
	RuntimeOverrides []ModRuntimeOverride `json:"runtimeOverrides,omitempty"`
	MetadataFile     string               `json:"metadataFile,omitempty"`
	ParseWarnings    []ScanWarning        `json:"parseWarnings,omitempty"`
}

type KnownWorkshopMod struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"displayName,omitempty"`
	LastSeenAt  time.Time `json:"lastSeenAt,omitempty"`
}

type WorkshopMod struct {
	WorkshopID   string             `json:"workshopId"`
	Title        string             `json:"title,omitempty"`
	Description  string             `json:"description,omitempty"`
	Dependencies []string           `json:"dependencies,omitempty"`
	Installed    bool               `json:"installed"`
	MetadataFile string             `json:"metadataFile,omitempty"`
	KnownMods    []KnownWorkshopMod `json:"knownMods,omitempty"`
}

type MissingMod struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName,omitempty"`
	WorkshopID  string `json:"workshopId,omitempty"`
	Known       bool   `json:"known,omitempty"`
	Installed   bool   `json:"installed,omitempty"`
	Recoverable bool   `json:"recoverable,omitempty"`
}

type RecoverableMod struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"displayName,omitempty"`
	WorkshopID  string    `json:"workshopId,omitempty"`
	Installed   bool      `json:"installed,omitempty"`
	Loaded      bool      `json:"loaded,omitempty"`
	Recoverable bool      `json:"recoverable,omitempty"`
	LastSeenAt  time.Time `json:"lastSeenAt,omitempty"`
}

type Profile struct {
	Name             string            `json:"name"`
	Path             string            `json:"path,omitempty"`
	Game             GameVariant       `json:"game"`
	PreferredRuntime RuntimeKind       `json:"preferredRuntime,omitempty"`
	EnabledModIDs    []string          `json:"enabledModIds"`
	DisabledModIDs   []string          `json:"disabledModIds,omitempty"`
	LaunchArguments  []string          `json:"launchArguments,omitempty"`
	LaunchPresets    []string          `json:"launchPresets,omitempty"`
	Description      string            `json:"description,omitempty"`
	Notes            string            `json:"notes,omitempty"`
	Config           map[string]string `json:"config,omitempty"`
}

type ConfigWritePreview struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type ConfigBackup struct {
	OriginalPath string `json:"originalPath"`
	BackupPath   string `json:"backupPath,omitempty"`
	Existed      bool   `json:"existed"`
}

type ConfigApplyResult struct {
	Profile      Profile              `json:"profile"`
	GameInstall  GameInstall          `json:"gameInstall"`
	Writes       []ConfigWritePreview `json:"writes"`
	Backups      []ConfigBackup       `json:"backups"`
	ManifestPath string               `json:"manifestPath"`
	Warnings     []ScanWarning        `json:"warnings,omitempty"`
}

type ConfigRollbackResult struct {
	ManifestPath string         `json:"manifestPath"`
	Restored     []ConfigBackup `json:"restored"`
}

type LaunchExecutionResult struct {
	Plan          LaunchPlan         `json:"plan"`
	AppliedConfig *ConfigApplyResult `json:"appliedConfig,omitempty"`
	ExitCode      int                `json:"exitCode"`
	StartedAt     time.Time          `json:"startedAt"`
	FinishedAt    time.Time          `json:"finishedAt"`
}

type SteamLaunchOptionsResult struct {
	Profile       Profile       `json:"profile"`
	GameInstall   GameInstall   `json:"gameInstall"`
	BinaryPath    string        `json:"binaryPath"`
	Command       []string      `json:"command"`
	LaunchOptions string        `json:"launchOptions"`
	Warnings      []ScanWarning `json:"warnings,omitempty"`
}

type LaunchPlan struct {
	Profile        Profile              `json:"profile"`
	GameInstall    GameInstall          `json:"gameInstall"`
	SelectedMods   []Mod                `json:"selectedMods"`
	MissingMods    []string             `json:"missingMods,omitempty"`
	MissingDetails []MissingMod         `json:"missingDetails,omitempty"`
	Arguments      []string             `json:"arguments,omitempty"`
	Command        []string             `json:"command"`
	Environment    map[string]string    `json:"environment,omitempty"`
	WorkingDir     string               `json:"workingDir"`
	DryRun         bool                 `json:"dryRun"`
	ConfigPreview  []ConfigWritePreview `json:"configPreview"`
	Warnings       []ScanWarning        `json:"warnings,omitempty"`
}

type ProfileModTreeEditResult struct {
	Profile        Profile       `json:"profile"`
	RequestedModID string        `json:"requestedModId"`
	Mode           string        `json:"mode"`
	Changed        bool          `json:"changed"`
	AddedModIDs    []string      `json:"addedModIds,omitempty"`
	RemovedModIDs  []string      `json:"removedModIds,omitempty"`
	Warnings       []ScanWarning `json:"warnings,omitempty"`
}

type DoctorDiagnosisMod struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName,omitempty"`
	WorkshopID  string `json:"workshopId,omitempty"`
}

type DoctorDiagnosis struct {
	Code         string               `json:"code"`
	Severity     WarningSeverity      `json:"severity"`
	Title        string               `json:"title"`
	Summary      string               `json:"summary,omitempty"`
	LikelyMods   []DoctorDiagnosisMod `json:"likelyMods,omitempty"`
	AffectedMods []DoctorDiagnosisMod `json:"affectedMods,omitempty"`
	Evidence     []string             `json:"evidence,omitempty"`
	Suggestions  []string             `json:"suggestions,omitempty"`
}

type DoctorEntry struct {
	ID          string        `json:"id"`
	DisplayName string        `json:"displayName,omitempty"`
	Summary     string        `json:"summary,omitempty"`
	Path        string        `json:"path,omitempty"`
	SourceKind  ModSourceKind `json:"sourceKind,omitempty"`
	WorkshopID  string        `json:"workshopId,omitempty"`
	Enabled     bool          `json:"enabled,omitempty"`
	Missing     bool          `json:"missing,omitempty"`
	Recoverable bool          `json:"recoverable,omitempty"`
	Warnings    []ScanWarning `json:"warnings,omitempty"`
}

type DoctorCheck struct {
	Name     string          `json:"name"`
	Severity WarningSeverity `json:"severity"`
	Message  string          `json:"message"`
	Path     string          `json:"path,omitempty"`
}

type DoctorLog struct {
	Kind       string    `json:"kind"`
	Path       string    `json:"path"`
	ModifiedAt time.Time `json:"modifiedAt,omitempty"`
	SizeBytes  int64     `json:"sizeBytes,omitempty"`
	Highlights []string  `json:"highlights,omitempty"`
}

type DoctorResult struct {
	Profile       Profile           `json:"profile"`
	GameInstall   GameInstall       `json:"gameInstall"`
	EnabledMods   int               `json:"enabledMods"`
	ScannedMods   int               `json:"scannedMods"`
	Healthy       bool              `json:"healthy"`
	Command       []string          `json:"command,omitempty"`
	Environment   map[string]string `json:"environment,omitempty"`
	WorkingDir    string            `json:"workingDir,omitempty"`
	Diagnoses     []DoctorDiagnosis `json:"diagnoses,omitempty"`
	Checks        []DoctorCheck     `json:"checks,omitempty"`
	Logs          []DoctorLog       `json:"logs,omitempty"`
	BrokenEntries []DoctorEntry     `json:"brokenEntries,omitempty"`
	Warnings      []ScanWarning     `json:"warnings,omitempty"`
}

type ActiveModsReadResult struct {
	ModIDs   []string      `json:"modIds"`
	Sources  []string      `json:"sources,omitempty"`
	Warnings []ScanWarning `json:"warnings,omitempty"`
}

type ActiveModsImportResult struct {
	Mode        string               `json:"mode"`
	Profile     Profile              `json:"profile"`
	GameInstall GameInstall          `json:"gameInstall"`
	ActiveMods  ActiveModsReadResult `json:"activeMods"`
}

type ModConfigFile struct {
	ModID        string `json:"modId"`
	ModName      string `json:"modName,omitempty"`
	ModPath      string `json:"modPath"`
	RelativePath string `json:"relativePath"`
	Path         string `json:"path"`
	OverridePath string `json:"overridePath,omitempty"`
	HasOverride  bool   `json:"hasOverride,omitempty"`
}

type ModConfigReadResult struct {
	File            ModConfigFile `json:"file"`
	DiskContent     string        `json:"diskContent,omitempty"`
	OverrideContent string        `json:"overrideContent,omitempty"`
}

type ModConfigWriteResult struct {
	Action       string         `json:"action"`
	File         ModConfigFile  `json:"file"`
	Backups      []ConfigBackup `json:"backups"`
	ManifestPath string         `json:"manifestPath"`
}

type ScanWarning struct {
	Code     string          `json:"code"`
	Severity WarningSeverity `json:"severity"`
	Message  string          `json:"message"`
	Path     string          `json:"path,omitempty"`
	ModID    string          `json:"modId,omitempty"`
}

type DetectionResult struct {
	Installs   []GameInstall `json:"installs"`
	Warnings   []ScanWarning `json:"warnings,omitempty"`
	StatePath  string        `json:"statePath,omitempty"`
	ConfigPath string        `json:"configPath,omitempty"`
	CachePath  string        `json:"cachePath,omitempty"`
}

type ScanResult struct {
	Detected        DetectionResult  `json:"detected"`
	Mods            []Mod            `json:"mods"`
	WorkshopCatalog []WorkshopMod    `json:"workshopCatalog,omitempty"`
	RecoverableMods []RecoverableMod `json:"recoverableMods,omitempty"`
	Warnings        []ScanWarning    `json:"warnings,omitempty"`
}
