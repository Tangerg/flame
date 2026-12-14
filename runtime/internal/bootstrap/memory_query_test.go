package bootstrap

import (
	"slices"
	"testing"

	memorycontract "github.com/Tangerg/flame/sdk/go/plugin/memory"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func readMemoryPage(r *poMCPRuntime, input memorycontract.ListV3Input) *memorycontract.ListV3Output {
	r.t.Helper()
	request := r.selectedRequest("memory", memorycontract.CapabilityJSON, memorycontract.ListV3Method, input)
	return pluginOutput[memorycontract.ListV3Output](r, request, "")
}

func memoryAddRequest(r *poMCPRuntime, input memorycontract.AddV3Input) protocol.CallPluginRequest {
	r.t.Helper()
	return r.selectedRequest("memory", memorycontract.CapabilityJSON, memorycontract.AddV3Method, input)
}

func mustMemoryAdd(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *memorycontract.AddV3OutputItem {
	r.t.Helper()
	result := pluginOutput[memorycontract.AddV3Output](r, request, key)
	if result.Item == nil {
		r.t.Fatal("memory add returned no created item")
	}
	return result.Item
}

func memoryToolsReady(tools []protocol.MCPTool) bool {
	return slices.ContainsFunc(tools, func(value protocol.MCPTool) bool { return value.Name == memorycontract.SearchToolName })
}

func generatedJSON(t testing.TB, value any) framevalue.JSON {
	t.Helper()
	encoded, err := framevalue.EncodeJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func generatedNumber(t testing.TB, text string) framevalue.Number {
	t.Helper()
	number, err := framevalue.ParseNumber([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return number
}

func generatedInteger(t testing.TB, number framevalue.Number) uint64 {
	t.Helper()
	var integer uint64
	if err := framevalue.DecodeValue([]byte(number.String()), &integer, "generated integer"); err != nil {
		t.Fatal(err)
	}
	return integer
}
