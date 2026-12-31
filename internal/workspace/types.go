// Package workspace records explicit work milestones shared between the UI
// and the gateway. A work item survives changes of agent, session and day.
package workspace

// Command is the wire format used by both trusted UI calls and MCP tools.
// The origin is supplied by the transport, never read from this object.
type Command struct {
	Op          string            `json:"op"`
	ProjectID   string            `json:"projectId,omitempty"`
	Project     string            `json:"project,omitempty"`
	Directory   string            `json:"directory,omitempty"`
	Group       string            `json:"group,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Aliases     []string          `json:"aliases,omitempty"`
	Archived    *bool             `json:"archived,omitempty"`
	Pinned      *bool             `json:"pinned,omitempty"`
	Favorite    *bool             `json:"favorite,omitempty"`
	Permissions map[string]string `json:"permissions,omitempty"`

	DeliveryTemplate string   `json:"deliveryTemplate,omitempty"`
	Environments     []string `json:"environments,omitempty"`

	TaskID           string   `json:"taskId,omitempty"`
	ParentID         string   `json:"parentId,omitempty"`
	Title            string   `json:"title,omitempty"`
	Feature          string   `json:"feature,omitempty"`
	Stage            string   `json:"stage,omitempty"` // planned, analysis, developing, developed, verifying, blocked, cancelled
	Summary          string   `json:"summary,omitempty"`
	Next             string   `json:"next,omitempty"`
	PlanDate         string   `json:"planDate,omitempty"`
	DueDate          string   `json:"dueDate,omitempty"`
	Order            []string `json:"order,omitempty"`
	Clear            []string `json:"clear,omitempty"` // UI patch: explicitly remove selected optional fields.
	Checks           []string `json:"checks,omitempty"`
	Template         string   `json:"template,omitempty"`
	IncludeTemplates bool     `json:"includeTemplates,omitempty"`
	Check            string   `json:"check,omitempty"`
	Verdict          string   `json:"verdict,omitempty"` // pending, pass, fail, recheck, skip
	Evidence         string   `json:"evidence,omitempty"`
	AttachmentID     string   `json:"attachmentId,omitempty"`

	Repo           string `json:"repo,omitempty"`
	Branch         string `json:"branch,omitempty"`
	Commit         string `json:"commit,omitempty"`
	MR             string `json:"mr,omitempty"`
	MRURL          string `json:"mrUrl,omitempty"`
	PipelineStatus string `json:"pipelineStatus,omitempty"`
	PipelineURL    string `json:"pipelineUrl,omitempty"`
	PipelineError  string `json:"pipelineError,omitempty"`
	SyncedAt       string `json:"syncedAt,omitempty"`
	SyncSource     string `json:"syncSource,omitempty"`
	AheadCount     int    `json:"aheadCount,omitempty"`
	Dirty          bool   `json:"dirty,omitempty"`
	DeliveryStatus string `json:"deliveryStatus,omitempty"`
	Environment    string `json:"environment,omitempty"`
	Version        string `json:"version,omitempty"`
	Paused         *bool  `json:"paused,omitempty"`

	SessionID string    `json:"sessionId,omitempty"`
	Assistant string    `json:"assistant,omitempty"`
	EventID   string    `json:"eventId,omitempty"`
	At        string    `json:"at,omitempty"` // Optional RFC3339 milestone timestamp for offline reports.
	Settings  *Settings `json:"settings,omitempty"`
}

type Result struct {
	ProjectID    string              `json:"projectId,omitempty"`
	TaskID       string              `json:"taskId,omitempty"`
	Stage        string              `json:"stage,omitempty"`
	Duplicate    bool                `json:"duplicate,omitempty"`
	Unclassified bool                `json:"unclassified,omitempty"`
	Tasks        []Task              `json:"tasks,omitempty"`
	Templates    map[string][]string `json:"templates,omitempty"`
}

type State struct {
	Projects   []Project  `json:"projects"`
	Tasks      []Task     `json:"tasks"`
	Records    []Record   `json:"records"`
	Deliveries []Delivery `json:"deliveries"`
	Settings   Settings   `json:"settings"`
}

// Missing keys inherit the global permission. A permission has one of
// three values: allow, ask, deny. An agent cannot grant its own approval.
type Settings struct {
	Enabled             bool                `json:"enabled"`
	ExcludedDirectories []string            `json:"excludedDirectories"`
	ExcludedProjects    []string            `json:"excludedProjects"`
	Permissions         map[string]string   `json:"permissions"`
	Templates           map[string][]string `json:"templates"`
}

type Project struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Directory    string            `json:"directory"`
	Group        string            `json:"group"`
	Tags         []string          `json:"tags"`
	Aliases      []string          `json:"aliases"`
	Repo         string            `json:"repo"`
	Archived     bool              `json:"archived"`
	Pinned       bool              `json:"pinned"`
	Favorite     bool              `json:"favorite"`
	Unclassified bool              `json:"unclassified,omitempty"`
	Permissions  map[string]string `json:"permissions,omitempty"`
	CreatedAt    string            `json:"createdAt"`
	UpdatedAt    string            `json:"updatedAt"`

	DeliveryTemplate string   `json:"deliveryTemplate,omitempty"`
	Environments     []string `json:"environments,omitempty"`
}

type Task struct {
	ID            string  `json:"id"`
	ProjectID     string  `json:"projectId"`
	ParentID      string  `json:"parentId,omitempty"`
	Title         string  `json:"title"`
	Feature       string  `json:"feature,omitempty"`
	Stage         string  `json:"stage"` // Derived, additionally fix, recheck or completed.
	PreviousStage string  `json:"previousStage,omitempty"`
	Development   string  `json:"development"`
	Summary       string  `json:"summary,omitempty"`
	Next          string  `json:"next,omitempty"`
	PlanDate      string  `json:"planDate,omitempty"`
	DueDate       string  `json:"dueDate,omitempty"`
	Checks        []Check `json:"checks"`
	SkipReason    string  `json:"skipReason,omitempty"`
	DevDone       int     `json:"devDone"`
	DevTotal      int     `json:"devTotal"`
	VerifyDone    int     `json:"verifyDone"`
	VerifyTotal   int     `json:"verifyTotal"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
	CompletedAt   string  `json:"completedAt,omitempty"`
}

