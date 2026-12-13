package skilllearning

import (
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/skill"
	frame "github.com/Tangerg/frame/sdk/go"
)

type Candidate struct {
	Name   string      `json:"name"`
	Source string      `json:"source"`
	Scope  skill.Scope `json:"scope"`
}
type Candidates struct {
	Library string      `json:"library"`
	Items   []Candidate `json:"items"`
}
type Choice struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}
type Catalog struct {
	Entries []Choice `json:"entries"`
}

var discoverMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Candidates, Catalog], frame.MethodConfig{Name: "flame.skills/discover.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Select among the host-admitted Skill readers for a human catalog."})

func DiscoverMethod() (frame.TypedMethod[Candidates, Catalog], error) { return discoverMethod() }

var captureMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Candidates, Catalog], frame.MethodConfig{Name: "flame.skills/capture.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Record an interaction's original Skill source choices for exact receipt recovery."})

func CaptureMethod() (frame.TypedMethod[Candidates, Catalog], error) { return captureMethod() }
