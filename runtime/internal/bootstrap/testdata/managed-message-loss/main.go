package main

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	frame "github.com/Tangerg/frame/sdk/go"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"

	framewire "github.com/Tangerg/frame/sdk/go/wire"
	"github.com/google/uuid"
)

// faultMode is how the probe disturbs the stdio stream between Runtime and
// the managed backend it launches.
type faultMode string

const (
	withholdRequest      faultMode = "request"
	withholdResponse     faultMode = "response"
	durableCut           faultMode = "durable"
	replaceResponse      faultMode = "replace-response"
	mismatchChatOriginal faultMode = "mismatch-chat-original"
	loseProviderRelease  faultMode = "lose-provider-release"
)

// stage is the durable cut the test selects in the "<evidence>.phase" file
// before each Runtime process it starts.
type stage testsupport.ScheduleCrashPhase

const (
	commitCut          = stage(testsupport.ScheduleCrashCommit)
	editedCut          = stage(testsupport.ScheduleCrashEdited)
	queryCut           = stage(testsupport.ScheduleCrashQuery)
	absentReceipt      = stage(testsupport.ScheduleCrashAbsent)
	conflictingReceipt = stage(testsupport.ScheduleCrashConflict)
	malformedReceipt   = stage(testsupport.ScheduleCrashMalformed)
)

const createScheduleTool = "create"

// A backend unit exports its Tools and receipts besides its contributions;
// these are their members a probe recognises on the Frame process wire.
const (
	callMethod           = "call"
	toolCallMember       = "call"
	toolReceiptMember    = "receipt"
	commandReceiptMember = "get"
)

var errUsage = errors.New("message probe requires a file, backend, method, tool and fault mode")

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (err error) {
	probe, err := newProbe(os.Args[1:])
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	command := exec.CommandContext(ctx, probe.backend)
	command.Stderr = os.Stderr
	input, err := command.StdinPipe()
	if err != nil {
		return err
	}
	output, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}
	defer func() {
		cancel()
		_ = input.Close()
		err = errors.Join(err, command.Wait())
	}()
	forwarded := make(chan error, 1)
	go func() {
		err := probe.forwardRequests(input)
		forwarded <- err
		// A SIGKILLed Runtime reaches the probe only as stdin EOF; cancelling
		// releases a halted cut and stops the backend.
		if err != nil || probe.mode == durableCut {
			cancel()
		}
	}()
	if err := probe.relayResponses(ctx, output); err != nil {
		return err
	}
	select {
	case err := <-forwarded:
		return err
	default:
		return nil
	}
}

type probe struct {
	evidence         string
	backend          string
	method           string
	tool             string
	mode             faultMode
	modelCloseMethod string
	providerRelease  releaseEvidenceFault
	// retained holds each matched request line until its response arrives.
	retained sync.Map
}

func newProbe(args []string) (*probe, error) {
	if len(args) != 5 {
		return nil, errUsage
	}
	mode := faultMode(args[4])
	switch mode {
	case withholdRequest, withholdResponse, durableCut, replaceResponse, mismatchChatOriginal, loseProviderRelease:
	default:
		return nil, errUsage
	}
	p := &probe{evidence: args[0], backend: args[1], method: args[2], tool: args[3], mode: mode}
	if mode == mismatchChatOriginal {
		closeMethod, err := modelprovider.CloseMethod()
		if err != nil {
			return nil, err
		}
		p.modelCloseMethod = closeMethod.Method().Name()
	}
	return p, nil
}

type request struct {
	ID     jsontext.Value `json:"id"`
	Method string         `json:"method"`
	Params struct {
		Member    string         `json:"member"`
		Input     jsontext.Value `json:"input"`
		CommandID string         `json:"commandID"`
	} `json:"params"`
}

// semantic unwraps a Frame call to the member the backend implements.
func (r request) semantic() string {
	if r.Method == callMethod {
		return r.Params.Member
	}
	return r.Method
}

func (r request) toolName() string {
	var call struct {
		Name string `json:"name"`
	}
	if r.semantic() != toolCallMember || json.Unmarshal(r.Params.Input, &call) != nil {
		return ""
	}
	return call.Name
}

