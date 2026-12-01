package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

const MaxLearningBytes = 65536
const MaxLearningResponseBytes = 1 << 20

// DecodeLearningRequest checks the wire representation before any normalization.
// Represent required nullable fields with pointers and retain their null in JSON.
// This lets us distinguish an explicit null from an absent field, even in nested objects.
func DecodeLearningRequest(body io.Reader, dst any) error {
	return DecodeLearningEnvelope(body, dst, MaxLearningBytes)
}

// DecodeLearningEnvelope also supports a bounded wrapper around saved native requests.
// Callers decode each saved request with the ordinary native wire limit.
func DecodeLearningEnvelope(body io.Reader, dst any, maxBytes int) error {
	data, err := io.ReadAll(io.LimitReader(body, int64(maxBytes)+1))
	if err != nil || len(data) > maxBytes || !utf8.Valid(data) || !validLearningEscapes(data) {
		return NewError("INVALID_REQUEST", fmt.Sprintf("Expected at most %d bytes of UTF-8 JSON.", maxBytes))
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	input, err := readLearningValue(dec)
	if err != nil {
		return NewError("INVALID_REQUEST", "Expected valid JSON with unique field names.")
	}
	if _, object := input.(map[string]any); !object {
		return NewError("INVALID_REQUEST", "Expected one JSON object.")
	}
	if _, err := dec.Token(); err != io.EOF {
		return NewError("INVALID_REQUEST", "Unexpected content after the request object.")
	}

	typed := json.NewDecoder(bytes.NewReader(data))
	typed.UseNumber()
	typed.DisallowUnknownFields()
	if err := typed.Decode(dst); err != nil {
		return NewError("INVALID_REQUEST", "Unknown field or invalid value in the learning request.")
	}
	// encoding/json normally accepts case-insensitive field aliases, missing required
	// fields and null for a non-nullable scalar. Match the exact typed wire shape.
	encoded, err := json.Marshal(dst)
	if err != nil {
		return err
	}
	if len(encoded) > maxBytes {
		return NewError("INVALID_REQUEST", fmt.Sprintf("Canonical learning JSON exceeds %d bytes.", maxBytes))
	}
	typed = json.NewDecoder(bytes.NewReader(encoded))
	typed.UseNumber()
	var shape any
	if err := typed.Decode(&shape); err != nil {
		return err
	}
	// A revision reconciliation can explicitly decline global references.
	// Its canonical receipt omits that optional flag when false.
	if _, ok := dst.(*KnowledgeReconcileRequest); ok && input.(map[string]any)["include_global"] == false {
		shape.(map[string]any)["include_global"] = false
	}
	if !reflect.DeepEqual(input, shape) {
		return NewError("INVALID_REQUEST", "Use the exact fields and types required by the learning operation.")
	}
	return nil
}

// encoding/json replaces unpaired UTF-16 surrogates with U+FFFD. Do not let
// distinct wire identities collapse to the same stored string and receipt.
func validLearningEscapes(data []byte) bool {
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		i++
		if i >= len(data) || data[i] != 'u' {
			continue
		}
		if i+4 >= len(data) {
			return false
		}
		first, err := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if !utf16.IsSurrogate(rune(first)) {
			continue
		}
		if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
			return false
		}
		second, err := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
		if err != nil || utf16.DecodeRune(rune(first), rune(second)) == utf8.RuneError {
			return false
		}
		i += 6
	}
	return true
}

func readLearningValue(dec *json.Decoder) (any, error) {
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		obj := make(map[string]any)
		for dec.More() {
			name, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, ok := name.(string)
			if _, exists := obj[key]; !ok || exists {
				return nil, fmt.Errorf("invalid or repeated object key")
			}
			obj[key], err = readLearningValue(dec)
			if err != nil {
				return nil, err
			}
		}
		_, err = dec.Token()
		return obj, err
	case json.Delim('['):
		items := []any{}
		for dec.More() {
			item, err := readLearningValue(dec)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		_, err = dec.Token()
		return items, err
	default:
		return token, nil
	}
}

// CanonicalLearningJSON takes a validated, operation-normalized value. Map keys
// are recursively sorted, array order and 64-bit integers are preserved.
func CanonicalLearningJSON(value any) (json.RawMessage, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxLearningBytes {
		return nil, NewError("INVALID_REQUEST", "Canonical learning JSON exceeds 65536 bytes.")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
