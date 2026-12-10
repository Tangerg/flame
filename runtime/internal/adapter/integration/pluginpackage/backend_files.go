package pluginpackage

import (
	"fmt"
	"io/fs"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
)

func inspectServerFiles(root packageFiles, s plugin.Server) error {
	packaged, found := s.PackagedCommand()
	if managed, ok := s.Startup.(plugin.ManagedBackend); ok {
		packaged, found = managed.Entry, true
		if !plugin.ValidResourcePath(packaged) {
			return plugin.ErrInvalid
		}
	}
	if found {
		f, err := root.openRegular(packaged, maxPackageBytes)
		if err != nil {
			return fmt.Errorf("pluginpackage: open server command: %w", packageInputError(err))
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("pluginpackage: inspect server command: %w", err)
		}
	}
	workingDirectory, err := s.WorkingDirectory()
	if err != nil {
		return err
	}
	if workingDirectory.Base() == plugin.ReleaseBase {
		_, relative := locate(workingDirectory, "", "")
		info, err := fs.Stat(root.FS, relative)
		if err != nil {
			return fmt.Errorf("%w: server working directory: %w", plugin.ErrInvalid, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: server working directory is not a directory", plugin.ErrInvalid)
		}
	}
	return nil
}
