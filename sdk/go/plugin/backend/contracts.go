package backend

import (
	"errors"
	"strings"
	"sync"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"github.com/Tangerg/flame/sdk/go/plugin/skilllearning"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framehost "github.com/Tangerg/frame/sdk/go/host"
)

// These names and the Runtime namespaces are reserved by every backend.
const (
	HostImport     = "host"
	ReceiptsExport = "receipts"
	ToolsExport    = "tools"
)

const HostReference = "io.github.tangerg.flame/host"

const unitPrefix = "backend/"

func UnitID(name string) framehost.UnitID { return framehost.UnitID(unitPrefix + name) }

func UnitName(id framehost.UnitID) (string, bool) { return strings.CutPrefix(string(id), unitPrefix) }

func RequirementSlot(contribution, requirement string) string {
	return contribution + "/" + requirement
}

// HostCapability is every service Runtime offers a backend besides the Runtime
// Protocol. Call-scoped members answer only inside the Runtime call that granted them.
func HostCapability() (frame.Capability, error) { return hostCapability() }

var hostCapability = sync.OnceValues(func() (frame.Capability, error) {
	model, modelErr := pluginsdk.ModelMethod()
	stream, streamErr := pluginsdk.ModelStreamMethod()
	selected, selectedErr := pluginsdk.SelectedModelMethod()
	selectedStream, selectedStreamErr := pluginsdk.SelectedModelStreamMethod()
	embed, embedErr := pluginsdk.TextEmbeddingMethod()
	document, documentErr := pluginsdk.ReadDocumentRangeMethod()
	conversation, conversationErr := skilllearning.ConversationMethod()
	read, readErr := skilllearning.ReadSkillMethod()
	admit, admitErr := skilllearning.AdmitMethod()
	codeTool, codeToolErr := codemode.ToolMethod()
	if err := errors.Join(modelErr, streamErr, selectedErr, selectedStreamErr, embedErr, documentErr, conversationErr, readErr, admitErr, codeToolErr); err != nil {
		return frame.Capability{}, err
	}
	return frame.NewCapability(HostReference,
		model.Method(), stream.Method(), selected.Method(), selectedStream.Method(), embed.Method(),
		document.Method(), conversation.Method(), read.Method(), admit.Method(), codeTool.Method())
})

// FixedImports returns the contract of each import every backend unit declares.
func FixedImports() (map[string]frame.Capability, error) {
	imports, runtimeErr := protocol.RuntimeCapabilities()
	host, hostErr := HostCapability()
	if err := errors.Join(runtimeErr, hostErr); err != nil {
		return nil, err
	}
	imports[HostImport] = host
	return imports, nil
}

// FixedExports returns the contract of each export every backend unit declares.
func FixedExports() (map[string]frame.Capability, error) {
	receipts, receiptsErr := pluginsdk.ReceiptsCapability()
	tools, toolsErr := pluginsdk.ToolsCapability()
	if err := errors.Join(receiptsErr, toolsErr); err != nil {
		return nil, err
	}
	return map[string]frame.Capability{ReceiptsExport: receipts, ToolsExport: tools}, nil
}
