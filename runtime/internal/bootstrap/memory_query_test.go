package bootstrap

import (
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// memoryRequest addresses the selected release of one Memory installation.
func memoryRequest(r *poMCPRuntime, installation, method string, input any) protocol.CallPluginRequest {
	r.t.Helper()
	return installationCall(r.pluginInstallation(installation), "memory-operations", method, generatedJSON(r.t, input).String())
}

func readMemoryPage(r *poMCPRuntime, installation string, input testsupport.MemoryListV3Input) *testsupport.MemoryListV3Output {
	r.t.Helper()
	return pluginOutput[testsupport.MemoryListV3Output](r, memoryRequest(r, installation, testsupport.MemoryListV3Method, input), "")
}

func memoryAddRequest(r *poMCPRuntime, installation string, input testsupport.MemoryAddV3Input) protocol.CallPluginRequest {
	r.t.Helper()
	return memoryRequest(r, installation, testsupport.MemoryAddV3Method, input)
}

func mustMemoryAdd(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *testsupport.MemoryAddV3OutputItem {
	r.t.Helper()
	result := pluginOutput[testsupport.MemoryAddV3Output](r, request, key)
	if result.Item == nil {
		r.t.Fatal("memory add returned no created item")
	}
	return result.Item
}

func memoryToolsReady(tools []protocol.MCPTool) bool {
	return slices.ContainsFunc(tools, func(value protocol.MCPTool) bool { return value.Name == "search" })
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
