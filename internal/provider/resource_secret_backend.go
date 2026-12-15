// Package provider implements the Terraform provider for Warpgate
package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

var secretBackendAuthBlocks = []string{"token_auth", "approle_auth", "kubernetes_auth", "azure_auth"}

func otherSecretBackendAuthBlocks(self string) []string {
	var others []string
	for _, block := range secretBackendAuthBlocks {
		if block != self {
			others = append(others, block)
		}
	}
	return others
}

// resourceSecretBackend creates and returns a schema for the warpgate_secret_backend resource.
func resourceSecretBackend() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceSecretBackendCreate,
		ReadContext:   resourceSecretBackendRead,
		UpdateContext: resourceSecretBackendUpdate,
		DeleteContext: resourceSecretBackendDelete,
		CustomizeDiff: secretBackendCustomizeDiff,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
				ValidateFunc: validation.StringMatch(
					regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`),
					"must be 1 to 64 letters, digits, dots, underscores or dashes",
				),
				Description: "Name of the backend, used in secret://<name>/... references",
			},
			"type": {
				Type:     schema.TypeString,
				Required: true,
				ValidateFunc: validation.StringInSlice([]string{
					client.SecretBackendVault, client.SecretBackendOpenBao, client.SecretBackendAzureKeyVault,
				}, false),
				Description: "Kind of backend: vault, openbao or azurekeyvault",
			},
			"address": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringLenBetween(1, 2048),
				Description:  "URL of the Vault / OpenBao server, or of the Azure Key Vault (https://<vault>.vault.azure.net)",
			},
			"namespace": {
				Type:         schema.TypeString,
				Optional:     true,
				ValidateFunc: validation.StringLenBetween(1, 255),
				Description:  "Vault / OpenBao namespace. Not for Azure Key Vault.",
			},
			"tls_skip_verify": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Do not verify the server's TLS certificate. Not for Azure Key Vault.",
			},
			"allowed_paths": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 256,
				Elem: &schema.Schema{
					Type: schema.TypeString,
					ValidateFunc: validation.All(
						validation.StringLenBetween(1, 1024),
						validation.StringDoesNotContainAny("\n"),
					),
				},
				Description: "Path prefixes the backend may be used for, matched on whole segments: mount/path for KV secrets, mount/sign/role for SSH certificate signing, a secret name for Azure Key Vault. Empty allows any.",
			},
			"allowed_tags": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 256,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validateTagFilter,
				},
				Description: "Tags that also admit a secret or key whatever its name: key=value for an exact tag, a bare key for any value. Azure Key Vault tags, or custom metadata of a Vault / OpenBao KV v2 entry.",
			},
			"token_auth": {
				Type:          schema.TypeList,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: otherSecretBackendAuthBlocks("token_auth"),
				Description:   "Sign in to Vault / OpenBao with a token",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"token": {
							Type:        schema.TypeString,
							Optional:    true,
							Sensitive:   true,
							Description: "The token. Warpgate never returns it; leave unset on an update to keep the stored one.",
						},
					},
				},
			},
			"approle_auth": {
				Type:          schema.TypeList,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: otherSecretBackendAuthBlocks("approle_auth"),
				Description:   "Sign in to Vault / OpenBao with an AppRole",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"role_id": {
							Type:         schema.TypeString,
							Required:     true,
							ValidateFunc: validation.StringLenBetween(1, 255),
							Description:  "The role ID",
						},
						"secret_id": {
							Type:        schema.TypeString,
							Optional:    true,
							Sensitive:   true,
							Description: "The secret ID. Warpgate never returns it; leave unset on an update to keep the stored one.",
						},
						"mount": {
							Type:         schema.TypeString,
							Optional:     true,
							ValidateFunc: validation.StringLenBetween(1, 255),
							Description:  "Auth mount. Default: approle.",
						},
					},
				},
			},
			"kubernetes_auth": {
				Type:          schema.TypeList,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: otherSecretBackendAuthBlocks("kubernetes_auth"),
				Description:   "Sign in to Vault / OpenBao with the Kubernetes service account Warpgate runs under",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"role": {
							Type:         schema.TypeString,
							Required:     true,
							ValidateFunc: validation.StringLenBetween(1, 255),
							Description:  "The Vault role",
						},
						"mount": {
							Type:         schema.TypeString,
							Optional:     true,
							ValidateFunc: validation.StringLenBetween(1, 255),
							Description:  "Auth mount. Default: kubernetes.",
						},
					},
				},
			},
			"azure_auth": {
				Type:          schema.TypeList,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: otherSecretBackendAuthBlocks("azure_auth"),
				Description:   "Sign in to an Azure Key Vault with Entra ID",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"mode": {
							Type:     schema.TypeString,
							Required: true,
							ValidateFunc: validation.StringInSlice([]string{
								client.AzureModeManagedIdentity, client.AzureModeWorkloadIdentity,
								client.AzureModeServicePrincipal, client.AzureModeDeveloperTools,
							}, false),
							Description: "ManagedIdentity, WorkloadIdentity, ServicePrincipal or DeveloperTools",
						},
						"client_id": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "Application (client) ID. Required for ServicePrincipal; for ManagedIdentity it selects a user-assigned identity.",
						},
						"tenant_id": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "Directory (tenant) ID. Required for ServicePrincipal.",
						},
						"client_secret": {
							Type:        schema.TypeString,
							Optional:    true,
							Sensitive:   true,
							Description: "Client secret. ServicePrincipal only. Warpgate never returns it; leave unset on an update to keep the stored one.",
						},
					},
				},
			},
		},
	}
}

// validateTagFilter mirrors what Warpgate accepts as an allowed_tags entry.
func validateTagFilter(v any, key string) ([]string, []error) {
	entry := v.(string)
	name, _, _ := strings.Cut(entry, "=")

	if len(entry) > 1024 || name == "" || name != strings.TrimSpace(name) || strings.ContainsFunc(entry, unicode.IsControl) {
		return nil, []error{fmt.Errorf("%s: %q is not a tag filter: use key=value, or key for any value", key, entry)}
	}

	return nil, nil
}

// secretBackendShape is what the server checks when it takes a backend.
type secretBackendShape struct {
	Type          string
	AuthBlock     string
	Namespace     string
	TLSSkipVerify bool
	AzureMode     string
	AzureClientID string
	AzureTenant   string
	AzureSecret   string
}

// checkSecretBackendShape rejects the combinations Warpgate would refuse, so
// they fail at plan time.
func checkSecretBackendShape(s secretBackendShape) error {
	isAzure := s.Type == client.SecretBackendAzureKeyVault

	switch {
	case s.AuthBlock == "":
		return fmt.Errorf("one of %s is required", strings.Join(secretBackendAuthBlocks, ", "))
	case (s.AuthBlock == "azure_auth") != isAzure:
		if isAzure {
			return fmt.Errorf("an %s backend signs in with azure_auth, not %s", s.Type, s.AuthBlock)
		}
		return fmt.Errorf("azure_auth is only for azurekeyvault backends, not %s", s.Type)
	}

	if isAzure {
		if s.Namespace != "" || s.TLSSkipVerify {
			return fmt.Errorf("an azurekeyvault backend takes no namespace or tls_skip_verify, and always verifies TLS")
		}

		return checkAzureShape(s)
	}

	return nil
}

func checkAzureShape(s secretBackendShape) error {
	switch s.AzureMode {
	case client.AzureModeServicePrincipal:
		if s.AzureTenant == "" || s.AzureClientID == "" {
			return fmt.Errorf("azure_auth mode ServicePrincipal requires tenant_id and client_id")
		}
	case client.AzureModeManagedIdentity:
		if s.AzureTenant != "" || s.AzureSecret != "" {
			return fmt.Errorf("azure_auth mode ManagedIdentity takes only client_id")
		}
	case "":
		return nil
	default:
		if s.AzureTenant != "" || s.AzureClientID != "" || s.AzureSecret != "" {
			return fmt.Errorf("azure_auth mode %s takes no tenant_id, client_id or client_secret", s.AzureMode)
		}
	}

	if s.AzureMode != client.AzureModeServicePrincipal && s.AzureSecret != "" {
		return fmt.Errorf("azure_auth client_secret is for mode ServicePrincipal")
	}

	return nil
}

func secretBackendCustomizeDiff(_ context.Context, d *schema.ResourceDiff, _ any) error {
	for _, key := range []string{"type", "namespace", "tls_skip_verify"} {
		if !d.NewValueKnown(key) {
			return nil
		}
	}

	shape := secretBackendShape{
		Type:          d.Get("type").(string),
		Namespace:     d.Get("namespace").(string),
		TLSSkipVerify: d.Get("tls_skip_verify").(bool),
	}

	for _, block := range secretBackendAuthBlocks {
		if v, _ := d.Get(block).([]any); len(v) > 0 {
			shape.AuthBlock = block
		}
	}

	if shape.AuthBlock == "azure_auth" {
		for _, key := range []string{"mode", "client_id", "tenant_id", "client_secret"} {
			if !d.NewValueKnown("azure_auth.0." + key) {
				return nil
			}
		}
		shape.AzureMode, _ = d.Get("azure_auth.0.mode").(string)
		shape.AzureClientID, _ = d.Get("azure_auth.0.client_id").(string)
		shape.AzureTenant, _ = d.Get("azure_auth.0.tenant_id").(string)
		shape.AzureSecret, _ = d.Get("azure_auth.0.client_secret").(string)
	}

	return checkSecretBackendShape(shape)
}

// buildSecretBackendRequest turns the configuration into an API payload.
func buildSecretBackendRequest(d *schema.ResourceData) *client.SecretBackendRequest {
	req := &client.SecretBackendRequest{
		Name:          d.Get("name").(string),
		BackendType:   d.Get("type").(string),
		Address:       d.Get("address").(string),
		Namespace:     d.Get("namespace").(string),
		TLSSkipVerify: d.Get("tls_skip_verify").(bool),
		AllowedPaths:  []string{},
		AllowedTags:   []string{},
	}

	for _, p := range d.Get("allowed_paths").([]any) {
		req.AllowedPaths = append(req.AllowedPaths, p.(string))
	}

	for _, tag := range d.Get("allowed_tags").([]any) {
		req.AllowedTags = append(req.AllowedTags, tag.(string))
	}

	str := func(path string) string {
		v, _ := d.Get(path).(string)
		return v
	}

	switch {
	case blockSet(d, "token_auth"):
		req.Auth = client.SecretBackendAuth{
			Method: client.SecretBackendAuthToken,
			Token:  str("token_auth.0.token"),
		}
	case blockSet(d, "approle_auth"):
		req.Auth = client.SecretBackendAuth{
			Method:   client.SecretBackendAuthAppRole,
			RoleID:   str("approle_auth.0.role_id"),
			SecretID: str("approle_auth.0.secret_id"),
			Mount:    str("approle_auth.0.mount"),
		}
	case blockSet(d, "kubernetes_auth"):
		req.Auth = client.SecretBackendAuth{
			Method: client.SecretBackendAuthKubernetes,
			Role:   str("kubernetes_auth.0.role"),
			Mount:  str("kubernetes_auth.0.mount"),
		}
	case blockSet(d, "azure_auth"):
		req.Auth = client.SecretBackendAuth{
			Method: client.SecretBackendAuthAzure,
			Credentials: &client.AzureCredentials{
				Mode:         str("azure_auth.0.mode"),
				ClientID:     str("azure_auth.0.client_id"),
				TenantID:     str("azure_auth.0.tenant_id"),
				ClientSecret: str("azure_auth.0.client_secret"),
			},
		}
	}

	return req
}

func blockSet(d *schema.ResourceData, key string) bool {
	v, _ := d.Get(key).([]any)
	return len(v) > 0
}

// setSecretBackend writes an API backend to state. Warpgate never returns the
// login secrets, so the ones already in state are kept.
func setSecretBackend(d *schema.ResourceData, b *client.SecretBackend) error {
	known := func(path string) string {
		v, _ := d.Get(path).(string)
		return v
	}

	fields := map[string]any{
		"name":            b.Name,
		"type":            b.BackendType,
		"address":         b.Address,
		"namespace":       b.Namespace,
		"tls_skip_verify": b.TLSSkipVerify,
		"allowed_paths":   b.AllowedPaths,
		"allowed_tags":    b.AllowedTags,
	}

	blocks := map[string][]any{}

	switch b.Auth.Method {
	case client.SecretBackendAuthToken:
		blocks["token_auth"] = []any{map[string]any{"token": known("token_auth.0.token")}}
	case client.SecretBackendAuthAppRole:
		blocks["approle_auth"] = []any{map[string]any{
			"role_id":   b.Auth.RoleID,
			"secret_id": known("approle_auth.0.secret_id"),
			"mount":     b.Auth.Mount,
		}}
	case client.SecretBackendAuthKubernetes:
		blocks["kubernetes_auth"] = []any{map[string]any{
			"role":  b.Auth.Role,
			"mount": b.Auth.Mount,
		}}
	case client.SecretBackendAuthAzure:
		if b.Auth.Credentials == nil {
			return fmt.Errorf("azure sign-in has no credentials")
		}
		blocks["azure_auth"] = []any{map[string]any{
			"mode":          b.Auth.Credentials.Mode,
			"client_id":     b.Auth.Credentials.ClientID,
			"tenant_id":     b.Auth.Credentials.TenantID,
			"client_secret": known("azure_auth.0.client_secret"),
		}}
	default:
		return fmt.Errorf("unknown secret backend sign-in method: %s", b.Auth.Method)
	}

	for _, block := range secretBackendAuthBlocks {
		fields[block] = blocks[block]
	}

	for key, value := range fields {
		if err := d.Set(key, value); err != nil {
			return fmt.Errorf("failed to set %s: %w", key, err)
		}
	}

	return nil
}

func resourceSecretBackendCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*providerMeta).client

	backend, err := c.CreateSecretBackend(ctx, buildSecretBackendRequest(d))
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to create secret backend: %w", err))
	}

	d.SetId(backend.ID)

	return resourceSecretBackendRead(ctx, d, meta)
}

func resourceSecretBackendRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*providerMeta).client

	backend, err := c.GetSecretBackend(ctx, d.Id())
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read secret backend: %w", err))
	}

	if backend == nil {
		d.SetId("")
		return nil
	}

	if err := setSecretBackend(d, backend); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func resourceSecretBackendUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*providerMeta).client

	if _, err := c.UpdateSecretBackend(ctx, d.Id(), buildSecretBackendRequest(d)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to update secret backend: %w", err))
	}

	return resourceSecretBackendRead(ctx, d, meta)
}

func resourceSecretBackendDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*providerMeta).client

	if err := c.DeleteSecretBackend(ctx, d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("failed to delete secret backend: %w", err))
	}

	d.SetId("")

	return nil
}
