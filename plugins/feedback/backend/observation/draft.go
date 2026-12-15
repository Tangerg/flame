package observation

import (
	"fmt"
	"strings"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/identity"
)

const (
	Positive = "positive"
	Negative = "negative"
)

var ErrInvalid = errkind.New("feedback: invalid observation")

type Draft struct {
	Rating   string            `json:"rating,omitempty"`
	Text     string            `json:"text,omitempty"`
	Criteria map[string]string `json:"criteria,omitempty"`
}

func (d Draft) Validate() error {
	switch d.Rating {
	case "", Positive, Negative:
	default:
		return fmt.Errorf("%w: unknown rating", ErrInvalid)
	}
	for name, result := range d.Criteria {
		if !identity.ValidDeclarationID(name) {
			return fmt.Errorf("%w: invalid criterion name", ErrInvalid)
		}
		switch result {
		case "met", "partiallyMet", "unmet":
		default:
			return fmt.Errorf("%w: unknown criterion result", ErrInvalid)
		}
	}
	if d.Rating == "" && strings.TrimSpace(d.Text) == "" && len(d.Criteria) == 0 {
		return fmt.Errorf("%w: supply a rating, note or assessment", ErrInvalid)
	}
	return nil
}
