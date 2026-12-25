package backend

import (
	"errors"
	"strings"
	"sync"

	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"github.com/Tangerg/flame/sdk/go/plugin/skillprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
)

// These names and the Runtime namespaces are reserved by every backend.
const (
	HostImport     = "host"
	ReceiptsExport = "receipts"
	ToolsExport    = "tools"
)

const HostReference = "io.github.tangerg.flame/host"

const unitPrefix = "backend/"

func UnitID(name string) frame.UnitID { return frame.UnitID(unitPrefix + name) }

func UnitName(id frame.UnitID) (string, bool) { return strings.CutPrefix(string(id), unitPrefix) }

func RequirementSlot(contribution, requirement string) string {
	return contribution + "/" + requirement
}

// HostCapability is every service Runtime offers a backend besides the Runtime
// Protocol. A member answers in every call, or only in the calls Runtime grants
// it to because it continues them.
func HostCapability() (frame.Capability, error) { return hostCapability() }

var hostCapability = sync.OnceValues(func() (frame.Capability, error) {
	generate, generateErr := pluginsdk.GenerateMethod()
	embed, embedErr := pluginsdk.TextEmbeddingMethod()
	conversation, conversationErr := pluginsdk.ConversationMethod()
	readSkill, readSkillErr := skillprovider.ReadUserSkillMethod()
	admitDraft, admitDraftErr := skillprovider.AdmitDraftMethod()
	archiveIdle, archiveIdleErr := skillprovider.ArchiveIdleMethod()
	model, modelErr := pluginsdk.ModelMethod()
	stream, streamErr := pluginsdk.ModelStreamMethod()
	document, documentErr := pluginsdk.ReadDocumentRangeMethod()
	codeTool, codeToolErr := codemode.ToolMethod()
	if err := errors.Join(generateErr, embedErr, conversationErr, readSkillErr, admitDraftErr, archiveIdleErr, modelErr, streamErr, documentErr, codeToolErr); err != nil {
		return frame.Capability{}, err
	}
	return frame.NewCapability(HostReference,
		generate.Method(), embed.Method(), conversation.Method(), readSkill.Method(), admitDraft.Method(), archiveIdle.Method(),
		model.Method(), stream.Method(), document.Method(), codeTool.Method())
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
