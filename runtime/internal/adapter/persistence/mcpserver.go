package persistence

import "github.com/Tangerg/flame/runtime/internal/domain/secret"

type MCPServerStore struct {
	registry secret.Registry
	db       *database
	receipts *idempotencyStore
}
