package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/platform/ffmpegex"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// Chapter detection modes.
	ChapterModeSilence  = "silence"
	ChapterModeFixed    = "fixed"
	ChapterModeMetadata = "metadata"

	// FormatKeep keeps the source container and copies the stream.
	FormatKeep = "keep"

	// DefaultChapterOptions mirrors the documented defaults.
	DefaultNoiseDB       = -35.0
	DefaultMinSilence    = 0.8
	DefaultMinChapter    = 30.0
	DefaultFixedMinutes  = 10.0
	DefaultChapterPad    = 2
	DefaultChapterNaming = "{name} - {index}"

	// Caps keep a single job bounded: a 12-hour audiobook, no more than 500
	// files, and no more than 10,000 detected silences.
	MaxChapterDurationSeconds = 12 * 60 * 60
	MaxChapters               = 500
	MaxSilenceDetections      = 10000

	maxChapterPadIndex = 6
)

// Silence is one silencedetect interval. Open is true when the source ends
// inside the silence, so End is unknown and the caller closes it at the source
// duration.
type Silence struct {
	Start float64
	End   float64
	Open  bool
}

// ChapterSegment is one planned cut range. Index is filled by the planner;
// Title only carries metadata chapter names.
type ChapterSegment struct {
	Index        int
	StartSeconds float64
	EndSeconds   float64
	Title        string
}

// Duration reports the segment length in seconds.
func (s ChapterSegment) Duration() float64 {
	return s.EndSeconds - s.StartSeconds
}

// ChapterMark is one ffprobe chapter entry.
type ChapterMark struct {
	StartSeconds float64
	EndSeconds   float64
	Title        string
}

var silenceDetectCommand = func(ctx context.Context, args ...string) ([]byte, error) {
	return execx.CommandContext(ctx, "ffmpeg", args...).CombinedOutput()
}

var chaptersProbeCommand = func(ctx context.Context, path string) ([]byte, error) {
	return execx.CommandContext(
		ctx,
		"ffprobe",
		"-v", "error",
		"-show_chapters",
		"-of", "json",
		path,
	).Output()
}

// DetectSilences runs silencedetect and parses the reported intervals. The
// caller supplies the cap so an unexpected stream of detections fails early
// instead of growing an unbounded slice.
func DetectSilences(ctx context.Context, path string, noiseDB, minSilenceSeconds float64, limit int) ([]Silence, *AudioError) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, &AudioError{Code: ErrorCodeInputRequired, Message: "inputPath is required"}
	}
	if limit <= 0 {
		limit = MaxSilenceDetections
	}

	args := []string{
		"-hide_banner", "-loglevel", "info", "-nostats", "-nostdin",
		"-i", trimmed,
		"-af", fmt.Sprintf("silencedetect=noise=%sdB:d=%s", formatSeconds(noiseDB), formatSeconds(minSilenceSeconds)),
		"-f", "null", "-",
	}
	output, err := silenceDetectCommand(ctx, args...)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, mapExecutionError(ctxErr, "silence detection")
		}
		return nil, mapExecutionError(err, "silence detection")
	}

	silences := ParseSilenceDetections(string(output))
	if len(silences) > limit {
		return nil, &AudioError{
			Code:    ErrorCodeChapterDetectionLimit,
			Message: fmt.Sprintf("silence detection found %d silences, more than the %d supported per file", len(silences), limit),
		}
	}

	return silences, nil
}

var silenceStartPattern = regexp.MustCompile(`silence_start:\s*(-?[0-9]+(?:\.[0-9]+)?)`)
var silenceEndPattern = regexp.MustCompile(`silence_end:\s*(-?[0-9]+(?:\.[0-9]+)?)`)

