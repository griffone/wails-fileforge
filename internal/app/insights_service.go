package app

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/internal/insights"
	"fileforge-desktop/internal/metrics"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/registry"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// pngSignature is the 8-byte header every PNG file starts with. The recap
// endpoint refuses anything else so a corrupted data URL is reported before it
// is written to disk.
var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// insightsStore is the read/write part of metrics.Store the service needs. It
// is an interface so tests can supply a fake aggregate.
type insightsStore interface {
	Snapshot() metrics.Snapshot
	SetEnabled(enabled bool) error
	Clear() error
}

// saveFileFunc opens the native save dialog. Tests inject one so they never
// open a real dialog.
type saveFileFunc func(title, defaultFilename, displayName, pattern string) (string, error)

// InsightsService exposes the aggregated Insights dashboard, its settings and
// the export/share actions through Wails.
type InsightsService struct {
	store    insightsStore
	registry *registry.Registry
	now      func() time.Time
	saveFile saveFileFunc
	path     string
}

// NewInsightsService builds the service over the shared metrics store and tool
// registry.
func NewInsightsService(store *metrics.Store, reg *registry.Registry) *InsightsService {
	return newInsightsService(store, reg, time.Now, promptInsightsSaveFile, metrics.DefaultPath())
}

func newInsightsService(store insightsStore, reg *registry.Registry, now func() time.Time, saveFile saveFileFunc, path string) *InsightsService {
	if now == nil {
		now = time.Now
	}
	if saveFile == nil {
		saveFile = promptInsightsSaveFile
	}
	if strings.TrimSpace(path) == "" {
		path = metrics.DefaultPath()
	}

	return &InsightsService{
		store:    store,
		registry: reg,
		now:      now,
		saveFile: saveFile,
		path:     path,
	}
}

// GetInsights returns the full dashboard payload for one range.
func (s *InsightsService) GetInsights(rangeValue string) models.InsightsResponse {
	selected, ok := insights.ParseRange(rangeValue)
	if !ok {
		return models.InsightsResponse{
			Success: false,
			Message: fmt.Sprintf("Unsupported range %q. Use 7d, 30d, 90d, 12m or all.", strings.TrimSpace(rangeValue)),
		}
	}

	return s.buildInsights(selected)
}

// GetRecap returns the monthly or yearly recap.
func (s *InsightsService) GetRecap(period string) models.RecapResponse {
	normalized := strings.ToLower(strings.TrimSpace(period))
	if normalized != "month" && normalized != "year" {
		return models.RecapResponse{
			Success: false,
			Message: fmt.Sprintf("Unsupported period %q. Use month or year.", strings.TrimSpace(period)),
		}
	}

	recap := insights.BuildRecap(s.snapshot(), normalized, s.clock())
	topTool := recap.TopTool
	if topTool != "" {
		topTool = s.toolName(topTool)
	}

	return models.RecapResponse{
		Success:          true,
		Message:          "Recap loaded.",
		Period:           normalized,
		From:             recap.From,
		To:               recap.To,
		Files:            recap.Files,
		Jobs:             recap.Jobs,
		InputBytes:       recap.InputBytes,
		OutputBytes:      recap.OutputBytes,
		NetBytes:         recap.NetBytes,
		SavedBytes:       recap.SavedBytes,
		TopTool:          topTool,
		TopToolItems:     recap.TopToolItems,
		BusiestDay:       recap.BusiestDay,
		BusiestDayFiles:  recap.BusiestDayFiles,
		BusiestHour:      recap.BusiestHour,
		StreakDays:       recap.StreakDays,
		MostCommonFormat: recap.MostCommonFormat,
		TimeSavedMinutes: recap.TimeSavedMinutes,
		SuccessRate:      recap.SuccessRate,
		PreviousFiles:    recap.PreviousFiles,
		PreviousBytes:    recap.PreviousBytes,
	}
}

// GetTimeSavedMethodology returns every documented baseline so the dashboard
// can disclose how the time-saved estimate is built.
func (s *InsightsService) GetTimeSavedMethodology() models.TimeSavedMethodologyResponse {
	entries := insights.Methodology()
	rows := make([]models.TimeSavedMethodologyRow, len(entries))
	for index, entry := range entries {
		rows[index] = models.TimeSavedMethodologyRow{
			ToolID:           entry.ToolID,
			Name:             s.toolName(entry.ToolID),
			MinutesPerItem:   entry.MinutesPerItem,
			ManualEquivalent: entry.ManualEquivalent,
		}
	}

	return models.TimeSavedMethodologyResponse{
		Success: true,
		Message: "Time saved methodology loaded.",
		Rows:    rows,
	}
}

