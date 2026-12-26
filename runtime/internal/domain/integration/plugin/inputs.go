package plugin

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/sdk/go/plugin/process"
)

// Input is a setting that the backend reads from the variable Key.
type Input struct {
	Label
	ID       string `json:"id"`
	Secret   bool   `json:"secret,omitzero"`
	Required bool   `json:"required,omitzero"`
	Key      string `json:"key"`
}

func (i Input) clone() Input {
	i.Label = i.Label.clone()
	return i
}

func (i Input) name() string { return i.ID }

func (d *Declaration) admitInput(i *Input) error {
	if err := validateDeclarationID(i.ID); err != nil {
		return err
	}
	if err := i.Label.validate(); err != nil {
		return err
	}
	if d.Backend == nil {
		return errors.New("the plugin has no backend that reads it")
	}
	if err := i.validateKey(d.Backend.Runtime); err != nil {
		return err
	}
	for _, other := range d.Inputs {
		if other.ID != i.ID && other.variable() == i.variable() {
			return fmt.Errorf("the input %q sets the variable %s too", other.ID, i.Key)
		}
	}
	return nil
}

// variable names what the input sets. Some hosts ignore the case of a variable.
func (i Input) variable() string { return strings.ToUpper(i.Key) }

func (i Input) validateKey(runtime BackendRuntime) error {
	if err := mcpserver.ValidateEnvironment(map[string]string{i.Key: ""}); err != nil {
		return err
	}
	switch i.variable() {
	case process.NameVariable, process.RootVariable, process.DataVariable:
		return fmt.Errorf("the variable %s is set by Runtime", i.Key)
	case "NODE_OPTIONS", "NODE_PATH", "NODE_REPL_EXTERNAL_MODULE":
		if runtime == Node {
			return fmt.Errorf("the variable %s would change how Runtime starts Node", i.Key)
		}
	}
	return nil
}

func (i Input) takesSameValue(other Input) bool {
	return i.ID == other.ID && i.Secret == other.Secret && i.Key == other.Key
}
