package provider

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

// The attribute table must name every permission the API has, under the API's
// own spelling, or a permission would silently never reach Warpgate.
func TestAdminRolePermissionAttributesCoverAPI(t *testing.T) {
	apiFields := map[string]bool{}
	permissionsType := reflect.TypeOf(client.AdminRolePermissions{})
	for i := 0; i < permissionsType.NumField(); i++ {
		apiFields[permissionsType.Field(i).Tag.Get("json")] = true
	}

	seen := map[string]bool{}
	var probe client.AdminRolePermissions
	for _, attribute := range adminRolePermissionAttributes {
		if seen[attribute.key] {
			t.Errorf("attribute %q is listed twice", attribute.key)
		}
		seen[attribute.key] = true

		if !apiFields[attribute.key] {
			t.Errorf("attribute %q has no field in client.AdminRolePermissions", attribute.key)
		}

		// Each accessor must point at a distinct field
		*attribute.field(&probe) = true
	}

	for field := range apiFields {
		if !seen[field] {
			t.Errorf("API permission %q is missing from adminRolePermissionAttributes", field)
		}
	}

	all := reflect.ValueOf(probe)
	for i := 0; i < all.NumField(); i++ {
		if !all.Field(i).Bool() {
			t.Errorf("no attribute writes client.AdminRolePermissions.%s", permissionsType.Field(i).Name)
		}
	}
}

func TestAdminRoleGitopsManageSentOnlyWhenConfigured(t *testing.T) {
	unset := resourceDataWithConfig(t, resourceAdminRole(), nil, map[string]any{"name": "ops"})
	if got := adminRoleOptionalPermissionsFromResourceData(unset).GitopsManage; got != nil {
		t.Fatalf("expected gitops_manage to be left out, got %v", *got)
	}

	// Warpgate 0.32 grants it to roles with config_edit, so an explicit false must be sent
	denied := resourceDataWithConfig(t, resourceAdminRole(), nil, map[string]any{"name": "ops", "gitops_manage": false})
	if got := adminRoleOptionalPermissionsFromResourceData(denied).GitopsManage; got == nil || *got {
		t.Fatalf("expected gitops_manage=false to be sent, got %v", got)
	}

	d := schema.TestResourceDataRaw(t, resourceAdminRole().Schema, map[string]any{})
	if err := setAdminRoleData(d, &client.AdminRole{Name: "old"}); err != nil {
		t.Fatal(err)
	}
	if d.Get("gitops_manage").(bool) {
		t.Fatal("expected gitops_manage=false when Warpgate predates it")
	}
}
