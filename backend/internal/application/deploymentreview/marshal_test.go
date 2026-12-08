package deploymentreview

import (
	"encoding/json"
	"testing"
)

func TestZeroReviewMarshalsEmptyLists(t *testing.T) {
	raw, err := json.Marshal(struct {
		Review Review `json:"review"`
	}{})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"review":{"version":0,"planHash":"","nodes":[],"edges":[],"batches":[],"artifacts":[]}}`
	if string(raw) != want {
		t.Fatalf("got %s, want %s", raw, want)
	}
}
