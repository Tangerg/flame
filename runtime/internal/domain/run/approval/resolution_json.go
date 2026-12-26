package approval

import (
	json "encoding/json/v2"

	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
)

type resolutionDocument struct {
	Decision      Decision        `json:"decision"`
	Edit          *tool.Arguments `json:"editedArguments,omitzero"`
	Reason        string          `json:"reason,omitempty"`
	RememberScope Scope           `json:"rememberScope,omitempty"`
}

func (Resolution) JSONSchemaModel() any { return resolutionDocument{} }

func (r Resolution) MarshalJSON() ([]byte, error) {
	return json.Marshal(resolutionDocument{
		Decision: r.decision, Edit: r.EditedArguments(), Reason: r.reason, RememberScope: r.scope,
	})
}

func (r *Resolution) UnmarshalJSON(data []byte) error {
	var document resolutionDocument
	if err := json.Unmarshal(data, &document, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	resolved, err := Resolve(document.Decision, document.RememberScope, document.Edit, document.Reason)
	if err != nil {
		return err
	}
	*r = resolved
	return nil
}
