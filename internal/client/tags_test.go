package client

import (
	"encoding/json"
	"testing"
)

func TestWriteRequestsSendEmptyTagsAsObject(t *testing.T) {
	requests := map[string]any{
		"target":      TargetDataRequest{Tags: map[string]string{}},
		"user":        UserUpdateRequest{Tags: map[string]string{}},
		"user create": UserCreateRequest{Tags: map[string]string{}},
		"role":        RoleCreateRequest{Tags: map[string]string{}},
	}

	for name, req := range requests {
		body, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal(body, &decoded); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := string(decoded["tags"]); got != "{}" {
			t.Errorf("%s: expected tags to be sent as {}, got %q", name, got)
		}
	}
}

func TestReadObjectsDecodeTags(t *testing.T) {
	var role Role
	if err := json.Unmarshal([]byte(`{"id":"1","name":"r","tags":{"env":"prod","bare":""}}`), &role); err != nil {
		t.Fatal(err)
	}
	if v, ok := role.Tags["bare"]; !ok || v != "" || role.Tags["env"] != "prod" {
		t.Fatalf("unexpected tags: %#v", role.Tags)
	}
}
