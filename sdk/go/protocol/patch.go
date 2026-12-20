package protocol

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
)

// A zero PatchValue leaves the field untouched. A present null clears it.
// A pointer alone would collapse these intents before replay comparison.
type PatchValue[T any] struct {
	value   *T
	present bool
}

func Set[T any](value T) PatchValue[T]     { return PatchValue[T]{value: &value, present: true} }
func Clear[T any]() PatchValue[T]          { return PatchValue[T]{present: true} }
func (PatchValue[T]) JSONSchemaModel() any { return new(T) }
func (v PatchValue[T]) IsZero() bool       { return !v.present }
func (v PatchValue[T]) Get() (*T, bool)    { return v.value, v.present }
func (v PatchValue[T]) MarshalJSONTo(enc *jsontext.Encoder) error {
	return json.MarshalEncode(enc, v.value)
}
func (v *PatchValue[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var value *T
	if err := json.UnmarshalDecode(dec, &value); err != nil {
		return err
	}
	v.value, v.present = value, true
	return nil
}

type wirePatch interface{ patchValue() any }

func (v PatchValue[T]) patchValue() any { return v.value }
