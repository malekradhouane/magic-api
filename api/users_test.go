package api

import (
	"encoding/json"
	"testing"
)

func TestAdminPatchPreservesExplicitFalse(t *testing.T) {
	var req UpdateUserRequest
	if err := json.Unmarshal([]byte(`{"is_active":false}`), &req); err != nil {
		t.Fatal(err)
	}
	fields := req.Fields()
	if len(fields) != 1 || fields["is_active"] != false {
		t.Fatalf("unexpected patch: %#v", fields)
	}
}
