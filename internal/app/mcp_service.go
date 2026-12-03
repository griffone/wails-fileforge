package app

import (
	"fmt"
	"strings"

	"fileforge-desktop/internal/mcp"
	"fileforge-desktop/internal/models"
)

const (
	// MCPServeCommand is the stdio command an MCP client must start. There is
	// no daemon, so the Settings page only edits the config and tells the user
	// to restart the client.
	MCPServeCommand = "fileforge-cli mcp serve"

	// Detail codes stay stable for the frontend and the docs; the canonical
	// family comes from models.CanonicalErrorCode.
	mcpGrantInvalidDetailCode      = "MCP_GRANT_INVALID"
	mcpRootInvalidDetailCode       = "MCP_ROOT_INVALID"
	mcpConfigIOErrorDetailCode     = "MCP_CONFIG_IO_ERROR"
	mcpConfigUnavailableDetailCode = "MCP_CONFIG_UNAVAILABLE"
)

// MCPGrants is the allow/deny block as the Settings page sees it.
type MCPGrants struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

// MCPConfig is the Settings snapshot of mcp.json. It carries the shipped
// defaults so the UI can show what a reset restores without duplicating them.
type MCPConfig struct {
	ConfigPath   string    `json:"configPath"`
	AllowedRoots []string  `json:"allowedRoots"`
	Allow        []string  `json:"allow"`
	Deny         []string  `json:"deny"`
	Defaults     MCPGrants `json:"defaults"`
	ServeCommand string    `json:"serveCommand"`
}

// MCPConfigResult wraps a snapshot with the canonical error family when a read
// or an edit fails. Config always carries the last readable state so a failed
// action does not blank the panel.
type MCPConfigResult struct {
	Success    bool      `json:"success"`
	Message    string    `json:"message"`
	Code       string    `json:"code,omitempty"`
	DetailCode string    `json:"detailCode,omitempty"`
	Config     MCPConfig `json:"config"`
}

// MCPService exposes the mcp.json folder allowlist and per-tool grants to the
// desktop Settings page. It edits configuration only: no server is started,
// no audit line is written, and folder containment stays in internal/mcp.
type MCPService struct {
	dir   string
	store *mcp.Store
}

// NewMCPService builds the service around an explicit config directory. Tests
// use it to keep mcp.json in a temp dir; the app resolves the user config dir.
func NewMCPService(dir string) *MCPService {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return &MCPService{}
	}

	return &MCPService{dir: trimmed, store: mcp.NewStore(trimmed)}
}

// newMCPService resolves the same directory the CLI uses. A missing user config
// directory leaves the service unavailable instead of guessing a location.
func newMCPService() *MCPService {
	dir, err := mcp.DefaultDir()
	if err != nil {
		return &MCPService{}
	}

	return NewMCPService(dir)
}

// GetMCPConfig returns the config path, folder roots, effective grants, the
// shipped defaults and the command the client must run.
func (s *MCPService) GetMCPConfig() MCPConfigResult {
	if s == nil || s.store == nil {
		return MCPConfigResult{
			Success:    false,
			Message:    "The MCP configuration directory is unavailable.",
			Code:       models.ErrorCodeExecIOTransient,
			DetailCode: mcpConfigUnavailableDetailCode,
			Config:     emptyMCPConfig(),
		}
	}

	config, err := s.readConfig()
	if err != nil {
		return s.failure(
			models.ErrorCodeExecIOTransient,
			mcpConfigIOErrorDetailCode,
			fmt.Sprintf("The MCP configuration could not be read: %v", err),
		)
	}

	return MCPConfigResult{Success: true, Message: "MCP configuration loaded.", Config: config}
}

// AddMCPRoot grants one folder. The folder must exist and be a directory; the
// stored form is the symlink-resolved absolute path.
func (s *MCPService) AddMCPRoot(path string) MCPConfigResult {
	if s == nil || s.store == nil {
		return s.unavailable()
	}

	normalized, err := mcp.NormalizeRoot(path)
	if err != nil {
		return s.failure(models.ErrorCodeValidationInvalidInput, mcpRootInvalidDetailCode, err.Error())
	}

	if _, err := s.store.Allow(normalized); err != nil {
		return s.ioFailure(err)
	}

	return s.reload("Folder granted.")
}

// RemoveMCPRoot revokes one folder. A folder that is not stored is a no-op.
func (s *MCPService) RemoveMCPRoot(path string) MCPConfigResult {
	if s == nil || s.store == nil {
		return s.unavailable()
	}

	if strings.TrimSpace(path) == "" {
		return s.failure(models.ErrorCodeValidationInvalidInput, mcpRootInvalidDetailCode, "the folder is required")
	}

	removed, err := s.store.Deny(path)
	if err != nil {
		return s.ioFailure(err)
	}

	if len(removed) == 0 {
		return s.reload("The folder was not in the allowlist.")
	}

	return s.reload("Folder revoked.")
}

