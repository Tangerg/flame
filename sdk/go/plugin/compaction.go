package plugin

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const CompactionReference = "flame.compaction.v1"

type CompactionInstructions string

func (s CompactionInstructions) Validate() error {
	if len(s) > 16<<10 || !utf8.ValidString(string(s)) || strings.TrimSpace(string(s)) == "" {
		return errors.New("compaction instructions must be nonempty UTF-8 of at most 16 KiB")
	}
	return nil
}

func CompactionMethod() (frame.TypedMethod[struct{}, CompactionInstructions], error) {
	return frame.NewTypedMethod[struct{}, CompactionInstructions](frame.MethodConfig{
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

func CompactionInstructionsImplementation(instructions CompactionInstructions) (frame.Implementation, error) {
	if err := instructions.Validate(); err != nil {
		return frame.Implementation{}, err
	}
	method, err := CompactionMethod()
	if err != nil {
		return frame.Implementation{}, err
	}
	return method.ImplementQuery(func(context.Context, struct{}) (CompactionInstructions, error) {
		return instructions, nil
	})
}
