package main

import (
	"context"
	"encoding/base64"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func renderMarkdown(ctx context.Context, host frame.Service, id plugin.DocumentIdentity, send frame.Send[string]) (plugin.DocumentIdentity, error) {
	method, err := plugin.ReadDocumentRangeMethod()
	if err != nil {
		return plugin.DocumentIdentity{}, err
	}
	source, err := readSessionSnapshot(ctx, id, func(r plugin.DocumentRange) (string, error) { return method.Query(ctx, host, r) })
	if err != nil {
		return plugin.DocumentIdentity{}, err
	}
	body, err := renderSessionMarkdown(source.Session, source.Items, source.ToolResults)
	if err != nil {
		return plugin.DocumentIdentity{}, err
	}
	result := plugin.IdentifyDocument([]byte(body))
	if err = result.Validate(); err != nil {
		return plugin.DocumentIdentity{}, err
	}
	for len(body) > 0 {
		count := min(len(body), plugin.SessionDocumentChunkBytes)
		for count < len(body) && !utf8.RuneStart(body[count]) {
			count--
		}
		if err := send(ctx, body[:count]); err != nil {
			return plugin.DocumentIdentity{}, err
		}
		body = body[count:]
	}
	return result, nil
}

func readSessionSnapshot(ctx context.Context, id plugin.DocumentIdentity, read func(plugin.DocumentRange) (string, error)) (protocol.SessionArtifact, error) {
	var archive protocol.SessionArtifact
	if err := id.Validate(); err != nil {
		return archive, err
	}
	body := make([]byte, 0, int(id.Bytes))
	for int64(len(body)) < id.Bytes {
		if err := ctx.Err(); err != nil {
			return archive, err
		}
		encoded, err := read(plugin.DocumentRange{Digest: id.Digest, Offset: int64(len(body))})
		if err != nil {
			return archive, err
		}
		chunk, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return archive, err
		}
		if int64(len(chunk)) != min(int64(plugin.SessionDocumentChunkBytes), id.Bytes-int64(len(body))) {
			return archive, errors.New("trajectory: incomplete snapshot range")
		}
		body = append(body, chunk...)
	}
	if plugin.IdentifyDocument(body) != id {
		return archive, errors.New("trajectory: original snapshot digest mismatch")
	}
	if err := json.Unmarshal(body, &archive, json.RejectUnknownMembers(true), framevalue.Numbers()); err != nil {
		return archive, err
	}
	if archive.Version != protocol.SessionArtifactVersion {
		return archive, fmt.Errorf("trajectory: unsupported archive version %d", archive.Version)
	}
	return archive, nil
}
