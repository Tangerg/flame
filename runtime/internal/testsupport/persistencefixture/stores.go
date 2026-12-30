package persistencefixture

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
)

type Stores struct {
	*persistence.Bundle
	*sql.DB
}

func Open(tb testing.TB, ctx context.Context, dataDirectory string) (*Stores, error) {
	tb.Helper()
	bundle, err := persistence.Open(ctx, persistence.Config{DataDirectory: dataDirectory, ValidateDirectory: UnleasedDirectory})
	if err != nil {
		return nil, err
	}
	inspection, err := OpenRawSQL(bundle.DataDirectory)
	if err != nil {
		return nil, errors.Join(err, bundle.Close())
	}
	return &Stores{Bundle: bundle, DB: inspection}, nil
}

func OpenRawSQL(dataDirectory string) (*sql.DB, error) {
	layout, err := localruntime.DataDirectoryAt(dataDirectory)
	if err != nil {
		return nil, err
	}
	return disttest.OpenExistingSQLite(layout.DatabasePath())
}

func (s *Stores) Close() error { return errors.Join(s.Bundle.Close(), s.DB.Close()) }

// A test that opens a data directory without holding the Runtime lease
// has no ownership to verify.
func UnleasedDirectory() error { return nil }
