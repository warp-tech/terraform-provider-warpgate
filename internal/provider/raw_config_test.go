package provider

import (
	"context"
	"encoding/json"
	"testing"

	ctyjson "github.com/hashicorp/go-cty/cty/json"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// resourceDataWithConfig builds the ResourceData of a plan from prior state
// attributes to raw, with the raw configuration that TestResourceDataRaw lacks.
func resourceDataWithConfig(t *testing.T, r *schema.Resource, state map[string]string, raw map[string]any) *schema.ResourceData {
	t.Helper()

	body, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	config, err := ctyjson.Unmarshal(body, r.CoreConfigSchema().ImpliedType())
	if err != nil {
		t.Fatal(err)
	}

	var prior *terraform.InstanceState
	if state != nil {
		prior = &terraform.InstanceState{ID: "id", Attributes: state, RawConfig: config}
	}

	sm := schema.InternalMap(r.Schema)
	diff, err := sm.Diff(context.Background(), prior, terraform.NewResourceConfigRaw(raw), nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if diff != nil {
		diff.RawConfig = config
	}

	d, err := sm.Data(prior, diff)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
