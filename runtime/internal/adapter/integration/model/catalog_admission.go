package model

import (
	"errors"

	flamemodel "github.com/Tangerg/flame/packages/go-sdk/model"
	"github.com/Tangerg/scope/models/catalog"
)

// catalogAdmission captures an exact selection with the model facts its
// adapter published, validating reasoning effort and input modalities against
// that one capture. A catalog miss stays admissible: compatible endpoints may
// expose private models, and absence neither proves unavailability nor invents
// token limits.
type catalogAdmission struct {
	selection flamemodel.Selection
	metadata  *catalog.Model
}

func newCatalogAdmission(selection flamemodel.Selection, metadata *catalog.Model) (catalogAdmission, error) {
	if err := selection.ValidateExact(); err != nil {
		return catalogAdmission{}, err
	}
	admitted := catalogAdmission{selection: selection}
	if metadata != nil {
		if err := metadata.Validate(); err != nil {
			return catalogAdmission{}, err
		}
		if metadata.ID != selection.Model() {
			return catalogAdmission{}, errors.New("model: catalog facts belong to another selection")
		}
		cloned := metadata.Clone()
		admitted.metadata = &cloned
	}
	if err := admitted.admitReasoning(); err != nil {
		return catalogAdmission{}, err
	}
	return admitted, nil
}

func (a catalogAdmission) Selection() flamemodel.Selection { return a.selection }
