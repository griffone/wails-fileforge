package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/platform/ffmpegex"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// MaxTagFiles bounds one tag job.
	MaxTagFiles = 1000
	// MaxTagValueLength bounds a single text tag value in characters.
	MaxTagValueLength = 4096
)

// TagField describes one supported text tag and the keys each source may use.
// The canonical Key is the option/JSON name; FFmpegKey is what -metadata
// accepts and ProbeKeys are the normalised names ffprobe reports.
type TagField struct {
	Key       string
	FFmpegKey string
	ProbeKeys []string
}

// TagFields is the supported field order shown by the UI. Cover art is read
// only: it needs a separate -map per container and is deliberately out of v1.
var TagFields = []TagField{
	{Key: "title", FFmpegKey: "title", ProbeKeys: []string{"title", "©nam"}},
	{Key: "artist", FFmpegKey: "artist", ProbeKeys: []string{"artist", "©art"}},
	{Key: "album", FFmpegKey: "album", ProbeKeys: []string{"album", "©alb"}},
	{Key: "albumArtist", FFmpegKey: "album_artist", ProbeKeys: []string{"album_artist", "albumartist", "aart"}},
	{Key: "track", FFmpegKey: "track", ProbeKeys: []string{"track", "trkn"}},
	{Key: "disc", FFmpegKey: "disc", ProbeKeys: []string{"disc", "disk", "disknumber"}},
	{Key: "genre", FFmpegKey: "genre", ProbeKeys: []string{"genre", "©gen"}},
	{Key: "date", FFmpegKey: "date", ProbeKeys: []string{"date", "year", "©day", "tdrc", "tyer"}},
	{Key: "comment", FFmpegKey: "comment", ProbeKeys: []string{"comment", "©cmt"}},
	{Key: "composer", FFmpegKey: "composer", ProbeKeys: []string{"composer", "©wrt"}},
}

// TagSupportedExtensions are the containers v1 reads and writes. Opus uses the
// Ogg container, so it shares the Ogg Vorbis-comment writer.
var TagSupportedExtensions = []string{"mp3", "m4a", "flac", "ogg", "opus"}

// IsTagSupportedContainer reports whether the tag tool handles this extension.
func IsTagSupportedContainer(extension string) bool {
	normalized := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(extension)), ".")
	for _, supported := range TagSupportedExtensions {
		if normalized == supported {
			return true
		}
	}

	return false
}

// Tags is the text metadata the tag tool reads and writes.
type Tags struct {
	Title       string `json:"title,omitempty"`
	Artist      string `json:"artist,omitempty"`
	Album       string `json:"album,omitempty"`
	AlbumArtist string `json:"albumArtist,omitempty"`
	Track       string `json:"track,omitempty"`
	Disc        string `json:"disc,omitempty"`
	Genre       string `json:"genre,omitempty"`
	Date        string `json:"date,omitempty"`
	Comment     string `json:"comment,omitempty"`
	Composer    string `json:"composer,omitempty"`
	HasCoverArt bool   `json:"coverArt"`
}

// Map returns the non-empty tags keyed by canonical option name.
func (t Tags) Map() map[string]string {
	values := make(map[string]string, len(TagFields))
	for _, field := range TagFields {
		if value := strings.TrimSpace(t.Value(field.Key)); value != "" {
			values[field.Key] = value
		}
	}

	return values
}

// Value reads one canonical field from the struct.
func (t Tags) Value(key string) string {
	switch NormalizeTagOptionKey(key) {
	case "title":
		return t.Title
	case "artist":
		return t.Artist
	case "album":
		return t.Album
	case "albumArtist":
		return t.AlbumArtist
	case "track":
		return t.Track
	case "disc":
		return t.Disc
	case "genre":
		return t.Genre
	case "date":
		return t.Date
	case "comment":
		return t.Comment
	case "composer":
		return t.Composer
	default:
		return ""
	}
}

// NormalizeTagOptionKey accepts camelCase, snake_case and lower-case spellings
// so the CLI, recipes and the JSON sidecar can all use the same field names.
// "year" is an accepted alias for "date".
func NormalizeTagOptionKey(raw string) string {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	normalized = strings.NewReplacer("_", "", "-", "", " ", "").Replace(normalized)
	switch normalized {
	case "title":
		return "title"
	case "artist":
		return "artist"
	case "album":
		return "album"
	case "albumartist":
		return "albumArtist"
	case "track", "tracknumber":
		return "track"
	case "disc", "disk", "discnumber":
		return "disc"
	case "genre":
		return "genre"
	case "date", "year":
		return "date"
	case "comment":
		return "comment"
	case "composer":
		return "composer"
	default:
		return ""
	}
}

