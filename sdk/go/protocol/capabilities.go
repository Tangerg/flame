package protocol

type ServerCapabilities struct {
	Store    Store         `json:"store"`
	Scope    string        `json:"scope"`
	Methods  []string      `json:"methods"`
	Features []string      `json:"features"`
	Limits   RuntimeLimits `json:"limits"`
}

type RuntimeLimits struct {
	RequestBytes  int               `json:"requestBytes"`
	ResponseBytes int               `json:"responseBytes"`
	FrameBytes    int               `json:"frameBytes"`
	PageSize      int               `json:"pageSize"`
	WindowBytes   int               `json:"windowBytes"`
	BatchSize     int               `json:"batchSize"`
	WaitMs        int               `json:"waitMs"`
	HeartbeatMs   int64             `json:"heartbeatMs"`
	ReceiptMs     int64             `json:"receiptMs"`
	DraftMs       int64             `json:"draftMs"`
	UploadBytes   map[string]string `json:"uploadBytes"`
	StagingMs     int64             `json:"stagingMs"`
	ArchiveBytes  string            `json:"archiveBytes"`
	MaxStreams    int               `json:"maxStreams"`
}

// MaximumMessageBytes bounds one encoded Runtime response or stream frame.
const MaximumMessageBytes = 128 << 20
