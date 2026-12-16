package provider

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

func stringPtr(v string) *string { return &v }

func boolPtr(v bool) *bool { return &v }

func TestOpenTargetsInNewTabValidation(t *testing.T) {
	for _, mode := range []string{"DefaultOn", "DefaultOff", "ForcedOn", "ForcedOff"} {
		diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
			"allow_own_credential_management": true,
			"open_targets_in_new_tab":         mode,
		}))
		if diags.HasError() {
			t.Fatalf("expected %q to validate, got %+v", mode, diags)
		}
	}

	diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
		"allow_own_credential_management": true,
		"open_targets_in_new_tab":         "Always",
	}))
	if !diags.HasError() {
		t.Fatal("expected an error for an invalid open_targets_in_new_tab value")
	}
}

func TestExpandRecordingsStorageDisk(t *testing.T) {
	cfg := buildRecordingsStorage(map[string]any{
		"disk": []any{
			map[string]any{"path": "/var/lib/warpgate/recordings"},
		},
	})
	if cfg == nil {
		t.Fatal("buildRecordingsStorage returned nil")
	}

	if cfg.Kind != "Disk" {
		t.Fatalf("expected kind Disk, got %q", cfg.Kind)
	}

	if cfg.Path == nil || *cfg.Path != "/var/lib/warpgate/recordings" {
		t.Fatalf("expected the configured path, got %v", cfg.Path)
	}

	// Sending an S3 field alongside Disk is rejected by the API.
	if cfg.Bucket != nil || cfg.Region != nil || cfg.PathStyle != nil || cfg.Prefix != nil || cfg.Credentials != nil {
		t.Fatalf("expected no S3 fields on a Disk config, got %+v", cfg)
	}
}

func TestExpandRecordingsStorageS3StaticCredentials(t *testing.T) {
	cfg := buildRecordingsStorage(map[string]any{
		"s3": []any{
			map[string]any{
				"bucket":     "recordings",
				"region":     "us-east-1",
				"endpoint":   "http://minio:9000",
				"path_style": true,
				"prefix":     "",
				"static_credentials": []any{
					map[string]any{
						"access_key_id":     "AKIA",
						"secret_access_key": "shhh",
					},
				},
			},
		},
	})
	if cfg == nil {
		t.Fatal("buildRecordingsStorage returned nil")
	}

	if cfg.Kind != "S3" {
		t.Fatalf("expected kind S3, got %q", cfg.Kind)
	}

	if cfg.Path != nil {
		t.Fatalf("expected no Disk path on an S3 config, got %v", cfg.Path)
	}

	// path_style and prefix are required by the API and legitimately false and
	// "", so they must be sent rather than dropped as empty values.
	if cfg.PathStyle == nil || !*cfg.PathStyle {
		t.Fatalf("expected path_style true, got %v", cfg.PathStyle)
	}

	if cfg.Prefix == nil || *cfg.Prefix != "" {
		t.Fatalf("expected an empty prefix to be sent, got %v", cfg.Prefix)
	}

	if cfg.Credentials == nil || cfg.Credentials.Mode != "Static" {
		t.Fatalf("expected Static credentials, got %+v", cfg.Credentials)
	}

	if cfg.Credentials.SecretAccessKey == nil || *cfg.Credentials.SecretAccessKey != "shhh" {
		t.Fatalf("expected the configured secret, got %v", cfg.Credentials.SecretAccessKey)
	}
}

func TestExpandRecordingsStorageS3OmitsUnsetSecret(t *testing.T) {
	cfg := buildRecordingsStorage(map[string]any{
		"s3": []any{
			map[string]any{
				"bucket": "recordings",
				"region": "us-east-1",
				"static_credentials": []any{
					map[string]any{"access_key_id": "AKIA"},
				},
			},
		},
	})
	if cfg == nil || cfg.Credentials == nil {
		t.Fatal("expected S3 credentials")
	}

	// Omitting the secret is how the caller says "keep the stored one".
	if cfg.Credentials.SecretAccessKey != nil {
		t.Fatalf("expected no secret to be sent, got %q", *cfg.Credentials.SecretAccessKey)
	}
}