// GetSettings reports whether recording is enabled, where the aggregate lives
// and how much it covers.
func (s *InsightsService) GetSettings() models.InsightsSettingsResponse {
	snapshot := s.snapshot()

	return models.InsightsSettingsResponse{
		Success: true,
		Message: "Insights settings loaded.",
		Enabled: snapshot.Enabled,
		Path:    s.path,
		Since:   snapshot.Since,
		Days:    len(snapshot.Days),
	}
}

// SetEnabled toggles recording without deleting any existing aggregate.
func (s *InsightsService) SetEnabled(enabled bool) models.InsightsActionResponse {
	if s == nil || s.store == nil {
		return models.InsightsActionResponse{Success: false, Message: "Insights are not available."}
	}
	if err := s.store.SetEnabled(enabled); err != nil {
		return models.InsightsActionResponse{Success: false, Message: "The insights setting could not be saved."}
	}

	message := "Insights disabled."
	if enabled {
		message = "Insights enabled."
	}

	return models.InsightsActionResponse{Success: true, Message: message}
}

// ClearData deletes every stored aggregate while keeping the enabled flag.
func (s *InsightsService) ClearData() models.InsightsActionResponse {
	if s == nil || s.store == nil {
		return models.InsightsActionResponse{Success: false, Message: "Insights are not available."}
	}
	if err := s.store.Clear(); err != nil {
		return models.InsightsActionResponse{Success: false, Message: "The insights data could not be cleared."}
	}

	return models.InsightsActionResponse{Success: true, Message: "Insights data cleared."}
}

// ExportInsights writes the selected range as JSON or CSV through a native save
// dialog and reports the written path.
func (s *InsightsService) ExportInsights(rangeValue, format string) models.InsightsActionResponse {
	selected, ok := insights.ParseRange(rangeValue)
	if !ok {
		return models.InsightsActionResponse{
			Success: false,
			Message: fmt.Sprintf("Unsupported range %q. Use 7d, 30d, 90d, 12m or all.", strings.TrimSpace(rangeValue)),
		}
	}

	normalizedFormat := strings.ToLower(strings.TrimSpace(format))
	var (
		payload     []byte
		extension   string
		displayName string
		pattern     string
	)
	switch normalizedFormat {
	case "json":
		response := s.buildInsights(selected)
		encoded, err := json.MarshalIndent(response, "", "  ")
		if err != nil {
			return models.InsightsActionResponse{Success: false, Message: "The insights could not be encoded."}
		}
		payload = append(encoded, '\n')
		extension = "json"
		displayName = "JSON files"
		pattern = "*.json"
	case "csv":
		response := s.buildInsights(selected)
		encoded, err := insightsCSV(response.Tools)
		if err != nil {
			return models.InsightsActionResponse{Success: false, Message: "The insights could not be encoded."}
		}
		payload = encoded
		extension = "csv"
		displayName = "CSV files"
		pattern = "*.csv"
	default:
		return models.InsightsActionResponse{
			Success: false,
			Message: fmt.Sprintf("Unsupported format %q. Use json or csv.", strings.TrimSpace(format)),
		}
	}

	defaultName := fmt.Sprintf("fileforge-insights-%s.%s", selected, extension)
	path, err := s.save("Export insights", defaultName, displayName, pattern)
	if err != nil {
		return models.InsightsActionResponse{Success: false, Message: "The save dialog could not be opened."}
	}
	if strings.TrimSpace(path) == "" {
		return models.InsightsActionResponse{Success: false, Message: "Export cancelled."}
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		return models.InsightsActionResponse{Success: false, Message: "The insights file could not be written."}
	}

	return models.InsightsActionResponse{
		Success: true,
		Message: fmt.Sprintf("Insights exported to %s.", path),
	}
}

// SaveRecapImage writes a base64 PNG produced by the share card to disk through
// a native save dialog.
func (s *InsightsService) SaveRecapImage(dataBase64 string, suggestedName string) models.InsightsActionResponse {
	encoded := strings.TrimSpace(dataBase64)
	if encoded == "" {
		return models.InsightsActionResponse{Success: false, Message: "The recap image is empty."}
	}
	if strings.HasPrefix(encoded, "data:") {
		if comma := strings.Index(encoded, ","); comma >= 0 {
			encoded = encoded[comma+1:]
		}
	}

	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return models.InsightsActionResponse{Success: false, Message: "The recap image data is not valid base64."}
	}
	if len(data) == 0 {
		return models.InsightsActionResponse{Success: false, Message: "The recap image is empty."}
	}
	if !bytes.HasPrefix(data, pngSignature) {
		return models.InsightsActionResponse{Success: false, Message: "The recap image is not a valid PNG."}
	}

	path, err := s.save("Save recap image", recapImageName(suggestedName), "PNG images", "*.png")
	if err != nil {
		return models.InsightsActionResponse{Success: false, Message: "The save dialog could not be opened."}
	}
	if strings.TrimSpace(path) == "" {
		return models.InsightsActionResponse{Success: false, Message: "Export cancelled."}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return models.InsightsActionResponse{Success: false, Message: "The recap image could not be written."}
	}

	return models.InsightsActionResponse{
		Success: true,
		Message: fmt.Sprintf("Recap image saved to %s.", path),
	}
}

