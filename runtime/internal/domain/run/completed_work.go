package run

import "time"

type CompletedWork struct {
	ToolCalls  int64
	Compacted  bool
	FinishedAt time.Time
}