func (p *probe) matches(r request) bool {
	return r.semantic() == p.method && (p.tool == "" || r.toolName() == p.tool)
}

// answer is the backend's reply to one Host call: exactly one member is set.
type answer struct {
	Result  jsontext.Value `json:"result"`
	Refusal jsontext.Value `json:"refusal"`
	Error   jsontext.Value `json:"error"`
}

func decodeResult[T any](line []byte) (T, error) {
	var zero T
	var reply answer
	if err := json.Unmarshal(line, &reply); err != nil {
		return zero, err
	}
	if reply.Result == nil {
		return zero, fmt.Errorf("message loss probe: call did not succeed: %s", line)
	}
	err := json.Unmarshal(reply.Result, &zero)
	return zero, err
}

func (p *probe) forwardRequests(backend io.WriteCloser) error {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(nil, framewire.MaxFrameBytes())
	for scanner.Scan() {
		if err := p.forward(backend, append([]byte(nil), scanner.Bytes()...)); err != nil {
			return err
		}
	}
	return errors.Join(scanner.Err(), backend.Close())
}

func (p *probe) forward(backend io.Writer, line []byte) error {
	var message request
	if err := json.Unmarshal(line, &message); err != nil {
		return err
	}
	switch p.mode {
	case withholdRequest:
		if p.matches(message) {
			withheld, err := p.withhold(line, nil)
			if err != nil || withheld {
				return errors.Join(err, errors.New("message loss probe withheld request"))
			}
		}
	case durableCut:
		cut, err := p.stage()
		if err != nil {
			return err
		}
		if cut.retains(message) {
			p.retained.Store(string(message.ID), jsontext.Value(line))
		}
	default:
		if p.matches(message) || p.mode == mismatchChatOriginal && message.semantic() == p.modelCloseMethod ||
			p.mode == loseProviderRelease && message.semantic() == commandReceiptMember {
			p.retained.Store(string(message.ID), jsontext.Value(line))
		}
	}
	_, err := fmt.Fprintln(backend, string(line))
	return err
}

func (p *probe) relayResponses(ctx context.Context, backend io.Reader) error {
	responses := bufio.NewScanner(backend)
	responses.Buffer(nil, framewire.MaxFrameBytes())
	for responses.Scan() {
		line, err := p.relay(ctx, responses.Bytes())
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(os.Stdout, string(line)); err != nil {
			return err
		}
	}
	return responses.Err()
}

func (p *probe) relay(ctx context.Context, line []byte) ([]byte, error) {
	var response struct {
		ID     jsontext.Value `json:"id"`
		Method string         `json:"method"`
	}
	if err := json.Unmarshal(line, &response); err != nil {
		return nil, err
	}
	// The backend numbers its own calls to the Host independently.
	if response.Method != "" {
		return line, nil
	}
	retained, ok := p.retained.LoadAndDelete(string(response.ID))
	if !ok {
		return line, nil
	}
	original := retained.(jsontext.Value)
	switch p.mode {
	case durableCut:
		return p.cut(ctx, original, line)
	case replaceResponse:
		replacement, err := os.ReadFile(p.evidence)
		if err != nil {
			return nil, err
		}
		return replaceReply(line, replacement)
	case mismatchChatOriginal:
		return p.observeModelHandle(original, line)
	case loseProviderRelease:
		return p.interruptProviderRelease(original, line)
	default:
		withheld, err := p.withhold(original, line)
		if err != nil {
			return nil, err
		}
		if withheld {
			return nil, errors.New("message loss probe withheld committed response")
		}
		return line, nil
	}
}

func (p *probe) observeModelHandle(original jsontext.Value, line []byte) ([]byte, error) {
	var incoming request
	if err := json.Unmarshal(original, &incoming); err != nil {
		return nil, err
	}
	if incoming.semantic() == p.modelCloseMethod {
		if _, err := decodeResult[struct{}](line); err != nil {
			return nil, err
		}
		return line, os.WriteFile(p.evidence+".closed", incoming.Params.Input, 0600)
	}
	opened, err := decodeResult[modelprovider.Chat](line)
	if err != nil {
		return nil, err
	}
	handle, err := json.Marshal(opened.Handle)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(p.evidence+".opened", handle, 0600); err != nil {
		return nil, err
	}
	opened.Original = pluginsdk.CommandID(uuid.NewString())
	modified, err := json.Marshal(opened)
	if err != nil {
		return nil, err
	}
	return replaceReply(line, modified)
}

