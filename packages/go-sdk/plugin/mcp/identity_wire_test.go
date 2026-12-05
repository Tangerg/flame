package mcp

import (
	json "encoding/json/v2"
	"fmt"
	"testing"

	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
)

func TestInvocationRejectsAnExplicitlyEmptyCommandIdentity(t *testing.T) {
	query, err := ReceiptQuery()
	if err != nil {
		t.Fatal(err)
	}
	digest := query.Definition().Identity().Digest().String()
	for _, tc := range []struct {
		field string
		valid bool
	}{
		{`"sample-1"`, true},
		{`""`, false},
		{`null`, false},
	} {
		wire := fmt.Sprintf(`{"protocol":%q,"method":%q,"contract":%q,"input":{},"commandId":%s}`, plugincontract.Protocol, ReceiptMethod, digest, tc.field)
		var params invokeParams
		if err := json.Unmarshal([]byte(wire), &params); (err == nil) != tc.valid {
			t.Errorf("decode commandId %s: %v", tc.field, err)
		}
	}
}
