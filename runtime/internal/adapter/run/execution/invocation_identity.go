package execution

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

const (
	modelInvocationNamespace = "model"
	toolInvocationNamespace  = "tool"
	scriptCallNamespace      = "script"
)

func modelInvocationID(invocation modelCallSource) (runs.InvocationID, error) {
	digest := sha256.New()
	_, _ = digest.Write([]byte(invocation.effect.String()))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(strconv.FormatUint(invocation.sequence, 10)))
	return parsedInvocationID(modelInvocationNamespace, digest.Sum(nil), invocation.sequence)
}

func toolInvocationID(invocation interaction.ToolInvocation) (runs.InvocationID, error) {
	call := invocation.ToolCall()
	return logicalToolCallID(invocation.Reference().Process, invocation.ModelCallSequence(), invocation.ToolCallIndex(), call.ID, call.Name)
}

func logicalToolCallID(
	caller scoperun.ProcessID,
	modelCallSequence uint64,
	toolCallIndex uint32,
	sourceID string,
	name string,
) (runs.InvocationID, error) {
	digest := sha256.New()
	_, _ = digest.Write([]byte(caller.String()))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(strconv.FormatUint(modelCallSequence, 10)))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(sourceID))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(name))
	return parsedInvocationID(toolInvocationNamespace, digest.Sum(nil), uint64(toolCallIndex))
}

// callerID names what made a call. The path of an execution grows with every
// delegation, past what an invocation may carry.
func callerID(kind, path string) string {
	return kind + ":" + scoperun.ComputeDigest([]byte(path)).String()
}

func parsedInvocationID(namespace string, digest []byte, ordinal uint64) (runs.InvocationID, error) {
	return runs.ParseInvocation(
		namespace + ":" + hex.EncodeToString(digest) + ":" + strconv.FormatUint(ordinal, 10),
	)
}
