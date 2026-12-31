package account

//go:generate sh -c "go run ./cmd/descriptor | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../../package/io.github.tangerg.flame/account --ts ../../package/io.github.tangerg.flame/account"

import (
	"errors"

	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
)

const Export = "account"

type Registration struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type State struct {
	Registrations []Registration `json:"registrations"`
	Active        string         `json:"active"`
	Reference     string         `json:"reference"`
	Pending       bool           `json:"pending"`
}

type Selection struct {
	Registration string `json:"registration"`
}

type Authorization struct {
	URL string `json:"url"`
}

type Session struct {
	Reference string `json:"reference"`
}

type Disconnect struct {
	Revoked bool `json:"revoked"`
}

var Status = plugincontract.DeclareMethod(frame.NewTypedMethod[struct{}, State], frame.MethodConfig{
	Name: "flame.coding-plan/accounts.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
	Description: "List local ChatGPT registrations and the current session reference.",
})

var Start = plugincontract.DeclareMethod(frame.NewTypedMethod[Selection, Authorization], frame.MethodConfig{
	Name: "flame.coding-plan/authorize.v1", Kind: frame.Query, Target: extension.ScopeInstallation,
	Description: "Prepare a one-time browser sign-in for a new or saved ChatGPT account.",
})

var SignOut = plugincontract.DeclareMethod(frame.NewTypedMethod[Session, Disconnect], frame.MethodConfig{
	Name: "flame.coding-plan/sign-out.v1", Kind: frame.Command, Target: extension.ScopeInstallation,
	Description: "End the selected session locally and report whether remote revocation was confirmed.",
})

func Capability() (*plugincontract.Capability, error) {
	status, e1 := Status()
	start, e2 := Start()
	signOut, e3 := SignOut()
	if err := errors.Join(e1, e2, e3); err != nil {
		return nil, err
	}
	return plugincontract.NewCapability(plugincontract.CapabilityConfig{
		Reference: "flame.coding-plan.account.v1", Composition: plugincontract.Collection, Scope: extension.ScopeInstallation,
	}, status.Method(), start.Method(), signOut.Method())
}
