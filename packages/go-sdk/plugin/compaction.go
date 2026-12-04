package plugin

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	pluginmcp "github.com/Tangerg/flame/packages/go-sdk/plugin/mcp"

	"github.com/Tangerg/frame/sdk/go"
	sdk "github.com/Tangerg/go-sdk/mcp"
)

const CompactionReference = "flame.compaction.v1"
const CompactionExport = "compaction"

type CompactionInstructions string

func (s CompactionInstructions) Validate() error {
	if len(s) > 16<<10 || !utf8.ValidString(string(s)) || strings.TrimSpace(string(s)) == "" {
		return errors.New("compaction instructions must be nonempty UTF-8 of at most 16 KiB")
	}
	return nil
}

func CompactionMethod() (*pluginmcp.Method[struct{}, CompactionInstructions], error) {
	return pluginmcp.NewMethod[struct{}, CompactionInstructions](frame.MethodConfig{
		Name: "flame.compaction/instructions.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
		Description: "Provide instructions for summarizing the foldable history. The provider does not receive history.",
	})
}

func CompactionContract() (*plugincontract.Capability, error) {
	method, err := CompactionMethod()
	if err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: CompactionReference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation,
	}, method.Descriptor())
}

func RegisterCompactionInstructions(backend *pluginmcp.Backend, instructions CompactionInstructions) error {
	if err := instructions.Validate(); err != nil {
		return err
	}
	method, err := CompactionMethod()
	if err != nil {
		return err
	}
	if err := method.RegisterServer(backend, nil, func(context.Context, *sdk.ServerSession, pluginmcp.Command[struct{}]) (CompactionInstructions, error) {
		return instructions, nil
	}); err != nil {
		return err
	}
	contract, err := CompactionContract()
	if err != nil {
		return err
	}
	return backend.BindCapability(CompactionExport, contract)
}
