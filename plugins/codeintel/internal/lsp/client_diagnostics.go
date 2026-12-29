package lsp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	frame "github.com/Tangerg/frame/sdk/go"
	"github.com/sourcegraph/jsonrpc2"
)

type DiagnosticsPendingError struct {
	Version         int
	ObservedVersion *int
}

func (e *DiagnosticsPendingError) Error() string {
	if e.ObservedVersion == nil {
		return fmt.Sprintf("lsp: diagnostics pending for document version %d; no analysis observed", e.Version)
	}
	return fmt.Sprintf("lsp: diagnostics pending for document version %d; last observed version %d", e.Version, *e.ObservedVersion)
}

func (c *client) diagnostics(ctx context.Context, abs string, settle time.Duration) ([]Diagnostic, error) {
	content, err := readDocument(ctx, c.workspace, abs)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("lsp: read %s: %w", abs, err), frame.ContextError(ctx))
	}
	return c.diagnosticsContent(ctx, abs, content, settle)
}

func (c *client) diagnosticsContent(ctx context.Context, abs string, content []byte, settle time.Duration) ([]Diagnostic, error) {
	version, err := c.ensureContent(ctx, abs, content)
	if err != nil {
		return nil, err
	}
	if c.syncPolicy.Save.Enabled {
		if err := c.notifySave(ctx, pathToURI(abs), version, content); err != nil {
			return nil, err
		}
	}
	return c.diagnosticsVersion(ctx, abs, version, settle)
}

func (c *client) notifySave(ctx context.Context, uri string, version int, content []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open[uri].version != version {
		return errors.New("lsp: document changed before save notification")
	}
	params := didSaveParams{TextDocument: textDocumentIdentifier{URI: uri}}
	if c.syncPolicy.Save.IncludeText {
		params.Text = new(string(content))
	}
	return c.notify(ctx, "textDocument/didSave", params)
}

func (c *client) diagnosticsVersion(ctx context.Context, abs string, version int, settle time.Duration) ([]Diagnostic, error) {
	uri := pathToURI(abs)
	deadline := time.NewTimer(settle)
	defer deadline.Stop()
	expired := false
	for {
		if err := frame.ContextError(ctx); err != nil {
			return nil, err
		}
		select {
		case <-c.conn.DisconnectNotify():
			return nil, fmt.Errorf("lsp: diagnostics connection ended: %w", errors.Join(jsonrpc2.ErrClosed, c.close().err()))
		default:
		}
		c.mu.Lock()
		ds, ok := c.diags[uri]
		protocolErr := errors.Join(c.diagnosticsErr, ds.protocolErr)
		current := c.open[uri].version
		wait := c.updated
		c.mu.Unlock()
		if protocolErr != nil {
			return nil, fmt.Errorf("lsp: diagnostics notification: %w", protocolErr)
		}
		if current != version {
			return nil, errors.New("lsp: document changed during analysis")
		}
		if ok && ds.version == version {
			return slices.Clone(ds.diagnostics), nil
		}
		if expired {
			pending := &DiagnosticsPendingError{Version: version}
			if ok {
				pending.ObservedVersion = &ds.version
			}
			return nil, pending
		}
		select {
		case <-wait:
		case <-deadline.C:
			expired = true
		case <-c.conn.DisconnectNotify():
		case <-ctx.Done():
		}
	}
}
