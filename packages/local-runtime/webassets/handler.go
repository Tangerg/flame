package webassets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

type Handler struct {
	open   func(string) (fs.File, error)
	policy policy
}

func New(open func(string) (fs.File, error)) (*Handler, error) {
	if open == nil {
		return nil, errors.New("webassets: missing artifact source")
	}
	h := &Handler{open: open}
	data, _, err := h.read(policyFile)
	if err != nil {
		return nil, fmt.Errorf("webassets: read artifact policy: %w", err)
	}
	h.policy, err = parsePolicy(data)
	if err != nil {
		return nil, err
	}
	if err := h.verifyEntryDocument(); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *Handler) verifyEntryDocument() error {
	data, _, err := h.read(entryDocument)
	if err != nil {
		return fmt.Errorf("webassets: read required document: %w", err)
	}
	if !h.policy.Artifacts[entryDocument].matches(data) {
		return errors.New("webassets: required document differs from its artifact policy")
	}
	if !bytes.Contains(data, []byte(h.policy.NoncePlaceholder)) {
		return errors.New("webassets: document has no response nonce placeholder")
	}
	return nil
}

func publicPath(name string) bool {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		return false
	}
	for _, component := range strings.Split(name, "/") {
		if strings.HasPrefix(component, ".") {
			return false
		}
	}
	return true
}

func (h *Handler) read(name string) ([]byte, fs.FileInfo, error) {
	file, err := h.open(name)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}
	if !info.Mode().IsRegular() {
		if err := file.Close(); err != nil {
			return nil, nil, err
		}
		return nil, nil, errors.New("not a regular artifact")
	}
	data, readErr := io.ReadAll(file)
	return data, info, errors.Join(readErr, file.Close())
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set(headerCacheControl, cacheNever)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = entryDocument
	}
	if !publicPath(name) {
		http.NotFound(w, r)
		return
	}
	name, identity, published := h.requestedArtifact(name, r.Header.Get(headerAccept))
	if !published {
		http.NotFound(w, r)
		return
	}
	data, info, err := h.read(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "web artifact unavailable", http.StatusServiceUnavailable)
		}
		return
	}
	if !identity.matches(data) {
		http.Error(w, "web artifact integrity check failed", http.StatusServiceUnavailable)
		return
	}
	if identity.Document != "" {
		h.serveDocument(w, r, identity.Document, data)
		return
	}
	setAssetHeaders(w.Header(), name, identity)
	http.ServeContent(w, r, name, info.ModTime(), bytes.NewReader(data))
}

const (
	headerAccept       = "Accept"
	headerCacheControl = "Cache-Control"
	headerContentType  = "Content-Type"
	headerETag         = "ETag"

	cacheNever      = "no-store"
	cacheRevalidate = "no-cache"
	cacheImmutable  = "public, max-age=31536000, immutable"
)

func (h *Handler) requestedArtifact(name, accept string) (string, artifact, bool) {
	identity, published := h.policy.Artifacts[name]
	if published || path.Ext(name) != "" || !strings.Contains(accept, "text/html") {
		return name, identity, published
	}
	prefix := name + "/"
	for publishedName := range h.policy.Artifacts {
		if strings.HasPrefix(publishedName, prefix) {
			return name, artifact{}, false
		}
	}
	return entryDocument, h.policy.Artifacts[entryDocument], true
}

func setAssetHeaders(header http.Header, name string, identity artifact) {
	header.Set(headerCacheControl, cacheRevalidate)
	if identity.Fingerprint != "" {
		header.Set(headerCacheControl, cacheImmutable)
		header.Set(headerETag, `"`+identity.SHA256+`"`)
	}
	if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
		header.Set(headerContentType, contentType)
	}
}
