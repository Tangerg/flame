package sqlite

import framesqlite "github.com/Tangerg/frame/sdk/go/sqlite"

type AgentMemoryStore struct {
	db framesqlite.Database
}

func NewAgentMemoryStore(db framesqlite.Database) *AgentMemoryStore {
	return &AgentMemoryStore{db: db}
}
