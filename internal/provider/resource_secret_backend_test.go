package provider

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

func TestCheckSecretBackendShape(t *testing.T) {
	cases := map[string]struct {
		shape   secretBackendShape
		wantErr bool
	}{
		"vault token":              {secretBackendShape{Type: "vault", AuthBlock: "token_auth"}, false},
		"openbao approle":          {secretBackendShape{Type: "openbao", AuthBlock: "approle_auth", Namespace: "ns", TLSSkipVerify: true}, false},
		"vault kubernetes":         {secretBackendShape{Type: "vault", AuthBlock: "kubernetes_auth"}, false},
		"no auth":                  {secretBackendShape{Type: "vault"}, true},
		"vault with azure auth":    {secretBackendShape{Type: "vault", AuthBlock: "azure_auth", AzureMode: "DeveloperTools"}, true},
		"azure with token auth":    {secretBackendShape{Type: "azurekeyvault", AuthBlock: "token_auth"}, true},
		"azure with namespace":     {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "DeveloperTools", Namespace: "ns"}, true},
		"azure with tls skip":      {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "DeveloperTools", TLSSkipVerify: true}, true},
		"azure managed identity":   {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "ManagedIdentity", AzureClientID: "c"}, false},
		"managed identity secret":  {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "ManagedIdentity", AzureSecret: "s"}, true},
		"managed identity tenant":  {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "ManagedIdentity", AzureTenant: "t"}, true},
		"workload identity":        {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "WorkloadIdentity"}, false},
		"workload identity fields": {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "WorkloadIdentity", AzureClientID: "c"}, true},
		"developer tools":          {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "DeveloperTools"}, false},
		"service principal":        {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "ServicePrincipal", AzureTenant: "t", AzureClientID: "c", AzureSecret: "s"}, false},
		"service principal update": {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "ServicePrincipal", AzureTenant: "t", AzureClientID: "c"}, false},
		"service principal no ids": {secretBackendShape{Type: "azurekeyvault", AuthBlock: "azure_auth", AzureMode: "ServicePrincipal", AzureSecret: "s"}, true},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := checkSecretBackendShape(tc.shape)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestSecretBackendConfigValidation(t *testing.T) {
	cases := map[string]struct {
		config  map[string]any
		wantErr bool
	}{
		"two auth blocks": {map[string]any{
			"name": "b", "type": "vault", "address": "https://v",
			"token_auth":   []any{map[string]any{"token": "t"}},
			"approle_auth": []any{map[string]any{"role_id": "r"}},
		}, true},
		"bad type": {map[string]any{
			"name": "b", "type": "consul", "address": "https://v",
			"token_auth": []any{map[string]any{"token": "t"}},
		}, true},
		"bad name": {map[string]any{
			"name": "has space", "type": "vault", "address": "https://v",
			"token_auth": []any{map[string]any{"token": "t"}},
		}, true},
		"path with newline": {map[string]any{
			"name": "b", "type": "vault", "address": "https://v",
			"allowed_paths": []any{"a\nb"},
			"token_auth":    []any{map[string]any{"token": "t"}},
		}, true},
		"empty tag key": {map[string]any{
			"name": "b", "type": "vault", "address": "https://v",
			"allowed_tags": []any{"=x"},
			"token_auth":   []any{map[string]any{"token": "t"}},
		}, true},
		"padded tag key": {map[string]any{
			"name": "b", "type": "vault", "address": "https://v",
			"allowed_tags": []any{" team=x"},
			"token_auth":   []any{map[string]any{"token": "t"}},
		}, true},
		"tags": {map[string]any{
			"name": "b", "type": "vault", "address": "https://v",
			"allowed_tags": []any{"team=x", "shared", "k="},
			"token_auth":   []any{map[string]any{"token": "t"}},
		}, false},
		"valid": {map[string]any{
			"name": "b", "type": "vault", "address": "https://v",
			"allowed_paths": []any{"kv/app"},
			"token_auth":    []any{map[string]any{"token": "t"}},
		}, false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			diags := resourceSecretBackend().Validate(terraform.NewResourceConfigRaw(tc.config))
			if diags.HasError() != tc.wantErr {
				t.Fatalf("wantErr=%v, got %v", tc.wantErr, diags)
			}
		})
	}
}

