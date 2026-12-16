package provider

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestExpandTagsIsNeverNil(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceRole().Schema, map[string]any{"name": "r"})

	tags := expandTags(d)
	if tags == nil || len(tags) != 0 {
		t.Fatalf("expected an empty non-nil map, got %#v", tags)
	}

	body, err := json.Marshal(tags)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "{}" {
		t.Fatalf("expected {}, got %s", body)
	}
}

func TestExpandTagsKeepsBareTags(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceRole().Schema, map[string]any{
		"name": "r",
		"tags": map[string]any{"env": "prod", "bare": ""},
	})

	tags := expandTags(d)
	if len(tags) != 2 || tags["env"] != "prod" {
		t.Fatalf("unexpected tags: %#v", tags)
	}
	if v, ok := tags["bare"]; !ok || v != "" {
		t.Fatalf("expected the bare tag to be kept with an empty value, got %#v", tags)
	}
}

func TestEveryTaggedResourceBuildsTheFullMap(t *testing.T) {
	for name, res := range map[string]*schema.Resource{
		"target": resourceTarget(),
		"user":   resourceUser(),
		"role":   resourceRole(),
	} {
		s, ok := res.Schema[tagsKey]
		if !ok || s.Type != schema.TypeMap || !s.Optional || s.Computed {
			t.Errorf("%s: expected an optional, non-computed tags map, got %+v", name, s)
		}
	}
}
