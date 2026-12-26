package pluginpackage

import (
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/sdk/go/capture"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/plugin/packagefile"

	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const (
	maxPackageBytes  int64 = 128 << 20
	maxManifestBytes int64 = 4 << 20
)

// authored is what the author of a package wrote about it.
type authored struct {
	manifest    packagefile.Manifest
	declaration wireDeclaration
}

// readAuthored finds no declaration in a package that does not extend Flame. It
// can still have Skills.
func readAuthored(ctx context.Context, files packageFiles) (authored, error) {
	body, err := files.read(ctx, packagefile.ManifestName, maxManifestBytes)
	if err != nil {
		return authored{}, err
	}
	manifest, err := packagefile.ParseManifest(body)
	if err != nil {
		return authored{}, err
	}
	extension, extends := manifest.Extensions[plugin.Namespace]
	if !extends {
		return authored{manifest: manifest}, nil
	}
	declaration, err := readDeclaration(ctx, files, extension)
	if err != nil {
		return authored{}, err
	}
	return authored{manifest: manifest, declaration: declaration}, nil
}

func readDeclaration(ctx context.Context, files packageFiles, extension jsontext.Value) (wireDeclaration, error) {
	var named struct {
		Declaration string `json:"declaration"`
	}
	if err := framevalue.DecodeValue(extension, &named, packagefile.ManifestName+" extension "+plugin.Namespace); err != nil {
		return wireDeclaration{}, err
	}
	body, err := files.readDeclared(ctx, named.Declaration)
	if err != nil {
		return wireDeclaration{}, err
	}
	// Another version can differ in everything but this member.
	var version struct {
		Protocol string `json:"protocol"`
	}
	if err := json.Unmarshal(body, &version); err != nil {
		return wireDeclaration{}, fmt.Errorf("%s: %w", named.Declaration, err)
	}
	if version.Protocol != plugincontract.Protocol {
		return wireDeclaration{}, fmt.Errorf("the package was made for another version of Flame: %s has the protocol %q, not %q", named.Declaration, version.Protocol, plugincontract.Protocol)
	}
	var declaration wireDeclaration
	return declaration, framevalue.DecodeValue(body, &declaration, named.Declaration)
}

func (a authored) label() plugin.Label {
	return plugin.Label{
		Title: a.declaration.Title, Description: a.manifest.Description,
		LocalizedTitles: a.declaration.LocalizedTitles, LocalizedDescriptions: a.declaration.LocalizedDescriptions,
	}
}

// packageFiles are the files of an author's tree, which can change while it is
// read, or of an imported package, which Frame has captured and verified.
type packageFiles struct {
	fs.FS
	openRegular func(string, int64) (fs.File, error)
}

func authoredFiles(root *os.Root) packageFiles {
	return packageFiles{FS: root.FS(), openRegular: func(name string, limit int64) (fs.File, error) {
		file, _, err := filesystem.OpenFileAt(root, name, limit)
		return file, err
	}}
}

func capturedFiles(files fs.FS) packageFiles {
	return packageFiles{FS: files, openRegular: func(name string, limit int64) (fs.File, error) {
		info, err := fs.Stat(files, name)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, filesystem.ErrNotRegular
		}
		if info.Size() > limit {
			return nil, filesystem.FileSizeLimitError{Size: info.Size(), Limit: limit}
		}
		return files.Open(name)
	}}
}

// errUnreadable is a failure of the host, not of the package.
var errUnreadable = errors.New("pluginpackage: a file of the package cannot be read")

func (f packageFiles) open(ctx context.Context, name string, limit int64) (fs.File, error) {
	if err := frame.ContextError(ctx); err != nil {
		return nil, err
	}
	file, err := f.openRegular(name, limit)
	switch {
	case err == nil:
		return file, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("file %q: %w", name, fs.ErrNotExist)
	case errors.Is(err, filesystem.ErrNotRegular), errors.Is(err, filesystem.ErrFileTooLarge):
		return nil, fmt.Errorf("file %q: %w", name, err)
	default:
		return nil, fmt.Errorf("%w: %w", errUnreadable, err)
	}
}

func (f packageFiles) read(ctx context.Context, name string, limit int64) (_ []byte, err error) {
	file, err := f.open(ctx, name, limit)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	reader, err := capture.NewReader(ctx, file)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	if size := int64(len(body)); size > limit {
		return nil, fmt.Errorf("file %q: %w", name, filesystem.FileSizeLimitError{Size: size, Limit: limit})
	}
	return body, nil
}

// readDeclared reads a document that the declaration names.
func (f packageFiles) readDeclared(ctx context.Context, name string) ([]byte, error) {
	if !plugin.ValidResourcePath(name) || !strings.HasPrefix(name, plugin.Namespace+"/") {
		return nil, fmt.Errorf("%q is no path beneath %s", name, plugin.Namespace)
	}
	return f.read(ctx, name, maxManifestBytes)
}
