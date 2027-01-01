package main

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"math/big"
	"strconv"
	"strings"
)

// JavaScript numbers are float64. A JSON number whose decimal value a float64
// cannot reproduce reaches the script as its decimal text, so a long ID or an
// exact amount is never silently rounded.
func scriptValue(value jsontext.Value) (string, error) {
	decoder := jsontext.NewDecoder(bytes.NewBuffer(value))
	var encoded strings.Builder
	encoded.Grow(len(value))
	start := 0
	for {
		token, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			encoded.Write(value[start:])
			return encoded.String(), nil
		}
		if err != nil {
			return "", err
		}
		if token.Kind() != jsontext.KindNumber {
			continue
		}
		number := token.String()
		if float64Exact(number) {
			continue
		}
		// Number tokens retain their exact spelling and need no JSON escaping.
		end := int(decoder.InputOffset())
		encoded.Write(value[start : end-len(number)])
		encoded.WriteByte('"')
		encoded.WriteString(number)
		encoded.WriteByte('"')
		start = end
	}
}

// Compare decimal values after float64's shortest round trip, the text a
// script prints, so 0.1 stays a number.
func float64Exact(number string) bool {
	native, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return false
	}
	roundTrip := strconv.FormatFloat(native, 'f', -1, 64)
	exponent := strings.IndexAny(number, "eE")
	if exponent < 0 {
		if strings.Contains(number, ".") {
			number = strings.TrimSuffix(strings.TrimRight(number, "0"), ".")
		}
		return number == roundTrip
	}
	if native == 0 {
		// An underflow must be detected before expanding an arbitrary exponent.
		return strings.Trim(number[:exponent], "-0.") == ""
	}
	before, ok := new(big.Rat).SetString(number)
	if !ok {
		return false
	}
	after, ok := new(big.Rat).SetString(roundTrip)
	return ok && before.Cmp(after) == 0
}