type Check struct {
	Name         string `json:"name"`
	Verdict      string `json:"verdict"`
	Evidence     string `json:"evidence,omitempty"`
	AttachmentID string `json:"attachmentId,omitempty"`
	At           string `json:"at,omitempty"`
	Source       string `json:"source,omitempty"`
}

type Record struct {
	ID           string `json:"id"`
	ProjectID    string `json:"projectId"`
	TaskID       string `json:"taskId"`
	ParentID     string `json:"parentId,omitempty"`
	At           string `json:"at"`
	Source       string `json:"source"` // manual or mcp
	Assistant    string `json:"assistant,omitempty"`
	SessionID    string `json:"sessionId,omitempty"`
	EventID      string `json:"eventId,omitempty"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	Feature      string `json:"feature,omitempty"`
	Summary      string `json:"summary,omitempty"`
	Next         string `json:"next,omitempty"`
	Stage        string `json:"stage"`
	Check        string `json:"check,omitempty"`
	Verdict      string `json:"verdict,omitempty"`
	Evidence     string `json:"evidence,omitempty"`
	AttachmentID string `json:"attachmentId,omitempty"`
	DevDone      int    `json:"devDone"`
	DevTotal     int    `json:"devTotal"`
	VerifyDone   int    `json:"verifyDone"`
	VerifyTotal  int    `json:"verifyTotal"`
}

type Delivery struct {
	ID          string `json:"id"`
	TaskID      string `json:"taskId"`
	ProjectID   string `json:"projectId"`
	Repo        string `json:"repo"`
	Branch      string `json:"branch,omitempty"`
	Commit      string `json:"commit,omitempty"`
	MR          string `json:"mr,omitempty"`
	Status      string `json:"status"`
	Environment string `json:"environment,omitempty"`
	Version     string `json:"version,omitempty"`
	Summary     string `json:"summary,omitempty"`
	At          string `json:"at"`
	Paused      bool   `json:"paused"`

	SyncWarning    string `json:"syncWarning,omitempty"`
	MRURL          string `json:"mrUrl,omitempty"`
	PipelineStatus string `json:"pipelineStatus,omitempty"`
	PipelineURL    string `json:"pipelineUrl,omitempty"`
	PipelineError  string `json:"pipelineError,omitempty"`
	SyncedAt       string `json:"syncedAt,omitempty"`
	SyncSource     string `json:"syncSource,omitempty"`
	AheadCount     int    `json:"aheadCount,omitempty"`
	Dirty          bool   `json:"dirty,omitempty"`
}
