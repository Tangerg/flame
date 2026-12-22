package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	modernc "modernc.org/sqlite"
)

// RetainedReceipt reads only the public receipt projection of a trusted,
// withdrawn backend. Never initialize the database or ignore its WAL.
func RetainedReceipt(ctx context.Context, path string, id pluginsdk.CommandID, method string, input framevalue.JSON) (_ pluginsdk.Receipt, err error) {
	var empty pluginsdk.Receipt
	if err := input.Validate(); err != nil {
		return empty, err
	}
	request := pluginsdk.ReceiptRequest{ID: id, Method: method, InputDigest: input.Digest()}
	if err := request.Validate(); err != nil {
		return empty, err
	}
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		info, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) && suffix != "" {
			continue
		}
		if err != nil {
			return empty, err
		}
		if !info.Mode().IsRegular() {
			return empty, errors.New("plugin: receipt database requires regular files")
		}
	}
	dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=query_only(ON)&_pragma=trusted_schema(OFF)", url.PathEscape(filepath.ToSlash(path)))
	connector, err := modernc.NewConnector(dsn)
	if err != nil {
		return empty, err
	}
	db := sql.OpenDB(connector)
	defer func() { err = errors.Join(err, db.Close()) }()
	// Owners that retain the full original input expose it directly. Others
	// retain its canonical digest. Each row commits to exactly one.
	var reply []byte
	err = db.QueryRowContext(ctx, `SELECT reply FROM flame_receipts
		WHERE id=? AND method=? AND reply IS NOT NULL
		AND ((input=? AND digest IS NULL) OR (input IS NULL AND digest=?))`,
		string(id), method, input.String(), request.InputDigest.String()).Scan(&reply)
	if errors.Is(err, sql.ErrNoRows) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}
	return pluginsdk.Receipt{Reply: reply}, nil
}
