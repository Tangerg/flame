package sqlite

import (
	"crypto/sha256"
	"encoding/hex"

	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
)

type AgentMemoryStore struct {
	db framesqlite.Database
}

func NewAgentMemoryStore(db framesqlite.Database) *AgentMemoryStore {
	return &AgentMemoryStore{db: db}
}

func contentDigest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