func TestExpandRecordingsStorageS3AutoCredentials(t *testing.T) {
	cfg := buildRecordingsStorage(map[string]any{
		"s3": []any{
			map[string]any{
				"bucket":           "recordings",
				"region":           "us-east-1",
				"auto_credentials": []any{map[string]any{}},
			},
		},
	})
	if cfg == nil || cfg.Credentials == nil {
		t.Fatal("expected S3 credentials")
	}

	if cfg.Credentials.Mode != "Auto" {
		t.Fatalf("expected Auto credentials, got %q", cfg.Credentials.Mode)
	}

	if cfg.Credentials.AccessKeyID != nil {
		t.Fatalf("expected no access key id, got %q", *cfg.Credentials.AccessKeyID)
	}
}

func TestExpandRecordingsStorageUnsetIsNil(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceParameters().Schema, map[string]any{})

	// A parameters resource that does not manage storage must not send the
	// field at all: the update is partial, so an empty value would overwrite.
	if cfg := expandRecordingsStorage(d); cfg != nil {
		t.Fatalf("expected nil for unconfigured storage, got %+v", cfg)
	}
}

func TestFlattenRecordingsStorageDisk(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceParameters().Schema, map[string]any{})

	got := flattenRecordingsStorage(d, client.RecordingsStorageConfig{
		Kind: "Disk",
		Path: stringPtr("/var/lib/warpgate/recordings"),
	})

	storage := got[0].(map[string]any)

	disk, ok := storage["disk"].([]any)
	if !ok || len(disk) != 1 {
		t.Fatalf("expected one disk block, got %+v", storage)
	}

	if path := disk[0].(map[string]any)["path"]; path != "/var/lib/warpgate/recordings" {
		t.Fatalf("expected the API path, got %v", path)
	}

	if _, ok := storage["s3"]; ok {
		t.Fatalf("expected no s3 block on a Disk config, got %+v", storage)
	}
}

func TestFlattenRecordingsStorageS3KeepsConfiguredSecret(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceParameters().Schema, map[string]any{
		"recordings_storage": []any{
			map[string]any{
				"s3": []any{
					map[string]any{
						"bucket": "recordings",
						"region": "us-east-1",
						"static_credentials": []any{
							map[string]any{
								"access_key_id":     "AKIA",
								"secret_access_key": "shhh",
							},
						},
					},
				},
			},
		},
	})

	// The API redacts the secret, so a read that echoed the response would wipe
	// it from state and show a spurious diff on every plan.
	got := flattenRecordingsStorage(d, client.RecordingsStorageConfig{
		Kind:      "S3",
		Bucket:    stringPtr("recordings"),
		Region:    stringPtr("us-east-1"),
		PathStyle: boolPtr(false),
		Prefix:    stringPtr(""),
		Credentials: &client.RecordingsStorageCredentials{
			Mode:        "Static",
			AccessKeyID: stringPtr("AKIA"),
		},
	})

	s3 := got[0].(map[string]any)["s3"].([]any)[0].(map[string]any)
	static := s3["static_credentials"].([]any)[0].(map[string]any)

	if static["secret_access_key"] != "shhh" {
		t.Fatalf("expected the configured secret to survive a read, got %v", static["secret_access_key"])
	}
}

func TestFlattenRecordingsStorageUnknownKind(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceParameters().Schema, map[string]any{})

	if got := flattenRecordingsStorage(d, client.RecordingsStorageConfig{Kind: "Tape"}); got != nil {
		t.Fatalf("expected nil for an unknown kind, got %+v", got)
	}
}

func validateParameters(t *testing.T, storage []any) diag.Diagnostics {
	t.Helper()

	raw := map[string]any{"allow_own_credential_management": true}
	if storage != nil {
		raw["recordings_storage"] = storage
	}

	return resourceParameters().Validate(terraform.NewResourceConfigRaw(raw))
}

