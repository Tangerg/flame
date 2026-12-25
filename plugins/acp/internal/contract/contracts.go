package contract

//go:generate sh -c "go run ../../contractgen | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/contracts --ts ../../package/io.github.tangerg.flame/contracts"

import (
	"errors"

	"github.com/Tangerg/flame/plugins/acp/internal/wire"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Export = "native-sessions"

type Methods struct {
	Agents     frame.TypedMethod[wire.AgentsRequest, wire.AgentsResponse]
	Registered frame.TypedMethod[wire.RegisteredRequest, wire.RegisteredSessions]
	List       frame.TypedMethod[wire.ListRequest, wire.NativeSessions]
	Create     frame.TypedMethod[wire.CreateRequest, wire.SessionReceipt]
	Open       frame.TypedMethod[wire.OpenRequest, wire.SessionReceipt]
	Get        frame.TypedMethod[wire.SessionRequest, wire.Session]
	Prompt     frame.TypedMethod[wire.PromptRequest, wire.SessionReceipt]
	Cancel     frame.TypedMethod[wire.TurnRequest, wire.SessionReceipt]
	Permission frame.TypedMethod[wire.AnswerRequest, wire.SessionReceipt]
}

func New() (Methods, error) {
	agents, e1 := method[wire.AgentsRequest, wire.AgentsResponse](wire.Agents, frame.Query, "List the approved ACP agent profiles on the Runtime machine.")
	registered, e2 := method[wire.RegisteredRequest, wire.RegisteredSessions](wire.Registered, frame.Query, "List the sessions that were created or opened here, the latest first, without starting an agent.")
	list, e3 := method[wire.ListRequest, wire.NativeSessions](wire.List, frame.Query, "Ask an agent for its native sessions in the canonical workspace.")
	create, e4 := method[wire.CreateRequest, wire.SessionReceipt](wire.Create, frame.Command, "Create one native ACP session and accept its first prompt.")
	open, e5 := method[wire.OpenRequest, wire.SessionReceipt](wire.Open, frame.Command, "Restore the original native session through an advertised ACP operation.")
	get, e6 := method[wire.SessionRequest, wire.Session](wire.Get, frame.Query, "Read the captured session, its history, permissions and turn settlement.")
	prompt, e7 := method[wire.PromptRequest, wire.SessionReceipt](wire.Prompt, frame.Command, "Accept one prompt for the bound native session.")
	cancel, e8 := method[wire.TurnRequest, wire.SessionReceipt](wire.Cancel, frame.Command, "Request cancellation of the original prompt and await its stop reason.")
	permission, e9 := method[wire.AnswerRequest, wire.SessionReceipt](wire.Permission, frame.Command, "Select an option from the original pending permission.")
	return Methods{agents, registered, list, create, open, get, prompt, cancel, permission}, errors.Join(e1, e2, e3, e4, e5, e6, e7, e8, e9)
}

func method[P, R any](name string, kind frame.MethodKind, description string) (frame.TypedMethod[P, R], error) {
	return frame.NewTypedMethod[P, R](frame.MethodConfig{Name: name, Kind: kind, Target: extension.ScopeInstallation, Description: description})
}

func (m Methods) Capability() (*plugincontract.Capability, error) {
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.acp.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	},
		m.Agents.Method(), m.Registered.Method(), m.List.Method(), m.Create.Method(), m.Open.Method(), m.Get.Method(),
		m.Prompt.Method(), m.Cancel.Method(), m.Permission.Method(),
	)
}
