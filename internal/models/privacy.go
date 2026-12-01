package models

// JobNetwork is the per-job network receipt. Every terminal job carries one.
// A job that never dialed reports Used=false; a child process that makes its
// own requests (the downloader) reports Used=true with AttributedOnly=true.
type JobNetwork struct {
	Used           bool `json:"used"`
	Operations     int  `json:"operations"`
	AttributedOnly bool `json:"attributedOnly"`
}

// PrivacyEntry is one line of the local egress log. It intentionally has no
// URL, path, query string, file name or user name: only the host, why the
// request was made, how many bytes FileForge itself counted, when, and whether
// FileForge or a child process made the request.
type PrivacyEntry struct {
	Host    string `json:"host"`
	Purpose string `json:"purpose"`
	// Bytes is the response size FileForge counted. It is zero for attributed
	// child-process entries because that traffic cannot be measured here.
	Bytes  int64  `json:"bytes"`
	At     int64  `json:"at"`
	Source string `json:"source"`
}

// PrivacyState is the Settings → Privacy snapshot.
type PrivacyState struct {
	Offline         bool           `json:"offline"`
	RetentionDays   int            `json:"retentionDays"`
	Entries         []PrivacyEntry `json:"entries"`
	QueuedDownloads int            `json:"queuedDownloads"`
}
