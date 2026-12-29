package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"unicode/utf8"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
)

func renderMarkdown(ctx context.Context, host frame.Service, id pluginsdk.DocumentIdentity, send frame.Send[string]) (pluginsdk.DocumentIdentity, error) {
	method, err := pluginsdk.ReadDocumentRangeMethod()
	if err != nil {
		return pluginsdk.DocumentIdentity{}, err
	}
	source, err := readSessionSnapshot(ctx, id, func(r pluginsdk.DocumentRange) (string, error) { return method.Query(ctx, host, r) })
	if err != nil {
		return pluginsdk.DocumentIdentity{}, err
	}
	body, err := renderSessionMarkdown(source)
	if err != nil {
		return pluginsdk.DocumentIdentity{}, err
	}
	result := pluginsdk.IdentifyDocument([]byte(body))
	if err = result.Validate(); err != nil {
		return pluginsdk.DocumentIdentity{}, err
	}
	for len(body) > 0 {
		count := min(len(body), pluginsdk.SessionDocumentChunkBytes)
		for count < len(body) && !utf8.RuneStart(body[count]) {
			count--
		}
		if err := send(ctx, body[:count]); err != nil {
			return pluginsdk.DocumentIdentity{}, err
		}
		body = body[count:]
	}
	return result, nil
}

func readSessionSnapshot(ctx context.Context, id pluginsdk.DocumentIdentity, read func(pluginsdk.DocumentRange) (string, error)) (protocol.Archive, error) {
	var archive protocol.Archive
	if err := id.Validate(); err != nil {
		return archive, err
	}
	body := make([]byte, 0, int(id.Bytes))
	for int64(len(body)) < id.Bytes {
		if err := ctx.Err(); err != nil {
			return archive, err
		}
		encoded, err := read(pluginsdk.DocumentRange{Digest: id.Digest, Offset: int64(len(body))})
		if err != nil {
			return archive, err
		}
		chunk, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return archive, err
		}
		if int64(len(chunk)) != min(int64(pluginsdk.SessionDocumentChunkBytes), id.Bytes-int64(len(body))) {
			return archive, errors.New("trajectory: incomplete snapshot range")
		}
		body = append(body, chunk...)
	}
	if pluginsdk.IdentifyDocument(body) != id {
		return archive, errors.New("trajectory: original snapshot digest mismatch")
	}
	if err := protocol.DecodeWire(body, &archive); err != nil {
		return archive, fmt.Errorf("trajectory: read the session: %w", err)
	}
	return archive, nil
}
