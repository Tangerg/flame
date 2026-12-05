package main

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/Tangerg/flame/packages/go-sdk/filesystem"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/wiregen"
)

const protocolVersionMember = "protocolVersion"

func writeSamples(source, destination string) error {
	artifact, err := syncSampleVersion(filepath.Join(source, "session.artifact.json"), "version", jsontext.Value(strconv.Itoa(protocol.SessionArtifactVersion)))
	if err != nil {
		return err
	}
	response := struct {
		Format   protocol.ExportFormat `json:"format"`
		Artifact jsontext.Value        `json:"artifact"`
	}{protocol.ExportFormatJSON, artifact}
	if err := writeJSON(filepath.Join(source, "method.sessions.export.resp.json"), response); err != nil {
		return err
	}
	samples := contractSamples()
	retained := make(map[string]bool, len(samples))
	for _, sample := range samples {
		path := filepath.Join(source, sample.File)
		var encoded []byte
		if _, versioned := protocol.WireFieldNamed(sample.Type, protocolVersionMember); versioned {
			encoded, err = syncSampleVersion(path, protocolVersionMember, jsontext.Value(wiregen.Literal(protocol.Version)))
		} else {
			encoded, err = os.ReadFile(path)
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(destination, sample.File), encoded, filesystem.SharedFileMode); err != nil {
			return err
		}
		retained[sample.File] = true
	}
	previous, err := filepath.Glob(filepath.Join(destination, "*.json"))
	if err != nil {
		return err
	}
	for _, path := range previous {
		if !retained[filepath.Base(path)] {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	return nil
}

func syncSampleVersion(path, member string, version jsontext.Value) (jsontext.Value, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	current, err := refreshSampleVersion(encoded, member, version)
	if err != nil {
		return nil, fmt.Errorf("refresh %s: %w", path, err)
	}
	if !bytes.Equal(current, encoded) {
		if err := os.WriteFile(path, current, filesystem.SharedFileMode); err != nil {
			return nil, err
		}
	}
	return current, nil
}

func refreshSampleVersion(encoded []byte, member string, version jsontext.Value) ([]byte, error) {
	reader := jsontext.NewDecoder(bytes.NewReader(encoded))
	root, err := reader.ReadToken()
	if err != nil {
		return nil, err
	}
	if root.Kind() != jsontext.KindBeginObject {
		return nil, errors.New("expected a JSON object")
	}
	var start, end int
	for {
		name, err := reader.ReadToken()
		if err != nil {
			return nil, err
		}
		if name.Kind() == jsontext.KindEndObject {
			break
		}
		versioned := name.String() == member
		value, err := reader.ReadValue()
		if err != nil {
			return nil, err
		}
		if versioned {
			if value.Kind() != version.Kind() {
				return nil, fmt.Errorf("unexpected JSON kind for %s: %s", member, value.Kind())
			}
			end = int(reader.InputOffset())
			start = end - len(value)
		}
	}
	if _, err := reader.ReadToken(); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("unexpected JSON after the sample")
	}
	if start == end {
		return encoded, nil
	}
	return slices.Concat(encoded[:start], version, encoded[end:]), nil
}
