// Package provider implements the Terraform provider for Warpgate
package provider

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

// resourceSSHKey creates and returns a schema for the warpgate_ssh_key resource.
func resourceSSHKey() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceSSHKeyCreate,
		ReadContext:   resourceSSHKeyRead,
		UpdateContext: resourceSSHKeyUpdate,
		DeleteContext: resourceSSHKeyDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"label": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Label identifying this SSH key",
			},
			"kind": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ForceNew:         true,
				DiffSuppressFunc: suppressSSHKeyKindDiff,
				ConflictsWith:    []string{"secret_reference"},
				Description:      "The key type for key generation: Ed25519, Rsa or, with Warpgate 0.32 and later, the post-quantum hybrid MlDsa44Ed25519. Defaults to Ed25519 when generating.",
			},
			"secret_key": {
				Type:          schema.TypeString,
				Optional:      true,
				Sensitive:     true,
				ForceNew:      true,
				ConflictsWith: []string{"secret_reference"},
				Description:   "Private key in OpenSSH or PKCS#8 PEM format for importing an existing key. If neither this nor secret_reference is set, a new key pair will be generated.",
			},
			"secret_reference": {
				Type:          schema.TypeString,
				Optional:      true,
				ForceNew:      true,
				ValidateFunc:  validation.StringMatch(regexp.MustCompile(`^secret://[^/]+/.+#.+$`), "must be a secret://backend/mount/path#field reference"),
				ConflictsWith: []string{"secret_key"},
				Description:   "A secret://backend/mount/path#field reference to a private key in OpenSSH or PKCS#8 PEM format, held in a warpgate_secret_backend. Warpgate reads the key from the backend instead of storing it (Warpgate 0.30+).",
			},
			"secret_backend": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Name of the secret backend holding the private key, for a key added with secret_reference",
			},
			"public_key": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The public key string",
			},
			"public_key_base64": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The base64-encoded public key body without algorithm prefix",
			},
			"is_default": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Whether this SSH key is marked as default for host authentication",
			},
		},
	}
}

func resourceSSHKeyCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	label := d.Get("label").(string)
	isDefault := d.Get("is_default").(bool)

	var key *client.SSHClientKey
	var err error

	if reference := d.Get("secret_reference").(string); reference != "" {
		key, err = c.ImportSSHOwnKeyReference(ctx, &client.ImportSSHClientKeyReferenceRequest{
			Label:     label,
			Reference: reference,
			IsDefault: isDefault,
		})
		if err != nil {
			return diag.FromErr(fmt.Errorf("failed to add SSH key from secret reference: %w", err))
		}
	} else if secretKey, ok := d.GetOk("secret_key"); ok && secretKey.(string) != "" {
		req := &client.ImportSSHClientKeyRequest{
			Label:     label,
			SecretKey: secretKey.(string),
			IsDefault: isDefault,
		}
		key, err = c.ImportSSHOwnKey(ctx, req)
		if err != nil {
			return diag.FromErr(fmt.Errorf("failed to import SSH key: %w", err))
		}
	} else {
		kind := "Ed25519"
		if k, ok := d.GetOk("kind"); ok && k.(string) != "" {
			kind = k.(string)
		}
		req := &client.GenerateSSHClientKeyRequest{
			Label: label,
			Kind:  kind,
		}
		key, err = c.GenerateSSHOwnKey(ctx, req)
		if err != nil {
			return diag.FromErr(fmt.Errorf("failed to generate SSH key: %w", err))
		}

		if isDefault {
			key, err = c.UpdateSSHOwnKey(ctx, key.ID, &client.UpdateSSHClientKeyRequest{
				Label:     label,
				IsDefault: true,
			})
			if err != nil {
				return diag.FromErr(fmt.Errorf("failed to set SSH key as default: %w", err))
			}
		}
	}

	d.SetId(key.ID)

	return resourceSSHKeyRead(ctx, d, meta)
}

func resourceSSHKeyRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	var diags diag.Diagnostics

	id := d.Id()
	key, err := c.GetSSHOwnKey(ctx, id)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read SSH key: %w", err))
	}

	if key == nil {
		d.SetId("")
		return diags
	}

	if err := d.Set("label", key.Label); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set label: %w", err))
	}
	if err := d.Set("kind", key.Kind); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set kind: %w", err))
	}
	if err := d.Set("public_key", key.PublicKey); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set public_key: %w", err))
	}
	if err := d.Set("public_key_base64", key.PublicKeyBase64()); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set public_key_base64: %w", err))
	}
	if err := d.Set("is_default", key.IsDefault); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set is_default: %w", err))
	}
	if err := d.Set("secret_backend", key.SecretBackend); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set secret_backend: %w", err))
	}

	return diags
}

func resourceSSHKeyUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	id := d.Id()
	label := d.Get("label").(string)
	isDefault := d.Get("is_default").(bool)

	req := &client.UpdateSSHClientKeyRequest{
		Label:     label,
		IsDefault: isDefault,
	}

	_, err := c.UpdateSSHOwnKey(ctx, id, req)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to update SSH key: %w", err))
	}

	return resourceSSHKeyRead(ctx, d, meta)
}

func resourceSSHKeyDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	var diags diag.Diagnostics

	id := d.Id()
	err := c.DeleteSSHOwnKey(ctx, id)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to delete SSH key: %w", err))
	}

	d.SetId("")
	return diags
}