// ParseSilenceDetections turns ffmpeg's log lines into ordered intervals. Lines
// may carry a filter-log prefix, so the parser matches the marker instead of
// assuming the line starts with it. An unclosed interval is marked Open.
func ParseSilenceDetections(output string) []Silence {
	silences := make([]Silence, 0)
	pendingStart := -1.0

	for _, line := range strings.Split(output, "\n") {
		if match := silenceStartPattern.FindStringSubmatch(line); match != nil {
			if value, err := strconv.ParseFloat(match[1], 64); err == nil && !math.IsNaN(value) {
				pendingStart = value
			}
			continue
		}
		if match := silenceEndPattern.FindStringSubmatch(line); match != nil {
			value, err := strconv.ParseFloat(match[1], 64)
			if err != nil || math.IsNaN(value) {
				continue
			}
			if pendingStart < 0 {
				// A close without a start cannot describe an interval.
				continue
			}
			if value > pendingStart {
				silences = append(silences, Silence{Start: pendingStart, End: value})
			}
			pendingStart = -1
		}
	}

	if pendingStart >= 0 {
		silences = append(silences, Silence{Start: pendingStart, Open: true})
	}

	sort.SliceStable(silences, func(i, j int) bool {
		return silences[i].Start < silences[j].Start
	})

	return silences
}

// SegmentsFromSilences splits at the midpoint of every detected silence. The
// midpoint keeps room on both sides of the pause instead of starting a chapter
// at the last audible sample.
func SegmentsFromSilences(silences []Silence, duration, minChapterSeconds float64) []ChapterSegment {
	if duration <= 0 {
		return nil
	}

	cuts := make([]float64, 0, len(silences))
	for _, silence := range silences {
		end := silence.End
		if silence.Open || end <= 0 || end > duration {
			end = duration
		}
		start := silence.Start
		if start < 0 {
			start = 0
		}
		if start >= duration {
			continue
		}
		midpoint := (start + end) / 2
		if midpoint > 0 && midpoint < duration {
			cuts = append(cuts, midpoint)
		}
	}

	return MergeShortSegments(segmentsFromCuts(cuts, duration), minChapterSeconds)
}

// FixedSegments splits the source every minutes minutes. The trailing segment
// is merged into the previous one when it is shorter than minChapterSeconds.
func FixedSegments(duration, minutes, minChapterSeconds float64) []ChapterSegment {
	step := minutes * 60
	if duration <= 0 || step <= 0 {
		return nil
	}

	cuts := make([]float64, 0)
	for boundary := step; boundary < duration; boundary += step {
		cuts = append(cuts, boundary)
	}

	return MergeShortSegments(segmentsFromCuts(cuts, duration), minChapterSeconds)
}

// SegmentsFromChapterMarks reproduces the marked boundaries exactly: chapter
// starts are the cuts, and the source end closes the last chapter. Marks are
// never merged, even when a marked chapter is shorter than minChapter.
func SegmentsFromChapterMarks(marks []ChapterMark, duration float64) []ChapterSegment {
	if len(marks) == 0 {
		return nil
	}

	ordered := append([]ChapterMark(nil), marks...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].StartSeconds < ordered[j].StartSeconds
	})

	if duration <= 0 {
		duration = ordered[len(ordered)-1].EndSeconds
	}
	if duration <= 0 {
		return nil
	}

	cuts := make([]float64, 0, len(ordered))
	for _, mark := range ordered {
		if mark.StartSeconds > 0 && mark.StartSeconds < duration {
			cuts = append(cuts, mark.StartSeconds)
		}
	}

	titles := make(map[float64]string, len(ordered))
	for _, mark := range ordered {
		if mark.Title != "" {
			titles[mark.StartSeconds] = mark.Title
		}
	}

	segments := segmentsFromCuts(cuts, duration)
	for index := range segments {
		if title, ok := titles[roundSeconds(segments[index].StartSeconds)]; ok {
			segments[index].Title = title
		}
	}

	return segments
}

// MergeShortSegments folds every segment shorter than minChapterSeconds into
// its neighbour, keeping the timeline contiguous. A source shorter than
// minChapterSeconds stays a single chapter.
func MergeShortSegments(segments []ChapterSegment, minChapterSeconds float64) []ChapterSegment {
	if len(segments) <= 1 || minChapterSeconds <= 0 {
		return append([]ChapterSegment(nil), segments...)
	}

	merged := append([]ChapterSegment(nil), segments...)
	for {
		changed := false
		for index := 0; index < len(merged); index++ {
			if merged[index].Duration() >= minChapterSeconds {
				continue
			}
			if index > 0 {
				merged[index-1].EndSeconds = merged[index].EndSeconds
				merged = append(merged[:index], merged[index+1:]...)
				changed = true
				break
			}
			if index+1 < len(merged) {
				merged[index+1].StartSeconds = merged[index].StartSeconds
				merged = append(merged[:index], merged[index+1:]...)
				changed = true
				break
			}
			// A single short segment is the whole file; there is nothing to merge.
			return renumberSegments(merged)
		}
		if !changed {
			return renumberSegments(merged)
		}
	}
}