func TestBuildSecretBackendRequestWireForm(t *testing.T) {
	cases := map[string]struct {
		raw  map[string]any
		want string
	}{
		"token": {
			map[string]any{"name": "v", "type": "vault", "address": "https://v", "namespace": "ns", "tls_skip_verify": true,
				"allowed_paths": []any{"kv/a", "ssh/sign/r"}, "allowed_tags": []any{"team=a", "shared"},
				"token_auth": []any{map[string]any{"token": "tok"}}},
			`{"name":"v","backend_type":"vault","address":"https://v","namespace":"ns","auth":{"method":"Token","token":"tok"},"tls_skip_verify":true,"allowed_paths":["kv/a","ssh/sign/r"],"allowed_tags":["team=a","shared"]}`,
		},
		"approle without mount, blank secret": {
			map[string]any{"name": "v", "type": "openbao", "address": "https://v",
				"approle_auth": []any{map[string]any{"role_id": "r"}}},
			`{"name":"v","backend_type":"openbao","address":"https://v","auth":{"method":"AppRole","role_id":"r","secret_id":""},"tls_skip_verify":false,"allowed_paths":[],"allowed_tags":[]}`,
		},
		"kubernetes with mount": {
			map[string]any{"name": "v", "type": "vault", "address": "https://v",
				"kubernetes_auth": []any{map[string]any{"role": "r", "mount": "k8s"}}},
			`{"name":"v","backend_type":"vault","address":"https://v","auth":{"method":"Kubernetes","role":"r","mount":"k8s"},"tls_skip_verify":false,"allowed_paths":[],"allowed_tags":[]}`,
		},
		"azure service principal": {
			map[string]any{"name": "kv", "type": "azurekeyvault", "address": "https://kv.vault.azure.net",
				"azure_auth": []any{map[string]any{"mode": "ServicePrincipal", "tenant_id": "t", "client_id": "c", "client_secret": "s"}}},
			`{"name":"kv","backend_type":"azurekeyvault","address":"https://kv.vault.azure.net","auth":{"method":"Azure","credentials":{"client_id":"c","client_secret":"s","mode":"ServicePrincipal","tenant_id":"t"}},"tls_skip_verify":false,"allowed_paths":[],"allowed_tags":[]}`,
		},
		"azure managed identity": {
			map[string]any{"name": "kv", "type": "azurekeyvault", "address": "https://kv.vault.azure.net",
				"azure_auth": []any{map[string]any{"mode": "ManagedIdentity"}}},
			`{"name":"kv","backend_type":"azurekeyvault","address":"https://kv.vault.azure.net","auth":{"method":"Azure","credentials":{"mode":"ManagedIdentity"}},"tls_skip_verify":false,"allowed_paths":[],"allowed_tags":[]}`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, resourceSecretBackend().Schema, tc.raw)
			got, err := json.Marshal(buildSecretBackendRequest(d))
			if err != nil {
				t.Fatal(err)
			}
			var gotAny, wantAny any
			if err := json.Unmarshal(got, &gotAny); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.want), &wantAny); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotAny, wantAny) {
				t.Fatalf("\nwant %s\n got %s", tc.want, got)
			}
		})
	}
}

func TestSetSecretBackendKeepsStateSecrets(t *testing.T) {
	// Warpgate returns every login secret blank, so state has to keep its own.
	d := schema.TestResourceDataRaw(t, resourceSecretBackend().Schema, map[string]any{
		"name": "v", "type": "vault", "address": "https://v",
		"approle_auth": []any{map[string]any{"role_id": "r", "secret_id": "sid"}},
	})

	err := setSecretBackend(d, &client.SecretBackend{
		Name: "v", BackendType: "vault", Address: "https://v", AllowedPaths: []string{},
		Auth: client.SecretBackendAuth{Method: "AppRole", RoleID: "r", SecretID: ""},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := d.Get("approle_auth.0.secret_id"); got != "sid" {
		t.Fatalf("expected the secret_id from state, got %q", got)
	}
	if blockSet(d, "token_auth") || blockSet(d, "azure_auth") {
		t.Fatal("expected only approle_auth to be set")
	}
}

func TestSetSecretBackendFollowsServerAuth(t *testing.T) {
	// An import has no state secrets; a sign-in changed out of band replaces the block.
	d := schema.TestResourceDataRaw(t, resourceSecretBackend().Schema, map[string]any{
		"name": "v", "type": "vault", "address": "https://v",
		"token_auth": []any{map[string]any{"token": "tok"}},
	})

	err := setSecretBackend(d, &client.SecretBackend{
		Name: "kv", BackendType: "azurekeyvault", Address: "https://kv.vault.azure.net", AllowedPaths: []string{"a"}, AllowedTags: []string{"team=a"},
		Auth: client.SecretBackendAuth{Method: "Azure", Credentials: &client.AzureCredentials{
			Mode: "ServicePrincipal", TenantID: "t", ClientID: "c",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if blockSet(d, "token_auth") {
		t.Fatal("expected token_auth to be cleared")
	}
	want := map[string]any{"mode": "ServicePrincipal", "tenant_id": "t", "client_id": "c", "client_secret": ""}
	if got := d.Get("azure_auth.0"); !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	if got := d.Get("allowed_paths").([]any); len(got) != 1 || got[0] != "a" {
		t.Fatalf("unexpected allowed_paths %v", got)
	}
	if got := d.Get("allowed_tags").([]any); len(got) != 1 || got[0] != "team=a" {
		t.Fatalf("unexpected allowed_tags %v", got)
	}
}

func TestSetSecretBackendRejectsUnknownMethod(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceSecretBackend().Schema, map[string]any{})
	if err := setSecretBackend(d, &client.SecretBackend{Auth: client.SecretBackendAuth{Method: "Ldap"}}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestSSHCertificateAuthWithoutMountOmitsIt(t *testing.T) {
	// The server defaults an omitted mount to "ssh" and ignores it for a Key Vault backend.
	opts, err := buildSSHTargetOptions(map[string]any{
		"host": "h", "port": 22, "username": "u", "allow_insecure_algos": false,
		"certificate_auth": []any{map[string]any{"backend": "kv", "role": "key-name"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(opts.Auth)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"kind":"Certificate","backend":"kv","role":"key-name"}`; string(body) != want {
		t.Fatalf("want %s, got %s", want, body)
	}
}