func TestValidateRecordingsStorageRequiresExactlyOneKind(t *testing.T) {
	// Neither disk nor s3: caught at validate rather than as an opaque
	// apply-time API error.
	if diags := validateParameters(t, []any{map[string]any{}}); !diags.HasError() {
		t.Fatal("expected an error for a recordings_storage block with no storage kind")
	}

	if diags := validateParameters(t, []any{
		map[string]any{
			"disk": []any{map[string]any{"path": "/rec"}},
			"s3": []any{map[string]any{
				"bucket":           "b",
				"region":           "r",
				"auto_credentials": []any{map[string]any{}},
			}},
		},
	}); !diags.HasError() {
		t.Fatal("expected an error for both disk and s3")
	}

	if diags := validateParameters(t, []any{
		map[string]any{"disk": []any{map[string]any{"path": "/rec"}}},
	}); diags.HasError() {
		t.Fatalf("expected a disk-only config to validate, got %+v", diags)
	}
}

func TestValidateS3RequiresExactlyOneCredentialsMode(t *testing.T) {
	s3 := func(creds map[string]any) []any {
		block := map[string]any{"bucket": "b", "region": "r"}
		for k, v := range creds {
			block[k] = v
		}

		return []any{map[string]any{"s3": []any{block}}}
	}

	// The API requires the credentials field, so an s3 block without one
	// would be rejected at apply time with a bare HTTP 400.
	if diags := validateParameters(t, s3(nil)); !diags.HasError() {
		t.Fatal("expected an error for an s3 block with no credentials")
	}

	if diags := validateParameters(t, s3(map[string]any{
		"auto_credentials": []any{map[string]any{}},
		"static_credentials": []any{
			map[string]any{"access_key_id": "AKIA"},
		},
	})); !diags.HasError() {
		t.Fatal("expected an error for both credential modes")
	}

	if diags := validateParameters(t, s3(map[string]any{
		"auto_credentials": []any{map[string]any{}},
	})); diags.HasError() {
		t.Fatalf("expected an auto_credentials config to validate, got %+v", diags)
	}
}

func TestValidateAbsentRecordingsStorage(t *testing.T) {
	if diags := validateParameters(t, nil); diags.HasError() {
		t.Fatalf("expected a config without recordings_storage to validate, got %+v", diags)
	}
}

func TestMfaEnforcementValidation(t *testing.T) {
	for _, mode := range []string{"Off", "Enroll", "Require"} {
		diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
			"allow_own_credential_management": true,
			"mfa_enforcement":                 mode,
		}))
		if diags.HasError() {
			t.Fatalf("expected %q to validate, got %+v", mode, diags)
		}
	}

	diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
		"allow_own_credential_management": true,
		"mfa_enforcement":                 "Always",
	}))
	if !diags.HasError() {
		t.Fatal("expected an error for an invalid mfa_enforcement value")
	}
}

func TestExpandDefaultCredentialPolicyUnsetIsNil(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceParameters().Schema, map[string]any{})

	// A partial update must not clear the policy Warpgate already has.
	if policy := expandDefaultCredentialPolicy(d); policy != nil {
		t.Fatalf("expected nil for an unconfigured policy, got %+v", policy)
	}
}

// One list per protocol Warpgate knows: a protocol missing from the mapping
// would silently vanish on the way to or from the API.
func TestCredentialPolicyRoundTripCoversEveryProtocol(t *testing.T) {
	raw := map[string]any{}
	for _, protocol := range credentialPolicyProtocols {
		raw[protocol] = []any{"Password", "Totp"}
	}

	policy := expandCredentialPolicy([]any{raw})
	for protocol, list := range credentialPolicyLists(policy) {
		if len(*list) != 2 {
			t.Fatalf("expected %s to carry two kinds, got %v", protocol, *list)
		}
	}

	back := flattenCredentialPolicy(policy)[0].(map[string]any)
	for _, protocol := range credentialPolicyProtocols {
		if got := back[protocol].([]any); len(got) != 2 || got[0] != "Password" {
			t.Fatalf("expected %s to round-trip, got %v", protocol, got)
		}
	}

	if err := validateCredentialPolicy("default_credential_policy", []any{map[string]any{"telnet": []any{"Password"}}}); err == nil {
		t.Fatal("expected an unknown protocol key to be rejected")
	}
}