func renumberSegments(segments []ChapterSegment) []ChapterSegment {
	for index := range segments {
		segments[index].Index = index + 1
	}

	return segments
}

// segmentsFromCuts builds contiguous ranges from ordered cut points.
func segmentsFromCuts(cuts []float64, duration float64) []ChapterSegment {
	ordered := append([]float64(nil), cuts...)
	sort.Float64s(ordered)

	segments := make([]ChapterSegment, 0, len(ordered)+1)
	start := 0.0
	for _, cut := range ordered {
		if cut <= start || cut >= duration {
			continue
		}
		segments = append(segments, ChapterSegment{StartSeconds: start, EndSeconds: cut})
		start = cut
	}
	if duration > start {
		segments = append(segments, ChapterSegment{StartSeconds: start, EndSeconds: duration})
	}
	for index := range segments {
		segments[index].Index = index + 1
	}

	return segments
}

func roundSeconds(value float64) float64 {
	return math.Round(value*1000) / 1000
}

// ProbeChapters reads the embedded MP4/ID3 chapter marks. An empty list is a
// valid read: the caller decides whether metadata mode can be satisfied.
func ProbeChapters(ctx context.Context, path string) ([]ChapterMark, *AudioError) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, &AudioError{Code: ErrorCodeInputRequired, Message: "inputPath is required"}
	}

	output, err := chaptersProbeCommand(ctx, trimmed)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, mapExecutionError(ctxErr, "chapter metadata read")
		}
		return nil, mapExecutionError(err, "chapter metadata read")
	}

	var parsed struct {
		Chapters []struct {
			StartTime string            `json:"start_time"`
			EndTime   string            `json:"end_time"`
			Tags      map[string]string `json:"tags"`
		} `json:"chapters"`
	}
	if err := json.Unmarshal(output, &parsed); err != nil {
		return nil, &AudioError{Code: ErrorCodeExecutionFailed, Message: "chapter metadata could not be parsed", Cause: err}
	}

	marks := make([]ChapterMark, 0, len(parsed.Chapters))
	for _, chapter := range parsed.Chapters {
		start, startErr := strconv.ParseFloat(strings.TrimSpace(chapter.StartTime), 64)
		end, endErr := strconv.ParseFloat(strings.TrimSpace(chapter.EndTime), 64)
		if startErr != nil || endErr != nil || math.IsNaN(start) || math.IsNaN(end) || end <= start {
			continue
		}
		marks = append(marks, ChapterMark{
			StartSeconds: start,
			EndSeconds:   end,
			Title:        strings.TrimSpace(chapter.Tags["title"]),
		})
	}

	return marks, nil
}

// RenderChapterName expands the naming template. {name} is the source stem,
// {index} is the 1-based chapter number padded with padIndex digits, and
// {index:0N} overrides the width for that occurrence.
func RenderChapterName(template, stem string, index, padIndex int) (string, *AudioError) {
	if err := ValidateChapterTemplate(template); err != nil {
		return "", err
	}
	if padIndex < 0 || padIndex > maxChapterPadIndex {
		return "", &AudioError{
			Code:    ErrorCodeChapterOptionInvalid,
			Message: fmt.Sprintf("padIndex must be between 0 and %d", maxChapterPadIndex),
		}
	}

	var builder strings.Builder
	for position := 0; position < len(template); {
		open := strings.IndexByte(template[position:], '{')
		if open < 0 {
			builder.WriteString(template[position:])
			break
		}
		open += position
		builder.WriteString(template[position:open])
		close := strings.IndexByte(template[open:], '}')
		if close < 0 {
			return "", &AudioError{Code: ErrorCodeChapterNamingInvalid, Message: "naming template has an unclosed token"}
		}
		close += open
		token := template[open+1 : close]
		switch {
		case token == "name":
			builder.WriteString(stem)
		case token == "index":
			builder.WriteString(padChapterIndex(index, padIndex))
		case strings.HasPrefix(token, "index:0"):
			width, err := strconv.Atoi(strings.TrimPrefix(token, "index:0"))
			if err != nil || width < 1 || width > maxChapterPadIndex {
				return "", &AudioError{Code: ErrorCodeChapterNamingInvalid, Message: fmt.Sprintf("unsupported naming token {%s}", token)}
			}
			builder.WriteString(padChapterIndex(index, width))
		default:
			return "", &AudioError{Code: ErrorCodeChapterNamingInvalid, Message: fmt.Sprintf("unsupported naming token {%s}", token)}
		}
		position = close + 1
	}

	name := sanitizeChapterName(builder.String())
	if name == "" {
		name = fmt.Sprintf("chapter-%s", padChapterIndex(index, padIndex))
	}

	return name, nil
}

