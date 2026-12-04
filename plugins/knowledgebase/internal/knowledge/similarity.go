package knowledge

import (
	json "encoding/json/v2"
	"strconv"

	"github.com/Tangerg/frame/sdk/go/value"
)

type similarity float64

func (similarity) JSONSchemaModel() any { return value.Number{} }

func (s similarity) MarshalJSON() ([]byte, error) { return json.Marshal(float64(s)) }

func (s *similarity) UnmarshalJSON(data []byte) error {
	score, err := strconv.ParseFloat(string(data), 64)
	if err != nil {
		return err
	}
	*s = similarity(score)
	return nil
}