// The block is Optional+Computed, so before Warpgate has reported a policy back
// the plan carries a one-element list with nothing in it. Warpgate versions that
// do not seed a new user's policy leave it that way, and rejecting it there made
// every plan fail with "credential_policy must be a map".
func TestValidateCredentialPolicyAcceptsAnUnreadComputedBlock(t *testing.T) {
	if err := validateCredentialPolicy("credential_policy", []any{nil}); err != nil {
		t.Fatalf("expected an unread computed block to pass validation, got %v", err)
	}
}

func TestRecordingsStorageAzureRoundTrip(t *testing.T) {
	storage := map[string]any{
		"azure": []any{map[string]any{
			"account":                "warpgaterecordings",
			"container":              "sessions",
			"prefix":                 "prod/",
			"serve_through_warpgate": true,
			"service_principal": []any{map[string]any{
				"tenant_id":     "tenant",
				"client_id":     "client",
				"client_secret": "secret",
			}},
		}},
	}

	cfg := buildRecordingsStorage(storage)
	if cfg.Kind != "Azure" || cfg.Credentials == nil || cfg.Credentials.Mode != "ServicePrincipal" {
		t.Fatalf("expected Azure with ServicePrincipal credentials, got %+v", cfg)
	}

	// Warpgate returns the secret blank; state keeps the configured one
	blank := ""
	cfg.Credentials.ClientSecret = &blank

	d := schema.TestResourceDataRaw(t, resourceParameters().Schema, map[string]any{
		"recordings_storage": []any{storage},
	})
	got := flattenRecordingsStorage(d, *cfg)[0].(map[string]any)["azure"].([]any)[0].(map[string]any)

	if got["account"] != "warpgaterecordings" || got["container"] != "sessions" || got["prefix"] != "prod/" || got["serve_through_warpgate"] != true {
		t.Fatalf("unexpected azure block: %v", got)
	}

	principal := got["service_principal"].([]any)[0].(map[string]any)
	if principal["tenant_id"] != "tenant" || principal["client_id"] != "client" || principal["client_secret"] != "secret" {
		t.Fatalf("unexpected service_principal block: %v", principal)
	}
}

func TestBuildRecordingsStorageAzureSendsBlankClientSecret(t *testing.T) {
	cfg := buildRecordingsStorage(map[string]any{
		"azure": []any{map[string]any{
			"account":   "acct",
			"container": "sessions",
			"service_principal": []any{map[string]any{
				"tenant_id": "tenant",
				"client_id": "client",
			}},
		}},
	})

	// Warpgate rejects a service principal without the field; nil would be omitted
	if secret := cfg.Credentials.ClientSecret; secret == nil || *secret != "" {
		t.Fatalf("expected a blank client_secret to be sent, got %v", secret)
	}
}

func TestBuildRecordingsStorageAzureEmptyCredentialBlocks(t *testing.T) {
	// A block with nothing set in it arrives as nil
	for block, mode := range map[string]string{
		"managed_identity":  "ManagedIdentity",
		"workload_identity": "WorkloadIdentity",
		"developer_tools":   "DeveloperTools",
	} {
		cfg := buildRecordingsStorage(map[string]any{
			"azure": []any{map[string]any{"account": "acct", "container": "sessions", block: []any{nil}}},
		})
		if cfg.Credentials == nil || cfg.Credentials.Mode != mode {
			t.Fatalf("%s: expected mode %s, got %+v", block, mode, cfg.Credentials)
		}
	}
}

