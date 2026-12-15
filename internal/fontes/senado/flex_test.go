package senado

import (
	"encoding/json"
	"testing"
)

func TestFlexListUnmarshal(t *testing.T) {
	type item struct {
		ID string `json:"id"`
	}
	type wrapper struct {
		Items FlexList[item] `json:"items"`
	}

	tests := []struct {
		name    string
		payload string
		want    []string
	}{
		{
			name:    "single object",
			payload: `{"items":{"id":"1"}}`,
			want:    []string{"1"},
		},
		{
			name:    "array",
			payload: `{"items":[{"id":"1"},{"id":"2"}]}`,
			want:    []string{"1", "2"},
		},
		{
			name:    "null",
			payload: `{"items":null}`,
			want:    nil,
		},
		{
			name:    "empty string",
			payload: `{"items":""}`,
			want:    nil,
		},
		{
			name:    "empty array",
			payload: `{"items":[]}`,
			want:    []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var w wrapper
			if err := json.Unmarshal([]byte(tc.payload), &w); err != nil {
				t.Fatalf("Unmarshal(%s) failed: %v", tc.payload, err)
			}
			if len(w.Items) != len(tc.want) {
				t.Fatalf("len = %d, want %d", len(w.Items), len(tc.want))
			}
			for i, id := range tc.want {
				if w.Items[i].ID != id {
					t.Errorf("Items[%d].ID = %q, want %q", i, w.Items[i].ID, id)
				}
			}
		})
	}
}
