package workbench

type RecordChange struct {
	Key  string
	Body []byte // Encoded records are nonempty, leaving nil for removal.
}

type Persistence interface {
	Read(key string, maximumBytes int64) ([]byte, error)
	// The visitor runs with the storage cursor open and must not reenter persistence.
	ScanPrefix(prefix string, maximumBytes int64, visit func(key string, body []byte) error) error
	Commit(changes ...RecordChange) error
	Close() error
}
