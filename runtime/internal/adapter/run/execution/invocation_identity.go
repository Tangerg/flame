package execution

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"github.com/Tangerg/scope/agent/interaction"
	scoperun "github.com/Tangerg/scope/agent/run"
)

func modelInvocationID(invocation modelCallSource) string {
	return invocationID("model", sequenceDigest(invocation.effect.String(), invocation.sequence), invocation.sequence)
}

func toolInvocationID(invocation interaction.ToolInvocation) string {
	return logicalToolCallID(invocation.Reference().Process, invocation.ModelCallSequence(), invocation.ToolCallIndex())
}

// Scope locates a proposal by position. The provider's ID and name describe
// the proposal and must not give the same position another identity.
func logicalToolCallID(caller scoperun.ProcessID, modelCallSequence uint64, toolCallIndex uint32) string {
	return invocationID("tool", sequenceDigest(caller.String(), modelCallSequence), uint64(toolCallIndex))
}

func scriptCallID(caller string, index int) string {
	digest := sha256.Sum256([]byte(caller))
	return invocationID("script", digest[:], uint64(index))
}

func sequenceDigest(path string, sequence uint64) []byte {
	digest := sha256.New()
	_, _ = digest.Write([]byte(path))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write([]byte(strconv.FormatUint(sequence, 10)))
	return digest.Sum(nil)
}

func invocationID(namespace string, digest []byte, ordinal uint64) string {
	return namespace + ":" + hex.EncodeToString(digest) + ":" + strconv.FormatUint(ordinal, 10)
}

// callerID names what made a call. The path of an execution grows with every
// delegation, past what an invocation may carry.
func callerID(kind, path string) string {
	return kind + ":" + scoperun.ComputeDigest([]byte(path)).String()
}
