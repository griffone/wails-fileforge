package models

// Scan modes. The exact mode is the original SHA-256 scanner; the other four
// are read-only reports over the same folders.
const (
	ScanModeExact         = "exact"
	ScanModeSimilarImages = "similarImages"
	ScanModeSimilarVideos = "similarVideos"
	ScanModeBigFiles      = "bigFiles"
	ScanModeBrokenFiles   = "brokenFiles"
)

// Broken-file reason codes. A broken result always carries one of these; the
// message explains the underlying error and the code is stable for the UI.
const (
	BrokenReasonEmptyFile          = "empty_file"
	BrokenReasonUnreadable         = "unreadable"
	BrokenReasonImageDecode        = "image_decode_failed"
	BrokenReasonImageTooLarge      = "image_too_large"
	BrokenReasonPDFInvalid         = "pdf_invalid"
	BrokenReasonPDFEncrypted       = "pdf_encrypted"
	BrokenReasonMediaProbe         = "media_probe_failed"
	BrokenReasonMediaNoStream      = "media_no_stream"
	BrokenReasonProbeTimeout       = "probe_timeout"
	BrokenReasonRuntimeUnavailable = "runtime_unavailable"
)

// DuplicateScanRequest describes a read-only folder scan. It is not a job
// request: the inputs are folders, not files, and nothing is ever written.
type DuplicateScanRequest struct {
	// Directories are the folders to scan. The same folder listed twice (or a
	// folder that contains another requested folder) is scanned once.
	Directories []string `json:"directories"`
	// Recursive walks subfolders. Omitted means true.
	Recursive *bool `json:"recursive,omitempty"`
	// MinSizeBytes skips files smaller than this. Zero uses the mode default;
	// a negative value skips only empty files.
	MinSizeBytes int64 `json:"minSizeBytes,omitempty"`
	// Extensions limits candidates to the listed extensions. Entries may be
	// written with or without the leading dot; an empty list accepts any file.
	Extensions []string `json:"extensions,omitempty"`
	// MaxFiles bounds how many files one scan records. Zero uses the mode
	// default; a negative value disables the cap.
	MaxFiles int `json:"maxFiles,omitempty"`
	// Workers is the hashing/probing concurrency. Zero uses the service default.
	Workers int `json:"workers,omitempty"`
	// Mode is exact, similarImages, similarVideos, bigFiles or brokenFiles.
	// Omitted means exact.
	Mode string `json:"mode,omitempty"`
	// MaxDistance is the dHash Hamming threshold for the similarity modes.
	// Omitted uses 5; 0 is a valid threshold and is honoured through the
	// pointer.
	MaxDistance *int `json:"maxDistance,omitempty"`
	// BigFilesLimit is how many of the largest files bigFiles reports. Zero
	// uses 100.
	BigFilesLimit int `json:"bigFilesLimit,omitempty"`
}

// DuplicateScanGroup is one set of files with identical content. Paths are
// sorted; WastedBytes is the space recoverable by keeping a single copy.
type DuplicateScanGroup struct {
	Hash        string   `json:"hash"`
	SizeBytes   int64    `json:"sizeBytes"`
	Count       int      `json:"count"`
	WastedBytes int64    `json:"wastedBytes"`
	Paths       []string `json:"paths"`
}

// DuplicateScanSimilarMember is one file inside a perceptual group. Distance
// is the Hamming distance to the group's representative. FrameA and FrameB are
// the matched sample times in seconds for videos and are nil for images.
type DuplicateScanSimilarMember struct {
	Path      string   `json:"path"`
	SizeBytes int64    `json:"sizeBytes"`
	Distance  int      `json:"distance"`
	FrameA    *float64 `json:"frameA,omitempty"`
	FrameB    *float64 `json:"frameB,omitempty"`
}

// DuplicateScanSimilarGroup is one set of perceptually similar files. The
// representative is the largest member (the copy worth keeping), and
// WastedBytes is the total size minus the representative's size.
type DuplicateScanSimilarGroup struct {
	Hash                    string                       `json:"hash"`
	Representative          string                       `json:"representative"`
	RepresentativeSizeBytes int64                        `json:"representativeSizeBytes"`
	Count                   int                          `json:"count"`
	WastedBytes             int64                        `json:"wastedBytes"`
	MaxDistance             int                          `json:"maxDistance"`
	Members                 []DuplicateScanSimilarMember `json:"members"`
}

// DuplicateScanBigFile is one entry in the bigFiles report.
type DuplicateScanBigFile struct {
	Path      string `json:"path"`
	Directory string `json:"directory"`
	SizeBytes int64  `json:"sizeBytes"`
}

// DuplicateScanFolderRollup aggregates the scanned files of one folder.
type DuplicateScanFolderRollup struct {
	Directory string `json:"directory"`
	Files     int    `json:"files"`
	SizeBytes int64  `json:"sizeBytes"`
}