// cut records the exchange at the selected stage. A halting stage then parks
// the probe so the test can SIGKILL Runtime after the backend committed.
func (p *probe) cut(ctx context.Context, original jsontext.Value, line []byte) ([]byte, error) {
	cut, err := p.stage()
	if err != nil {
		return nil, err
	}
	line, err = cut.fault(line)
	if err != nil {
		return nil, err
	}
	record, err := json.Marshal(struct {
		Request       jsontext.Value `json:"request"`
		Response      jsontext.Value `json:"response"`
		DataDirectory string         `json:"dataDirectory"`
	}{original, jsontext.Value(line), os.Getenv("PLUGIN_DATA")})
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(p.evidence+"."+string(cut), record, 0600); err != nil {
		return nil, err
	}
	if !cut.halts() {
		return line, nil
	}
	if err := p.signalReady(); err != nil {
		return nil, err
	}
	<-ctx.Done()
	return nil, context.Cause(ctx)
}

func (p *probe) stage() (stage, error) {
	phase, err := os.ReadFile(p.evidence + ".phase")
	if err != nil {
		return "", err
	}
	return stage(strings.TrimSpace(string(phase))), nil
}

func (p *probe) signalReady() error {
	ready, err := os.OpenFile(p.evidence+".ready", os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := ready.WriteString("ready\n")
	return errors.Join(writeErr, ready.Close())
}

// withhold claims the evidence file exclusively, so only the first matching
// message is lost and every later one, including after a restart, passes.
func (p *probe) withhold(request, response jsontext.Value) (bool, error) {
	evidence, err := json.Marshal(struct {
		DataDirectory string         `json:"dataDirectory"`
		Request       jsontext.Value `json:"request"`
		Response      jsontext.Value `json:"response,omitempty"`
	}{os.Getenv("PLUGIN_DATA"), request, response})
	if err != nil {
		return false, err
	}
	file, err := os.OpenFile(p.evidence, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, writeErr := file.Write(evidence)
	return true, errors.Join(writeErr, file.Close())
}

// cutsCreate reports whether the stage interrupts the create call itself
// rather than the receipt query that recovers it.
func (s stage) cutsCreate() bool {
	return s == commitCut || s == editedCut
}

func (s stage) halts() bool {
	return s.cutsCreate() || s == queryCut
}

func (s stage) retains(r request) bool {
	if s.cutsCreate() {
		return r.toolName() == createScheduleTool
	}
	return r.semantic() == toolReceiptMember
}

// fault rewrites the receipt reply the way a negative stage requires; every
// other stage forwards the backend's reply intact.
func (s stage) fault(response []byte) ([]byte, error) {
	switch s {
	case absentReceipt:
		encoded, err := json.Marshal(pluginsdk.ToolReceipt{})
		if err != nil {
			return nil, err
		}
		return replaceReply(response, encoded)
	case conflictingReceipt:
		return refuseReply(response, frame.Refusal{Code: frame.ConflictCode, Message: "message loss probe: conflicting receipt"})
	case malformedReceipt:
		return replaceReply(response, jsontext.Value(`{"unexpected":"result"}`))
	default:
		return response, nil
	}
}

func replaceReply(response []byte, result jsontext.Value) ([]byte, error) {
	return rewriteReply(response, "result", result)
}

func refuseReply(response []byte, refusal frame.Refusal) ([]byte, error) {
	encoded, err := json.Marshal(refusal)
	if err != nil {
		return nil, err
	}
	return rewriteReply(response, "refusal", encoded)
}

func rewriteReply(response []byte, member string, value jsontext.Value) ([]byte, error) {
	var envelope map[string]jsontext.Value
	if err := json.Unmarshal(response, &envelope); err != nil {
		return nil, err
	}
	for _, outcome := range []string{"result", "refusal", "error"} {
		delete(envelope, outcome)
	}
	envelope[member] = value
	return json.Marshal(envelope)
}
