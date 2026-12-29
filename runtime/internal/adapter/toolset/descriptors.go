package toolset

import (
	"reflect"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"
)

type resultProjection func(tool.Result) tool.Result

type resultProjectionContract struct {
	project    resultProjection
	resultType reflect.Type
	enums      func() map[reflect.Type][]string
}

func resultContractFor(name builtin.Name) (resultProjectionContract, bool) {
	if name == builtin.RunScript {
		return scriptResultContract(), true
	}
	switch name.ResultShape() {
	case extension.ResultShapeCommand:
		return commandResultContract(), true
	case extension.ResultShapeSearch:
		return searchResultContract(), true
	case extension.ResultShapePatch:
		return patchResultContract(), true
	default:
		return resultProjectionContract{}, false
	}
}