// TagFFmpegKey maps a canonical field to the -metadata key.
func TagFFmpegKey(key string) (string, bool) {
	canonical := NormalizeTagOptionKey(key)
	for _, field := range TagFields {
		if field.Key == canonical {
			return field.FFmpegKey, true
		}
	}

	return "", false
}

var tagsProbeCommand = func(ctx context.Context, path string) ([]byte, error) {
	return execx.CommandContext(
		ctx,
		"ffprobe",
		"-v", "error",
		"-show_format",
		"-show_streams",
		"-of", "json",
		path,
	).Output()
}

type tagsProbeOutput struct {
	Format struct {
		Tags       map[string]string `json:"tags"`
		FormatName string            `json:"format_name"`
	} `json:"format"`
	Streams []struct {
		CodecType   string            `json:"codec_type"`
		CodecName   string            `json:"codec_name"`
		Tags        map[string]string `json:"tags"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
}

// ProbeTags reads text metadata and cover-art presence. Tags may live on the
// format (MP3/FLAC/M4A) or on the audio stream (Ogg/Opus), so both are merged;
// format tags win when a container reports the same key twice.
func ProbeTags(ctx context.Context, path string) (Tags, *AudioError) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return Tags{}, &AudioError{Code: ErrorCodeInputRequired, Message: "inputPath is required"}
	}

	output, err := tagsProbeCommand(ctx, trimmed)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Tags{}, mapExecutionError(ctxErr, "tag read")
		}
		return Tags{}, mapExecutionError(err, "tag read")
	}

	var parsed tagsProbeOutput
	if err := json.Unmarshal(output, &parsed); err != nil {
		return Tags{}, &AudioError{Code: ErrorCodeTagsReadFailed, Message: "tag metadata could not be parsed", Cause: err}
	}

	merged := make(map[string]string)
	hasCoverArt := false
	for _, stream := range parsed.Streams {
		if stream.Disposition.AttachedPic == 1 {
			hasCoverArt = true
		}
		for key, value := range stream.Tags {
			lower := strings.ToLower(strings.TrimSpace(key))
			if lower == "metadata_block_picture" && strings.TrimSpace(value) != "" {
				hasCoverArt = true
			}
			if _, exists := merged[lower]; !exists {
				merged[lower] = value
			}
		}
	}
	for key, value := range parsed.Format.Tags {
		merged[strings.ToLower(strings.TrimSpace(key))] = value
	}

	tags := Tags{HasCoverArt: hasCoverArt}
	for _, field := range TagFields {
		for _, key := range field.ProbeKeys {
			if value := strings.TrimSpace(merged[key]); value != "" {
				tags = setTagValue(tags, field.Key, value)
				break
			}
		}
	}

	return tags, nil
}

func setTagValue(tags Tags, key, value string) Tags {
	switch NormalizeTagOptionKey(key) {
	case "title":
		tags.Title = value
	case "artist":
		tags.Artist = value
	case "album":
		tags.Album = value
	case "albumArtist":
		tags.AlbumArtist = value
	case "track":
		tags.Track = value
	case "disc":
		tags.Disc = value
	case "genre":
		tags.Genre = value
	case "date":
		tags.Date = value
	case "comment":
		tags.Comment = value
	case "composer":
		tags.Composer = value
	}

	return tags
}

// TagWriteRequest re-muxes the source with new text metadata. Values are keyed
// by canonical field name; empty values are ignored by the caller.
type TagWriteRequest struct {
	InputPath  string
	OutputPath string
	Values     map[string]string
}

// ValidateTagWriteRequest checks the paths, the containers and the values.
func ValidateTagWriteRequest(req TagWriteRequest) *AudioError {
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
	if !IsTagSupportedContainer(ExtensionOf(inputPath)) {
		return &AudioError{
			Code:    ErrorCodeTagsUnsupportedContainer,
			Message: fmt.Sprintf("tags are not editable for .%s; use mp3, m4a, flac, ogg or opus", ExtensionOf(inputPath)),
		}
	}
	if !IsTagSupportedContainer(ExtensionOf(outputPath)) {
		return &AudioError{
			Code:    ErrorCodeTagsUnsupportedContainer,
			Message: fmt.Sprintf("tags are not editable for .%s; use mp3, m4a, flac, ogg or opus", ExtensionOf(outputPath)),
		}
	}
	if len(req.Values) == 0 {
		return &AudioError{Code: ErrorCodeTagsFieldsRequired, Message: "at least one tag field is required"}
	}
	for key, value := range req.Values {
		if _, ok := TagFFmpegKey(key); !ok {
			return &AudioError{Code: ErrorCodeTagsFieldInvalid, Message: fmt.Sprintf("unsupported tag field: %s", key)}
		}
		if len([]rune(value)) > MaxTagValueLength {
			return &AudioError{
				Code:    ErrorCodeTagsValueTooLong,
				Message: fmt.Sprintf("%s is longer than %d characters", key, MaxTagValueLength),
			}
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

// BuildTagWriteArgs copies every stream and replaces only the requested text
// tags. -map 0 keeps an existing cover art picture in the output; v1 does not
// add or replace one.
func BuildTagWriteArgs(req TagWriteRequest) ([]string, *AudioError) {
	if err := ValidateTagWriteRequest(req); err != nil {
		return nil, err
	}

	metadata := make(map[string]string, len(req.Values))
	for key, value := range req.Values {
		ffmpegKey, ok := TagFFmpegKey(key)
		if !ok {
			return nil, &AudioError{Code: ErrorCodeTagsFieldInvalid, Message: fmt.Sprintf("unsupported tag field: %s", key)}
		}
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		metadata[ffmpegKey] = trimmed
	}
	if len(metadata) == 0 {
		return nil, &AudioError{Code: ErrorCodeTagsFieldsRequired, Message: "at least one non-empty tag field is required"}
	}

	keys := make([]string, 0, len(metadata))
	for key := range metadata {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	args := []string{
		"-y",
		"-i", strings.TrimSpace(req.InputPath),
		"-map", "0",
		"-map_metadata", "0",
		"-c", "copy",
	}
	for _, key := range keys {
		args = append(args, "-metadata", key+"="+metadata[key])
	}

	args = ffmpegex.WithGlobalArgs(args)

	return append(args, strings.TrimSpace(req.OutputPath)), nil
}

// WriteTags writes the requested text tags and verifies the result with a
// second ffprobe read before publishing. A value that does not round-trip is a
// typed failure, not a silent mismatch.
func WriteTags(ctx context.Context, probe RuntimeProbe, runner ffmpegex.CommandRunner, req TagWriteRequest, onProgress func(percent float64, message string)) *AudioError {
	probe = resolveRuntimeProbe(probe)
	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		return &AudioError{Code: runtimeErrorCode(runtimeErr), Message: runtimeErrorMessage(runtimeErr), Cause: runtimeErr}
	}
	if runner == nil {
		runner = &ffmpegex.ExecCommandRunner{}
	}
	if validationErr := ValidateTagWriteRequest(req); validationErr != nil {
		return validationErr
	}

	tempPath, tempErr := ffmpegex.TempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &AudioError{Code: ErrorCodeOutputWriteFailed, Message: "tagged output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			ffmpegex.RemoveTempOutput(tempPath)
		}
	}()

	tempRequest := req
	tempRequest.OutputPath = tempPath
	args, argsErr := BuildTagWriteArgs(tempRequest)
	if argsErr != nil {
		return argsErr
	}

	if runErr := ffmpegex.RunWithProgress(ctx, runner, args, 0, onProgress); runErr != nil {
		return mapExecutionError(runErr, "tag write")
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapExecutionError(ctxErr, "tag write")
	}

	readBack, readErr := ProbeTags(ctx, tempPath)
	if readErr != nil {
		return &AudioError{Code: ErrorCodeTagsVerifyFailed, Message: "the tagged file could not be verified", Cause: readErr}
	}
	for key, want := range req.Values {
		got := readBack.Value(key)
		if !TagValuesEqual(want, got) {
			return &AudioError{
				Code:    ErrorCodeTagsVerifyFailed,
				Message: fmt.Sprintf("%s did not round-trip: wrote %q, read %q", key, strings.TrimSpace(want), got),
			}
		}
	}

	if publishErr := ffmpegex.PublishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &AudioError{Code: ErrorCodeOutputWriteFailed, Message: "tagged output could not be published", Cause: publishErr}
	}
	published = true

	return nil
}

// TagValuesEqual compares a written value with the value ffprobe reports.
// Track and disc numbers may gain a "/total" suffix on the way back, so the
// numeric prefix is the comparison for those fields.
func TagValuesEqual(want, got string) bool {
	left := strings.TrimSpace(want)
	right := strings.TrimSpace(got)
	if left == right {
		return true
	}
	if left == "" || right == "" {
		return false
	}
	leftPrefix := strings.SplitN(left, "/", 2)[0]
	rightPrefix := strings.SplitN(right, "/", 2)[0]
	if leftPrefix == rightPrefix {
		if _, err := strconv.Atoi(strings.TrimSpace(leftPrefix)); err == nil {
			return true
		}
	}

	return false
}
