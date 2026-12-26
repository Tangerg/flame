package sqlite

import (
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"math"
)

// Vector keeps an embedding in a BLOB column. A JSON array takes three times the
// space and far longer to read, and a search reads every vector.
type Vector []float32

const vectorNumberBytes = 4

func (v Vector) Value() (driver.Value, error) {
	encoded := make([]byte, 0, vectorNumberBytes*len(v))
	for _, number := range v {
		encoded = binary.LittleEndian.AppendUint32(encoded, math.Float32bits(number))
	}
	return encoded, nil
}

func (v *Vector) Scan(source any) error {
	encoded, ok := source.([]byte)
	if !ok || len(encoded)%vectorNumberBytes != 0 {
		return errors.New("managed plugin: the column holds no vector")
	}
	numbers := make(Vector, len(encoded)/vectorNumberBytes)
	for index := range numbers {
		numbers[index] = math.Float32frombits(binary.LittleEndian.Uint32(encoded[index*vectorNumberBytes:]))
	}
	*v = numbers
	return nil
}