func TestValidateAzureRequiresExactlyOneCredentialsMode(t *testing.T) {
	azure := func(creds map[string]any) []any {
		block := map[string]any{"account": "acct", "container": "sessions"}
		for k, v := range creds {
			block[k] = v
		}

		return []any{map[string]any{"azure": []any{block}}}
	}

	if diags := validateParameters(t, azure(nil)); !diags.HasError() {
		t.Fatal("expected an error for an azure block with no credentials")
	}

	if diags := validateParameters(t, azure(map[string]any{
		"workload_identity": []any{map[string]any{}},
		"developer_tools":   []any{map[string]any{}},
	})); !diags.HasError() {
		t.Fatal("expected an error for two credential modes")
	}

	if diags := validateParameters(t, azure(map[string]any{
		"managed_identity": []any{map[string]any{}},
	})); diags.HasError() {
		t.Fatalf("expected a managed_identity config to validate, got %+v", diags)
	}
}

func TestPostQuantumPolicyValidation(t *testing.T) {
	for key, values := range map[string][]string{
		"post_quantum_only_clients":  postQuantumClientProtocols,
		"post_quantum_only_targets":  postQuantumTargetProtocols,
		"post_quantum_only_services": postQuantumServices,
	} {
		for _, value := range values {
			diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
				"allow_own_credential_management": true,
				key:                               []any{value},
			}))
			if diags.HasError() {
				t.Fatalf("expected %s = [%q] to validate, got %+v", key, value, diags)
			}
		}

		diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
			"allow_own_credential_management": true,
			key:                               []any{"ssh"},
		}))
		if !diags.HasError() {
			t.Fatalf("expected %s to reject a value spelled differently from the API", key)
		}
	}

	// Vnc has no target-side post-quantum policy.
	diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
		"allow_own_credential_management": true,
		"post_quantum_only_targets":       []any{"Vnc"},
	}))
	if !diags.HasError() {
		t.Fatal("expected post_quantum_only_targets to reject Vnc")
	}
}

func TestPreauthLimitsValidation(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value int
		valid bool
	}{
		{"lp_preauth_max_connections", 1, true},
		{"lp_preauth_max_connections", 100000, true},
		{"lp_preauth_max_connections", 0, false},
		{"lp_preauth_max_connections", 100001, false},
		{"lp_preauth_max_connections_per_source", 32, true},
		{"lp_preauth_max_connections_per_source", 0, false},
		{"lp_preauth_timeout_seconds", 1, true},
		{"lp_preauth_timeout_seconds", 0, false},
	} {
		diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
			"allow_own_credential_management": true,
			tc.key:                            tc.value,
		}))
		if diags.HasError() == tc.valid {
			t.Fatalf("%s = %d: expected valid=%v, got %+v", tc.key, tc.value, tc.valid, diags)
		}
	}
}

// The update is partial: an unconfigured policy must stay out of the request,
// while an empty one must reach the API to clear the stored policy.
func TestPostQuantumPolicyRequestEncoding(t *testing.T) {
	empty := []string{}
	body, err := json.Marshal(client.ParametersUpdateRequest{PostQuantumOnlyClients: &empty})
	if err != nil {
		t.Fatal(err)
	}

	var sent map[string]any
	if err := json.Unmarshal(body, &sent); err != nil {
		t.Fatal(err)
	}

	if clients, ok := sent["post_quantum_only_clients"]; !ok || len(clients.([]any)) != 0 {
		t.Fatalf("expected an empty post_quantum_only_clients, got %s", body)
	}

	for _, key := range []string{"post_quantum_only_targets", "post_quantum_only_services", "ssh_post_quantum_host_key_enabled", "lp_preauth_max_connections"} {
		if _, ok := sent[key]; ok {
			t.Fatalf("expected the unset %s to stay out of the request, got %s", key, body)
		}
	}
}

func TestOptionalStringSetPointerUnsetIsNil(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceParameters().Schema, map[string]any{})

	if policy := optionalStringSetPointer(d, "post_quantum_only_clients"); policy != nil {
		t.Fatalf("expected nil for an unconfigured policy, got %v", *policy)
	}
}
