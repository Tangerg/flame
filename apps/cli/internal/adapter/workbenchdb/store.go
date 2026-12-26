package workbenchdb

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const databaseName = "authoring.db"

const createRecords = `CREATE TABLE IF NOT EXISTS authoring_records (
	key TEXT PRIMARY KEY,
	body BLOB NOT NULL
) STRICT, WITHOUT ROWID`

type Store struct {
	database  *sql.DB
	lease     *filesystem.Lease
	directory string
}

var errInUse = errors.New("another flame terminal or command is working with this Runtime, finish it first")

func Open(directory string) (*Store, error) {
	store, err := open(directory)
	problem, answered := errors.AsType[*sqlite.Error](err)
	switch {
	case err == nil, errors.Is(err, errInUse):
		return store, err
	case answered && (problem.Code() == sqlite3.SQLITE_NOTADB || problem.Code() == sqlite3.SQLITE_CORRUPT):
		return nil, unreadable(directory, errors.New("the file is damaged"))
	default:
		return nil, fmt.Errorf("could not open the local drafts in %s: %w", directory, localfile.Unusable(err))
	}
}

// unreadable tells how to go on without the records that a damaged disk or
// another version left behind.
func unreadable(directory string, reason error) error {
	return fmt.Errorf("could not read the local drafts in %s: %w, move it away to start without them", filepath.Join(directory, databaseName), reason)
}

func open(directory string) (_ *Store, err error) {
	directory, err = filesystem.CanonicalPath(directory)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(directory, filesystem.PrivateDirectoryMode); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	found, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	lease, err := filesystem.At(directory).Expect(found).TryLease()
	if errors.Is(err, filesystem.ErrLeased) {
		return nil, errInUse
	}
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, lease.Release())
		}
	}()
	if err := prepareDatabaseFile(root); err != nil {
		return nil, err
	}
	address := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(directory, databaseName))}
	query := address.Query()
	query.Set("mode", "rw")
	query.Set("_journal_mode", "DELETE")
	// The rollback journal's removal commits the transaction, so sync its directory too.
	query.Set("_synchronous", "EXTRA")
	address.RawQuery = query.Encode()
	connector, err := sqlite.NewConnector(address.String())
	if err != nil {
		return nil, err
	}
	database := sql.OpenDB(connector)
	database.SetMaxOpenConns(1)
	if _, err := database.Exec(createRecords); err != nil {
		return nil, errors.Join(err, database.Close())
	}
	return &Store{database: database, lease: lease, directory: directory}, nil
}

func prepareDatabaseFile(root *os.Root) error {
	info, err := root.Lstat(databaseName)
	if errors.Is(err, fs.ErrNotExist) {
		file, err := root.OpenFile(databaseName, os.O_RDWR|os.O_CREATE|os.O_EXCL, filesystem.PrivateFileMode)
		if err != nil {
			return err
		}
		return file.Close()
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&^filesystem.PrivateFileMode != 0) {
		return fmt.Errorf("%s must be a regular file with the mode %o", databaseName, filesystem.PrivateFileMode)
	}
	return nil
}

func (s *Store) Close() error {
	return errors.Join(s.database.Close(), s.lease.Release())
}

func (s *Store) verifyDirectory() error {
	err := s.lease.Verify()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New(s.directory + " does not exist any more")
	case errors.Is(err, filesystem.ErrChanged):
		return errors.New("another folder has taken the place of " + s.directory)
	}
	return err
}

const selectRecord = `SELECT key, length(body), CASE WHEN length(body) <= ? THEN body END FROM authoring_records`

func scanRecord(row interface{ Scan(...any) error }, maximumBytes int64) (string, []byte, error) {
	var key string
	var body []byte
	var size int64
	if err := row.Scan(&key, &size, &body); err != nil {
		return "", nil, err
	}
	if size > maximumBytes {
		return "", nil, fmt.Errorf("authoring record %q exceeds %d bytes", key, maximumBytes)
	}
	return key, body, nil
}

func (s *Store) Read(key string, maximumBytes int64) ([]byte, error) {
	if err := s.verifyDirectory(); err != nil {
		return nil, err
	}
	row := s.database.QueryRow(selectRecord+` WHERE key = ?`, maximumBytes, key)
	_, body, err := scanRecord(row, maximumBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fs.ErrNotExist
	}
	return body, err
}

func (s *Store) ScanPrefix(prefix string, maximumBytes int64, visit func(string, []byte) error) error {
	if err := s.verifyDirectory(); err != nil {
		return err
	}
	pattern := strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]").Replace(prefix) + "*"
	rows, err := s.database.Query(selectRecord+` WHERE key GLOB ? ORDER BY key`, maximumBytes, pattern)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		key, body, err := scanRecord(rows, maximumBytes)
		if err != nil {
			return err
		}
		if err := visit(key, body); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) Commit(changes ...workbench.RecordChange) (err error) {
	if err := s.verifyDirectory(); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("%s: %w", filepath.Join(s.directory, databaseName), err)
		}
	}()
	tx, err := s.database.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if rollback := tx.Rollback(); !errors.Is(rollback, sql.ErrTxDone) {
			err = errors.Join(err, rollback)
		}
	}()
	for _, change := range changes {
		if change.Body == nil {
			_, err = tx.Exec(`DELETE FROM authoring_records WHERE key = ?`, change.Key)
		} else {
			_, err = tx.Exec(`INSERT INTO authoring_records (key, body) VALUES (?, ?)
				ON CONFLICT (key) DO UPDATE SET body = excluded.body`, change.Key, change.Body)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
