package sessionartifact

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/spf13/fileflow"
	"github.com/spf13/pathologize"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	portableFilenameByteLimit  = 255
	maximumConflictSuffixBytes = len("-100")
	untitledDocumentStem       = "flame-session"
)

type Store struct{}

// State is how far a publication has committed.
type State uint8

const (
	Uncommitted State = iota
	Visible
	Durable
)

// A visible publication must be adopted even when Err reports a later failure;
// retrying it as uncommitted could replace its identity.
type Publication struct {
	Path  string
	State State
	Err   error
}

func (p Publication) Committed() bool {
	return p.State == Visible || p.State == Durable
}

func (Store) Publish(workspace, title, requestedName string, document session.Document) (result Publication) {
	if err := document.Validate(); err != nil {
		result.Err = err
		return result
	}
	root, err := existingDirectory(workspace)
	if err != nil {
		result.Err = err
		return result
	}
	name, err := documentName(title, requestedName, document.Extension())
	if err != nil {
		result.Err = err
		return result
	}
	destination := pathologize.Join(root, name)
	staged, err := stage(root, document.Bytes())
	if err != nil {
		result.Err = fmt.Errorf("cannot write to %s: %w", root, err)
		return result
	}
	defer func() {
		if err := os.Remove(staged); err != nil && !errors.Is(err, os.ErrNotExist) {
			result.Err = errors.Join(result.Err, err)
		}
	}()
	flow := fileflow.Flow{FindAvailableName: fileflow.FindAvailableNameAuto, NoCreateDirs: true}
	// Staging is in the destination directory. Rename preserves the final path
	// on post-publication cleanup failure; Move discards that evidence.
	return publishStaged(func() (string, error) { return flow.Rename(staged, destination) }, confirmPublication)
}

func publishStaged(publish func() (string, error), confirm func(string) error) Publication {
	path, publishErr := publish()
	result := Publication{Path: path, Err: publishErr}
	if path == "" {
		return result
	}
	result.State = Visible
	if err := confirm(path); err != nil {
		result.Err = errors.Join(publishErr, err)
		return result
	}
	result.State = Durable
	return result
}

func (Store) Load(ctx context.Context, workspace, selectedPath string) (session.Document, error) {
	path, err := resolveInputPath(workspace, selectedPath)
	if err != nil {
		return session.Document{}, err
	}
	body, err := localfile.Read(ctx, path, session.MaximumDocumentBytes)
	if err != nil {
		return session.Document{}, err
	}
	return session.NewDocument(protocol.ExportArchive, body)
}

func existingDirectory(path string) (string, error) {
	root, err := (filesystem.DirectoryResolver{}).ResolveExistingDir(path)
	if err != nil {
		return "", fmt.Errorf("could not use the folder %s: %w", path, localfile.Unusable(err))
	}
	return root, nil
}

func resolveInputPath(workspace, selected string) (string, error) {
	root := ""
	if !filepath.IsAbs(selected) {
		var err error
		root, err = existingDirectory(workspace)
		if err != nil {
			return "", err
		}
	}
	resolved, err := filesystem.ResolvePath(root, selected)
	if err != nil {
		return "", localfile.Unusable(err)
	}
	return resolved, nil
}

func documentName(title, requested, desiredExtension string) (string, error) {
	stem, extension, err := documentStem(title, strings.TrimSpace(requested), desiredExtension)
	if err != nil {
		return "", err
	}
	maximumStemBytes := portableFilenameByteLimit - maximumConflictSuffixBytes - len(extension)
	if maximumStemBytes <= 0 {
		return "", errors.New("the end of the file name is too long")
	}
	stem = pathologize.Clean(stem)
	if stem == "_" {
		stem = untitledDocumentStem
	}
	stem = truncateUTF8(stem, maximumStemBytes)
	cleaned := stem + extension
	if !pathologize.IsClean(cleaned) {
		return "", errors.New("the file name does not work on every system")
	}
	return cleaned, nil
}

func documentStem(title, requested, desiredExtension string) (stem, extension string, err error) {
	if requested == "" {
		if stem = strings.TrimSpace(title); stem == "" {
			stem = untitledDocumentStem
		}
		return stem, desiredExtension, nil
	}
	if strings.ContainsAny(requested, `/\`) || filepath.Base(requested) != requested || requested == "." || requested == ".." {
		return "", "", errors.New("the file name must not contain a folder")
	}
	extension = filepath.Ext(requested)
	if extension == "" {
		return requested, desiredExtension, nil
	}
	if !strings.EqualFold(extension, desiredExtension) {
		return "", "", fmt.Errorf("the file name must end in %s", desiredExtension)
	}
	return strings.TrimSuffix(requested, extension), extension, nil
}

func truncateUTF8(value string, maximumBytes int) string {
	if len(value) <= maximumBytes {
		return value
	}
	end := maximumBytes
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}

func stage(root string, body []byte) (path string, err error) {
	temporary, err := os.CreateTemp(root, ".flame-session-*")
	if err != nil {
		return "", localfile.Unusable(err)
	}
	path = temporary.Name()
	defer func() {
		if closeErr := temporary.Close(); closeErr != nil {
			err = errors.Join(err, localfile.Unusable(closeErr))
		}
		if err != nil {
			if removeErr := os.Remove(temporary.Name()); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				err = errors.Join(err, removeErr)
			}
		}
	}()
	if _, err = temporary.Write(body); err != nil {
		return "", localfile.Unusable(err)
	}
	if err = temporary.Sync(); err != nil {
		return "", localfile.Unusable(err)
	}
	return path, nil
}

func confirmPublication(path string) error {
	file, info, err := filesystem.OpenFile(path, int64(session.MaximumDocumentBytes))
	if err != nil {
		return err
	}
	// An identical existing destination may have been selected instead of the
	// staged inode, so confirm the actual published bytes as well as its name.
	if err := errors.Join(file.Sync(), filesystem.VerifyPathVersion(file, info, path), file.Close()); err != nil {
		return err
	}
	directory, _, err := filesystem.OpenDirectory(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(directory.Sync(), directory.Close())
}