func (s *InsightsService) buildInsights(selected insights.Range) models.InsightsResponse {
	result := insights.Build(s.snapshot(), insights.Request{Range: selected, Now: s.clock()})

	tools := make([]models.InsightsToolRow, len(result.Tools))
	for index, row := range result.Tools {
		row.Name = s.toolName(row.ToolID)
		tools[index] = row
	}

	return models.InsightsResponse{
		Success:      true,
		Message:      "Insights loaded.",
		Range:        string(selected),
		From:         result.From,
		To:           result.To,
		CoverageDays: result.CoverageDays,
		KPI:          result.KPI,
		Previous:     result.Previous,
		Delta:        result.Delta,
		Daily:        result.Daily,
		Tools:        tools,
		Reliability:  result.Reliability,
		Codes:        result.Codes,
		Formats:      result.Formats,
		Space:        result.Space,
		TimeSaved:    result.TimeSaved,
		Hours:        result.Hours,
		Streak:       result.Streak,
		Enabled:      result.Enabled,
	}
}

func (s *InsightsService) snapshot() metrics.Snapshot {
	if s == nil || s.store == nil {
		return metrics.Snapshot{Enabled: false, Days: []metrics.Day{}}
	}
	snapshot := s.store.Snapshot()
	if snapshot.Days == nil {
		snapshot.Days = []metrics.Day{}
	}

	return snapshot
}

func (s *InsightsService) clock() time.Time {
	if s == nil || s.now == nil {
		return time.Now()
	}

	return s.now()
}

func (s *InsightsService) save(title, defaultFilename, displayName, pattern string) (string, error) {
	if s == nil || s.saveFile == nil {
		return "", errors.New("save dialog is not configured")
	}

	return s.saveFile(title, defaultFilename, displayName, pattern)
}

// toolName resolves a display name from the registry and falls back to the raw
// tool id for unknown or unnamed tools.
func (s *InsightsService) toolName(toolID string) string {
	trimmed := strings.TrimSpace(toolID)
	if trimmed == "" {
		return ""
	}
	if s == nil || s.registry == nil {
		return trimmed
	}
	tool, err := s.registry.GetTool(trimmed)
	if err != nil || tool == nil {
		return trimmed
	}
	if name := strings.TrimSpace(tool.Manifest().Name); name != "" {
		return name
	}

	return trimmed
}

// promptInsightsSaveFile opens the production native save dialog.
func promptInsightsSaveFile(title, defaultFilename, displayName, pattern string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("dialogs are only available in the desktop app")
	}

	dialog := app.Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{
		Title:                title,
		Filename:             strings.TrimSpace(defaultFilename),
		CanCreateDirectories: true,
		Filters: []application.FileFilter{
			{DisplayName: displayName, Pattern: pattern},
		},
	})

	return dialog.PromptForSingleSelection()
}

// insightsCSV renders one row per tool with a stable header. Tool names are
// already enriched by the caller.
func insightsCSV(rows []models.InsightsToolRow) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)

	header := []string{
		"tool", "name", "jobs", "items", "success", "failed", "successRate",
		"p50ms", "p95ms", "mbps", "inputBytes", "outputBytes", "netBytes",
		"timeSavedMinutes",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	for _, row := range rows {
		record := []string{
			row.ToolID,
			row.Name,
			strconv.Itoa(row.Jobs),
			strconv.Itoa(row.Items),
			strconv.Itoa(row.SuccessItems),
			strconv.Itoa(row.FailedItems),
			formatFloat(row.SuccessRate),
			formatFloat(row.P50Ms),
			formatFloat(row.P95Ms),
			formatFloat(row.ThroughputMBps),
			strconv.FormatInt(row.InputBytes, 10),
			strconv.FormatInt(row.OutputBytes, 10),
			strconv.FormatInt(row.NetBytes, 10),
			formatFloat(row.TimeSavedMinutes),
		}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func recapImageName(suggested string) string {
	name := strings.TrimSpace(suggested)
	if name == "" {
		return "fileforge-recap.png"
	}
	if !strings.EqualFold(filepath.Ext(name), ".png") {
		name += ".png"
	}

	return name
}
