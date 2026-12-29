package localstate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	framesqlite "github.com/Tangerg/frame/runtime/sqlite"
	modernsqlite "modernc.org/sqlite"
	sqlite3lib "modernc.org/sqlite/lib"
)

// folder is a private directory for one database. SQLite would go on writing
// into the void after somebody has removed it.
type folder struct {
	path     string
	location filesystem.Location
	content  string
}

func openFolder(path, content string) (folder, error) {
	opened, err := func() (folder, error) {
		canonical, err := filesystem.CanonicalPath(path)
		if err != nil {
			return folder{}, err
		}
		if err := os.MkdirAll(canonical, filesystem.PrivateDirectoryMode); err != nil {
			return folder{}, err
		}
		location := filesystem.At(canonical)
		found, err := location.Stat()
		return folder{path: canonical, location: location.Expect(found), content: content}, err
	}()
	if err != nil {
		return folder{}, fmt.Errorf("could not open the %s in %s: %w", content, path, localfile.Unusable(err))
	}
	return opened, nil
}

func (f folder) openDatabase(statements ...string) (framesqlite.Database, error) {
	database, err := framesqlite.OpenSchema(context.Background(), filepath.Join(f.path, "state.db"), statements)
	if err != nil {
		return framesqlite.Database{}, f.unreadable(err)
	}
	return database, nil
}

// unreadable tells how to go on without what a damaged disk or another version
// left behind.
func (f folder) unreadable(reason error) error {
	if problem, answered := errors.AsType[*modernsqlite.Error](reason); answered && (problem.Code() == sqlite3lib.SQLITE_NOTADB || problem.Code() == sqlite3lib.SQLITE_CORRUPT) {
		reason = errors.New("the file is damaged")
	}
	return fmt.Errorf("could not read the %s: %w, move the folder %s away to start without them", f.content, reason, f.path)
}

func (f folder) verify() error {
	err := f.location.Verify()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New(f.path + " does not exist any more")
	case errors.Is(err, filesystem.ErrChanged):
		return errors.New("another folder has taken the place of " + f.path)
	}
	return err
}

// write has no caller to wait for: an end that is known has to be recorded,
// even while the program is being stopped.
func (f folder) write(database framesqlite.Database, statements func(exec func(statement string, arguments ...any) error) error) error {
	if err := f.verify(); err != nil {
		return err
	}
	if err := database.RunInTx(context.Background(), func(ctx context.Context) error {
		return statements(func(statement string, arguments ...any) error {
			_, err := database.Executor(ctx).ExecContext(ctx, statement, arguments...)
			return err
		})
	}); err != nil {
		return fmt.Errorf("could not save the %s in %s: %w", f.content, f.path, err)
	}
	return nil
}

func (f folder) read(database framesqlite.Database, query string, visit func(scan func(...any) error) error) error {
	if err := f.verify(); err != nil {
		return err
	}
	return database.Read(context.Background(), func(reader framesqlite.Reader) (returned error) {
		rows, err := reader.QueryContext(context.Background(), query)
		if err != nil {
			return err
		}
		defer func() { returned = errors.Join(returned, rows.Close()) }()
		for rows.Next() {
			if err := visit(rows.Scan); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}