// DuplicateScanBrokenFile is a file that failed its decode probe. Reason is a
// stable code; Message is the bounded underlying error and never plain
// "corrupt".
type DuplicateScanBrokenFile struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	SizeBytes int64  `json:"sizeBytes"`
	Reason    string `json:"reason"`
	Message   string `json:"message"`
}

// DuplicateScanTotals summarises one scan. FilesScanned counts the files that
// passed the name, extension and size filters; FilesHashed counts the subset
// that a similarity mode hashed. FilesProbed counts the files a brokenFiles
// scan decoded.
type DuplicateScanTotals struct {
	FilesScanned int   `json:"filesScanned"`
	FilesHashed  int   `json:"filesHashed"`
	FilesProbed  int   `json:"filesProbed"`
	Groups       int   `json:"groups"`
	WastedBytes  int64 `json:"wastedBytes"`
	BytesScanned int64 `json:"bytesScanned"`
	BytesHashed  int64 `json:"bytesHashed"`
	Comparisons  int64 `json:"comparisons"`
}

// DuplicateScanWarning is a non-fatal problem: an unreadable file or folder, or
// a cap that stopped the walk. Path is empty for scan-wide warnings.
type DuplicateScanWarning struct {
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// DuplicateScanProgressEvent is emitted on duplicates/progress. Its shape
// mirrors JobProgressEvent so the activity drawer can merge it the same way;
// ScanID replaces JobID because the work is not a job-engine job.
type DuplicateScanProgressEvent struct {
	ScanID   string      `json:"scanId"`
	Kind     string      `json:"kind,omitempty"`
	Status   string      `json:"status"`
	Progress JobProgress `json:"progress"`
}

// DuplicateScanState is the full snapshot emitted on duplicates/state and
// returned by GetScan. Status uses the shared job status vocabulary so terminal
// states (success, cancelled, failed) render like any other background task.
type DuplicateScanState struct {
	ScanID        string                      `json:"scanId"`
	Kind          string                      `json:"kind,omitempty"`
	Mode          string                      `json:"mode"`
	Success       bool                        `json:"success"`
	Message       string                      `json:"message"`
	Status        string                      `json:"status"`
	Progress      JobProgress                 `json:"progress"`
	Groups        []DuplicateScanGroup        `json:"groups"`
	SimilarGroups []DuplicateScanSimilarGroup `json:"similarGroups"`
	BigFiles      []DuplicateScanBigFile      `json:"bigFiles"`
	FolderRollup  []DuplicateScanFolderRollup `json:"folderRollup"`
	BrokenFiles   []DuplicateScanBrokenFile   `json:"brokenFiles"`
	Totals        DuplicateScanTotals         `json:"totals"`
	Warnings      []DuplicateScanWarning      `json:"warnings"`
	StartedAt     int64                       `json:"startedAt"`
	EndedAt       int64                       `json:"endedAt,omitempty"`
}

// DuplicateScanCaps are the effective limits of one scan. They are returned by
// PreviewScan so the form can warn before anything is read.
type DuplicateScanCaps struct {
	MaxFiles           int   `json:"maxFiles"`
	MaxCandidates      int   `json:"maxCandidates"`
	FrameSamples       int   `json:"frameSamples"`
	MaxDistance        int   `json:"maxDistance"`
	BigFilesLimit      int   `json:"bigFilesLimit"`
	MaxHashedBytes     int64 `json:"maxHashedBytes"`
	MaxProbeImageBytes int64 `json:"maxProbeImageBytes"`
}

// DuplicateScanPlanResponse validates a request without reading file contents.
// It reports the effective limits and the warnings the run would carry.
type DuplicateScanPlanResponse struct {
	Success     bool              `json:"success"`
	Message     string            `json:"message"`
	Mode        string            `json:"mode"`
	Caps        DuplicateScanCaps `json:"caps"`
	Comparisons int64             `json:"comparisons"`
	Warnings    []string          `json:"warnings"`
}

// DuplicateStartResponse is returned when a scan is accepted.
type DuplicateStartResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	ScanID  string `json:"scanId,omitempty"`
}

// DuplicateScanStatusResponse returns one scan snapshot.
type DuplicateScanStatusResponse struct {
	Success bool                `json:"success"`
	Message string              `json:"message"`
	Found   bool                `json:"found"`
	Scan    *DuplicateScanState `json:"scan,omitempty"`
}

// DuplicateScanListResponse lists retained scans, newest first.
type DuplicateScanListResponse struct {
	Success bool                 `json:"success"`
	Message string               `json:"message"`
	Scans   []DuplicateScanState `json:"scans"`
}

// DuplicateScanActionResponse is the result of cancelling a scan.
type DuplicateScanActionResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	ScanID  string `json:"scanId,omitempty"`
}
