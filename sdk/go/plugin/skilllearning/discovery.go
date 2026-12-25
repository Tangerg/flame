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
	Items []Candidate `json:"items"`
}

// Choice names a Skill and the source that supplies it. A choice without a
// source states that several installed copies supply the name equally.
type Choice struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}
type Catalog struct {
	Entries []Choice `json:"entries"`
}

var discoverMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Candidates, Catalog], frame.MethodConfig{Name: "flame.skills/discover.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Choose which offered source supplies each Skill."})

func DiscoverMethod() (frame.TypedMethod[Candidates, Catalog], error) { return discoverMethod() }
