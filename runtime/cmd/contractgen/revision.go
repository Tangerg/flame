package main

import (
	"crypto/sha256"
	json "encoding/json/v2"
	"fmt"
	"slices"

	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Compute once, before stamping any document. No previous generated output,
// sample file path or binding-specific Go spelling participates. Changes to
// behavioral promises without a new shape belong in the system invariants.
func wireRevision(catalog manifest, wire bundle, rpc openrpcDocument) (string, error) {
	catalog.CanonicalSamples = nil
	catalog.Methods = slices.Clone(catalog.Methods)
	for i := range catalog.Methods {
		catalog.Methods[i].GoName = ""
	}
	contract := struct {
		Catalog                   manifest
		Schema                    bundle
		RPC                       openrpcDocument
		Headers                   runtimehttp.HeaderSpec
		Failures                  map[string]protocol.HTTPFailureSpec
		Status                    int
		Document, Stream, Problem string
	}{
		Catalog: catalog, Schema: wire, RPC: rpc,
		Headers: runtimehttp.Contract().Headers, Failures: protocol.HTTPFailures(),
		Status: protocol.RPCCallStatus, Document: protocol.RPCDocumentMediaType,
		Stream: protocol.RPCStreamMediaType, Problem: protocol.HTTPProblemMediaType,
	}
	data, err := json.Marshal(contract, json.Deterministic(true))
	if err != nil {
		return "", fmt.Errorf("encode wire revision: %w", err)
	}
	return fmt.Sprintf("flame.rpc.%x", sha256.Sum256(data)), nil
}