// ValidateChapterTemplate rejects unknown tokens and templates that would give
// every chapter the same name.
func ValidateChapterTemplate(template string) *AudioError {
	if strings.TrimSpace(template) == "" {
		return &AudioError{Code: ErrorCodeChapterNamingInvalid, Message: "naming template must not be empty"}
	}
	if !strings.Contains(template, "{index}") && !strings.Contains(template, "{index:0") {
		return &AudioError{Code: ErrorCodeChapterNamingInvalid, Message: "naming template must contain {index}"}
	}
	if strings.Count(template, "{") != strings.Count(template, "}") {
		return &AudioError{Code: ErrorCodeChapterNamingInvalid, Message: "naming template has an unclosed token"}
	}

	return nil
}

func padChapterIndex(index, width int) string {
	if width <= 0 {
		return strconv.Itoa(index)
	}

	return fmt.Sprintf("%0*d", width, index)
}

var invalidChapterNameChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

func sanitizeChapterName(name string) string {
	cleaned := invalidChapterNameChars.ReplaceAllString(name, "-")
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	cleaned = strings.Trim(cleaned, " .")

	return cleaned
}

// ChapterCutRequest describes one stream-copy or re-encode cut. Format "keep"
// copies the source stream; any supported format name forces a re-encode.
type ChapterCutRequest struct {
	InputPath    string
	OutputPath   string
	StartSeconds float64
	EndSeconds   float64
	Format       string
	BitrateKbps  int
}

// IsCopy reports whether the request keeps the source stream untouched.
func (r ChapterCutRequest) IsCopy() bool {
	format := strings.ToLower(strings.TrimSpace(r.Format))
	return format == "" || format == FormatKeep
}

// ValidateChapterCutRequest checks the paths and the range without rejecting an
// existing output: a retry republishes the same planned chapter atomically.
func ValidateChapterCutRequest(req ChapterCutRequest) *AudioError {
	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return &AudioError{Code: ErrorCodeInputRequired, Message: "inputPath is required"}
	}
	outputPath := strings.TrimSpace(req.OutputPath)
	if outputPath == "" {
		return &AudioError{Code: ErrorCodeValidation, Message: "outputPath is required"}
	}
	if fsx.NormalizePathKey(inputPath) == fsx.NormalizePathKey(outputPath) {
		return &AudioError{Code: ErrorCodeOutputCollidesInput, Message: "outputPath collides with inputPath"}
	}
	if req.StartSeconds < 0 {
		return &AudioError{Code: ErrorCodeRangeInvalid, Message: "chapter start must be >= 0"}
	}
	if req.EndSeconds <= req.StartSeconds {
		return &AudioError{Code: ErrorCodeRangeInvalid, Message: "chapter end must be greater than its start"}
	}
	if req.BitrateKbps < 0 {
		return &AudioError{Code: ErrorCodeBitrateInvalid, Message: "bitrateKbps must be >= 0"}
	}
	if !req.IsCopy() {
		if _, formatErr := FormatByName(req.Format); formatErr != nil {
			return formatErr
		}
	}
	if _, err := os.Stat(inputPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &AudioError{Code: ErrorCodeInputNotFound, Message: fmt.Sprintf("input does not exist: %s", inputPath), Cause: err}
		}
		return &AudioError{Code: ErrorCodeInputNotFound, Message: fmt.Sprintf("input is not accessible: %s", inputPath), Cause: err}
	}
	if dirErr := validateOutputDir(outputPath); dirErr != nil {
		return dirErr
	}

	return nil
}

