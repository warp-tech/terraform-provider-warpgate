// Package provider implements the Terraform provider for Warpgate
package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

// resourceSSHKnownHost creates and returns a schema for the warpgate_ssh_known_host resource.
func resourceSSHKnownHost() *schema.Resource {
	return &schema.Resource{
		Description:   "A host key Warpgate trusts for SSH targets at a host and port. Either give the key, or name a target to trust the key it presents when the resource is created.",
		CreateContext: resourceSSHKnownHostCreate,
		ReadContext:   resourceSSHKnownHostRead,
		DeleteContext: resourceSSHKnownHostDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		CustomizeDiff: validateSSHKnownHostDiff,
		Schema: map[string]*schema.Schema{
			"target_id": {
				Type:          schema.TypeString,
				Optional:      true,
				ForceNew:      true,
				ConflictsWith: []string{"host", "port"},
				Description:   "SSH target whose host and port the key is trusted for. Without key_type and key_base64, Warpgate connects to the target once, at creation, and the key it presents is trusted.",
			},
			"host": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringIsNotEmpty,
				Description:  "Host the key is trusted for, as written in the target's ssh_options. Required without target_id.",
			},
			"port": {
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ValidateFunc: validation.IsPortNumber,
				Description:  "Port the key is trusted for. Defaults to 22 without target_id.",
			},
			"key_type": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				RequiredWith: []string{"key_base64"},
				ValidateFunc: validation.StringIsNotEmpty,
				Description:  "Key algorithm, e.g. ssh-ed25519: the first field of a known_hosts or ssh-keyscan line.",
			},
			"key_base64": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				RequiredWith: []string{"key_type"},
				ValidateFunc: validation.StringIsBase64,
				Description:  "Base64-encoded key: the second field of a known_hosts or ssh-keyscan line.",
			},
		},
	}
}

func validateSSHKnownHostDiff(_ context.Context, d *schema.ResourceDiff, _ any) error {
	// Only a new entry needs a source for its host and key
	if d.Id() != "" {
		return nil
	}

	config := d.GetRawConfig()
	if config.IsNull() || !config.GetAttr("target_id").IsNull() {
		return nil
	}
	if config.GetAttr("host").IsNull() {
		return fmt.Errorf("host is required without target_id")
	}
	if config.GetAttr("key_base64").IsNull() {
		return fmt.Errorf("key_type and key_base64 are required without target_id")
	}

	return nil
}

func resourceSSHKnownHostCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*providerMeta).client

	req := &client.SSHKnownHostRequest{
		Host:      d.Get("host").(string),
		Port:      d.Get("port").(int),
		KeyType:   d.Get("key_type").(string),
		KeyBase64: d.Get("key_base64").(string),
	}

	if targetID := d.Get("target_id").(string); targetID != "" {
		host, port, err := sshTargetAddress(ctx, c, targetID)
		if err != nil {
			return diag.FromErr(err)
		}
		req.Host, req.Port = host, port

		if req.KeyBase64 == "" {
			key, err := c.CheckSSHHostKey(ctx, targetID)
			if err != nil {
				return diag.FromErr(fmt.Errorf("failed to fetch the host key of target %s: %w", targetID, err))
			}
			req.KeyType, req.KeyBase64 = key.KeyType, key.KeyBase64
		}
	}

	if req.Port == 0 {
		req.Port = 22
	}

	host, err := c.AddSSHKnownHost(ctx, req)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to add SSH known host: %w", err))
	}

	d.SetId(host.ID)

	return resourceSSHKnownHostRead(ctx, d, meta)
}

// sshTargetAddress returns the host and port of an SSH target.
func sshTargetAddress(ctx context.Context, c *client.Client, targetID string) (string, int, error) {
	target, err := c.GetTarget(ctx, targetID)
	if err != nil {
		return "", 0, fmt.Errorf("failed to read target %s: %w", targetID, err)
	}
	if target == nil {
		return "", 0, fmt.Errorf("target %s does not exist", targetID)
	}

	options, _ := target.Options.(map[string]any)
	if kind, _ := options["kind"].(string); kind != "Ssh" {
		return "", 0, fmt.Errorf("target %s is not an SSH target", targetID)
	}
	host, _ := options["host"].(string)
	port, _ := options["port"].(float64)

	return host, int(port), nil
}

func resourceSSHKnownHostRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*providerMeta).client

	host, err := c.GetSSHKnownHost(ctx, d.Id())
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read SSH known host: %w", err))
	}
	if host == nil {
		d.SetId("")
		return nil
	}

	for key, value := range map[string]any{
		"host":       host.Host,
		"port":       host.Port,
		"key_type":   host.KeyType,
		"key_base64": host.KeyBase64,
	} {
		if err := d.Set(key, value); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set %s: %w", key, err))
		}
	}

	return nil
}

func resourceSSHKnownHostDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*providerMeta).client

	if err := c.DeleteSSHKnownHost(ctx, d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("failed to delete SSH known host: %w", err))
	}

	d.SetId("")
	return nil
}
