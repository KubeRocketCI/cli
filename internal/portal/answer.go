package portal

import (
	"encoding/json"
	"slices"
)

// decodeAnswer: fields must be the answer type without its UnmarshalJSON, else
// the call recurses.
func decodeAnswer(b []byte, fields any, raw *json.RawMessage) error {
	if err := json.Unmarshal(b, fields); err != nil {
		return err
	}

	*raw = slices.Clone(b)

	return nil
}

// encodeAnswer returns the API answer as decoded, field order and unknown
// fields kept; a change of a decoded field does not reach it.
func encodeAnswer(raw json.RawMessage, fields any) ([]byte, error) {
	if raw != nil {
		return raw, nil
	}

	return json.Marshal(fields)
}