// BuildChapterCutArgs builds one ffmpeg cut. Input seeking keeps the process
// away from the skipped span; with -ss before -i, -to is read on the source
// timeline, so both bounds stay absolute. Stream copy lands on the nearest
// keyframe, which the docs and the plan warning state explicitly.
func BuildChapterCutArgs(req ChapterCutRequest) ([]string, *AudioError) {
	if err := ValidateChapterCutRequest(req); err != nil {
		return nil, err
	}

	args := []string{
		"-y",
		"-ss", formatSeconds(req.StartSeconds),
		"-to", formatSeconds(req.EndSeconds),
		"-i", strings.TrimSpace(req.InputPath),
		"-map", "0:a:0",
		"-map_metadata", "0",
		"-map_chapters", "-1",
	}

	if req.IsCopy() {
		args = append(args, "-c", "copy", "-avoid_negative_ts", "make_zero")
	} else {
		format, formatErr := FormatByName(req.Format)
		if formatErr != nil {
			return nil, formatErr
		}
		args = append(args, "-vn", "-c:a", format.Encoder)
		if !format.Lossless {
			bitrate := req.BitrateKbps
			if bitrate <= 0 {
				bitrate = format.DefaultBitrateKbps
			}
			args = append(args, "-b:a", fmt.Sprintf("%dk", bitrate))
		}
		if format.Name == FormatM4A {
			args = append(args, "-movflags", "+faststart")
		}
	}

	args = ffmpegex.WithGlobalArgs(args)

	return append(args, strings.TrimSpace(req.OutputPath)), nil
}

// CutChapter runs one cut and publishes it atomically. The temp file keeps the
// destination extension so ffmpeg still infers the muxer.
func CutChapter(ctx context.Context, probe RuntimeProbe, runner ffmpegex.CommandRunner, req ChapterCutRequest, onProgress func(percent float64, message string)) *AudioError {
	probe = resolveRuntimeProbe(probe)
	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		return &AudioError{Code: runtimeErrorCode(runtimeErr), Message: runtimeErrorMessage(runtimeErr), Cause: runtimeErr}
	}
	if runner == nil {
		runner = &ffmpegex.ExecCommandRunner{}
	}
	// The plan reserves a new <stem>_chapters directory without creating it, so
	// the first cut creates it before the write check runs.
	if dirErr := fsx.EnsureDir(filepath.Dir(strings.TrimSpace(req.OutputPath)), 0o755); dirErr != nil {
		return &AudioError{Code: ErrorCodeOutputWriteFailed, Message: "chapter output directory could not be created", Cause: dirErr}
	}
	if validationErr := ValidateChapterCutRequest(req); validationErr != nil {
		return validationErr
	}

	tempPath, tempErr := ffmpegex.TempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &AudioError{Code: ErrorCodeOutputWriteFailed, Message: "chapter output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			ffmpegex.RemoveTempOutput(tempPath)
		}
	}()

	tempRequest := req
	tempRequest.OutputPath = tempPath
	args, argsErr := BuildChapterCutArgs(tempRequest)
	if argsErr != nil {
		return argsErr
	}

	duration := req.EndSeconds - req.StartSeconds
	if runErr := ffmpegex.RunWithProgress(ctx, runner, args, duration, onProgress); runErr != nil {
		return mapExecutionError(runErr, "chapter split")
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapExecutionError(ctxErr, "chapter split")
	}

	if publishErr := ffmpegex.PublishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &AudioError{Code: ErrorCodeOutputWriteFailed, Message: "chapter output could not be published", Cause: publishErr}
	}
	published = true

	return nil
}

// ProbedAudio is the subset of ffprobe output the chapter verifier reads.
type ProbedAudio struct {
	Codec           string
	DurationSeconds float64
}

// ProbeAudioFile confirms an output still probes as an audio file.
func ProbeAudioFile(ctx context.Context, path string) (ProbedAudio, bool) {
	metadata, ok := inspect.ProbeVideoMetadata(ctx, strings.TrimSpace(path))
	if !ok || strings.TrimSpace(metadata.AudioCodec) == "" || metadata.DurationSeconds <= 0 {
		return ProbedAudio{}, false
	}

	return ProbedAudio{Codec: metadata.AudioCodec, DurationSeconds: metadata.DurationSeconds}, true
}