// AllowMCPTool grants one exact tool ID or a domain prefix ending in a dot.
// A broader deny entry still wins, matching the server's gate.
func (s *MCPService) AllowMCPTool(entry string) MCPConfigResult {
	if s == nil || s.store == nil {
		return s.unavailable()
	}

	normalized, err := mcp.NormalizeGrantEntry(entry)
	if err != nil {
		return s.failure(models.ErrorCodeValidationInvalidInput, mcpGrantInvalidDetailCode, err.Error())
	}

	if _, err := s.store.AllowTool(normalized); err != nil {
		return s.ioFailure(err)
	}

	return s.reload("Tool grant allowed.")
}

// DenyMCPTool denies one exact tool ID or a domain prefix ending in a dot. The
// deny list always wins over the allow list.
func (s *MCPService) DenyMCPTool(entry string) MCPConfigResult {
	if s == nil || s.store == nil {
		return s.unavailable()
	}

	normalized, err := mcp.NormalizeGrantEntry(entry)
	if err != nil {
		return s.failure(models.ErrorCodeValidationInvalidInput, mcpGrantInvalidDetailCode, err.Error())
	}

	if _, err := s.store.DenyTool(normalized); err != nil {
		return s.ioFailure(err)
	}

	return s.reload("Tool grant denied.")
}

// ResetMCPGrants restores the shipped allow/deny defaults. Folder roots are
// kept: resetting grants never changes path containment.
func (s *MCPService) ResetMCPGrants() MCPConfigResult {
	if s == nil || s.store == nil {
		return s.unavailable()
	}

	if _, err := s.store.ResetGrants(); err != nil {
		return s.ioFailure(err)
	}

	return s.reload("MCP grants reset to the shipped defaults.")
}

func (s *MCPService) readConfig() (MCPConfig, error) {
	roots, err := s.store.Roots()
	if err != nil {
		return emptyMCPConfig(), err
	}

	grants, err := s.store.Grants()
	if err != nil {
		return emptyMCPConfig(), err
	}

	return s.snapshot(roots, grants), nil
}

func (s *MCPService) snapshot(roots []string, grants mcp.GrantsConfig) MCPConfig {
	defaults := mcp.DefaultGrants()

	return MCPConfig{
		ConfigPath:   mcp.ConfigPath(s.dir),
		AllowedRoots: nonNilStrings(roots),
		Allow:        nonNilStrings(grants.Allow),
		Deny:         nonNilStrings(grants.Deny),
		Defaults: MCPGrants{
			Allow: nonNilStrings(defaults.Allow),
			Deny:  nonNilStrings(defaults.Deny),
		},
		ServeCommand: MCPServeCommand,
	}
}

func (s *MCPService) reload(message string) MCPConfigResult {
	config, err := s.readConfig()
	if err != nil {
		return s.failure(
			models.ErrorCodeExecIOTransient,
			mcpConfigIOErrorDetailCode,
			fmt.Sprintf("The MCP configuration could not be reread: %v", err),
		)
	}

	return MCPConfigResult{Success: true, Message: message, Config: config}
}

func (s *MCPService) unavailable() MCPConfigResult {
	return MCPConfigResult{
		Success:    false,
		Message:    "The MCP configuration directory is unavailable.",
		Code:       models.ErrorCodeExecIOTransient,
		DetailCode: mcpConfigUnavailableDetailCode,
		Config:     emptyMCPConfig(),
	}
}

func (s *MCPService) ioFailure(err error) MCPConfigResult {
	return s.failure(
		models.ErrorCodeExecIOTransient,
		mcpConfigIOErrorDetailCode,
		fmt.Sprintf("The MCP configuration could not be written: %v", err),
	)
}

func (s *MCPService) failure(code, detailCode, message string) MCPConfigResult {
	return MCPConfigResult{
		Success:    false,
		Message:    message,
		Code:       code,
		DetailCode: detailCode,
		Config:     s.currentConfig(),
	}
}

// currentConfig returns the last readable snapshot, or the empty shape when the
// store is missing or corrupt. A failed edit never blanks the panel.
func (s *MCPService) currentConfig() MCPConfig {
	if s == nil || s.store == nil {
		return emptyMCPConfig()
	}

	config, err := s.readConfig()
	if err != nil {
		return emptyMCPConfig()
	}

	return config
}

func emptyMCPConfig() MCPConfig {
	defaults := mcp.DefaultGrants()

	return MCPConfig{
		AllowedRoots: []string{},
		Allow:        []string{},
		Deny:         []string{},
		Defaults: MCPGrants{
			Allow: nonNilStrings(defaults.Allow),
			Deny:  nonNilStrings(defaults.Deny),
		},
		ServeCommand: MCPServeCommand,
	}
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}
