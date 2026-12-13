package plugin

import (
	"encoding/base64"
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

const SessionMarkdownReference = "flame.session-markdown.v1"
const SessionDocumentChunkBytes = 64 << 10

type DocumentIdentity struct {
	Digest string `json:"digest"`
	Bytes  int64  `json:"bytes"`
}

func IdentifyDocument(body []byte) DocumentIdentity {
	return DocumentIdentity{Digest: framevalue.Hash(body).String(), Bytes: int64(len(body))}
}

func (d DocumentIdentity) Validate() error {
	if _, err := framevalue.ParseDigest(d.Digest); err != nil {
		return err
	}
	if d.Bytes < 0 || d.Bytes > protocol.MaximumSessionArtifactBytes {
		return errors.New("session export: document exceeds its allowed range")
	}
	return nil
}

type DocumentRange struct {
	Digest string `json:"digest"`
	Offset int64  `json:"offset"`
}

func (d DocumentIdentity) Read(source []byte, r DocumentRange) (string, error) {
	if r.Digest != d.Digest || int64(len(source)) != d.Bytes || r.Offset < 0 || r.Offset >= d.Bytes || r.Offset%SessionDocumentChunkBytes != 0 {
		return "", errors.New("session export: range is not available in this snapshot")
	}
	return base64.StdEncoding.EncodeToString(source[r.Offset:min(r.Offset+SessionDocumentChunkBytes, d.Bytes)]), nil
}

var readDocumentRangeMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[DocumentRange, string], frame.MethodConfig{Name: "flame.session-document/read-range.v1", Kind: frame.Query, Target: extension.ScopeCall, Description: "Read a base64 range of the original immutable session document for this call."})

func ReadDocumentRangeMethod() (frame.TypedMethod[DocumentRange, string], error) {
	return readDocumentRangeMethod()
}

var renderSessionMarkdownMethod = plugincontract.DeclareMethod(frame.NewTypedStreamingMethod[DocumentIdentity, string, DocumentIdentity], frame.MethodConfig{Name: "flame.session-markdown/render.v1", Kind: frame.Query, Target: string(extension.ComponentScopeSession), Description: "Render a coherent session snapshot into ordered Markdown fragments and report the completed document identity."})

func RenderSessionMarkdownMethod() (frame.TypedStreamingMethod[DocumentIdentity, string, DocumentIdentity], error) {
	return renderSessionMarkdownMethod()
}

var sessionMarkdownContract = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: SessionMarkdownReference, Composition: plugincontract.Selection, Scope: string(extension.ComponentScopeSession)}, renderSessionMarkdownMethod)

func SessionMarkdownContract() (*plugincontract.Capability, error) { return sessionMarkdownContract() }

func ValidateRenderedChunk(previous, size int) error {
	if previous < 0 || size <= 0 || size > SessionDocumentChunkBytes || size > protocol.MaximumSessionArtifactBytes-previous {
		return errors.New("session export: invalid rendered chunk")
	}
	return nil
}
