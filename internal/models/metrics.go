package models

// JobMetric is the aggregated, privacy-light measurement handed to the metrics
// store once a job reaches a terminal status. It carries identifiers, counters
// and stable failure detail codes only: never an error message, an option map
// or a file size that was not available at record time.
type JobMetric struct {
	JobID     string          `json:"jobId"`
	ToolID    string          `json:"toolId"`
	Kind      string          `json:"kind,omitempty"`
	Status    string          `json:"status"`
	StartedAt int64           `json:"startedAt"`
	EndedAt   int64           `json:"endedAt"`
	Items     []JobMetricItem `json:"items"`
}

// JobMetricItem is the per-file part of a JobMetric. DetailCode is the stable
// failure detail code taken from item.Error.DetailCode, falling back to
// item.Error.Code. It is empty for a successful item.
type JobMetricItem struct {
	InputPath  string   `json:"inputPath,omitempty"`
	OutputPath string   `json:"outputPath,omitempty"`
	Outputs    []string `json:"outputs,omitempty"`
	Success    bool     `json:"success"`
	DetailCode string   `json:"detailCode,omitempty"`
}
