package senado

import (
	"bytes"
	"encoding/json"
)

// FlexList normalizes JSON mirrored from XML trees where a single item is
// encoded as an object (or scalar), multiple items as an array, and absent or
// empty elements as null or "".
type FlexList[T any] []T

// UnmarshalJSON implements json.Unmarshaler for FlexList.
func (f *FlexList[T]) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte(`""`)) {
		*f = nil
		return nil
	}

	if trimmed[0] == '[' {
		var items []T
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return err
		}
		*f = items
		return nil
	}

	var single T
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return err
	}
	*f = FlexList[T]{single}
	return nil
}
