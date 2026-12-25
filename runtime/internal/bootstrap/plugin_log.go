package bootstrap

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Tangerg/flame/sdk/go/filesystem"
)

const (
	pluginLogName  = "plugins.log"
	pluginLogLimit = 8 << 20
)

// openPluginLog opens the file that receives the standard error of every plugin
// process. A process runner can outlive its Runtime and keeps the file open, so a
// long log is emptied and never replaced.
func openPluginLog(dataDirectory string) (*os.File, error) {
	log, err := os.OpenFile(filepath.Join(dataDirectory, pluginLogName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, filesystem.PrivateFileMode)
	if err != nil {
		return nil, err
	}
	written, err := log.Stat()
	if err == nil && written.Size() > pluginLogLimit {
		err = log.Truncate(0)
	}
	if err != nil {
		return nil, errors.Join(err, log.Close())
	}
	return log, nil
}
