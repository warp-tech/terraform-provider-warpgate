// Package provider implements the Terraform provider for Warpgate
package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

// dataSourceTarget creates and returns a schema for the target data source.
func dataSourceTarget() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceTargetRead,
		Schema: map[string]*schema.Schema{
			managedByKey: managedBySchema(),
			"id": {
				Type:          schema.TypeString,
				Optional:      true,
				Description:   "The ID of the role",
				ConflictsWith: []string{},
				AtLeastOneOf:  []string{"id", "name"},
			},
			"name": {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				Description:   "The name of the role",
				ConflictsWith: []string{},
				AtLeastOneOf:  []string{"id", "name"},
			},
			"description": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The description of the target",
			},
			"group_id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Which target group this target is assigned to",
			},
			rateLimitBytesPerSecondKey: {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Bandwidth limit in bytes per second",
			},
			"ticket_max_duration_seconds": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Maximum ticket duration in seconds for this target",
			},
			"ticket_requests_disabled": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether ticket requests are disabled for this target",
			},
			"ticket_require_approval": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether ticket requests require manual approval",
			},
			"require_approval": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether new sessions are held until an administrator approves them",
			},
			"ticket_max_uses": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Maximum number of uses allowed per ticket",
			},
			"allow_roles": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "The list of roles allowed to access this target",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			// SSH Target Configuration
			"ssh_options": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "SSH target options",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"host": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The SSH server hostname or IP address",
						},
						"port": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "The SSH server port",
						},
						"username": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The SSH username",
						},
						"allow_insecure_algos": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "Allow insecure SSH algorithms",
						},
						"jump_host": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "ID of another target to use as an SSH jump host",
						},
						"password_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "Password authentication for SSH",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"password": {
										Type:        schema.TypeString,
										Computed:    true,
										Sensitive:   true,
										Description: "The password for SSH authentication",
									},
								},
							},
						},
						"public_key_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "Public key authentication for SSH",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"key_id": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Specific stored client key ID to authenticate with",
									},
								},
							},
						},
						"certificate_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "Authentication with a certificate signed by a secret backend's SSH secrets engine",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"backend": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Name of the secret backend that signs the certificate",
									},
									"mount": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Mount of the SSH secrets engine",
									},
									"role": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Signing role",
									},
								},
							},
						},
						"iam_role_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "IAM Role authentication for SSH",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{},
							},
						},
					},
				},
			},
			// HTTP Target Configuration
			"http_options": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "HTTP target options",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"url": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The HTTP server URL",
						},
						"tls": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "TLS configuration",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"mode": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "TLS mode (Disabled, Preferred, Required)",
									},
									"verify": {
										Type:        schema.TypeBool,
										Computed:    true,
										Description: "Verify TLS certificates",
									},
								},
							},
						},
						"headers": {
							Type:        schema.TypeMap,
							Computed:    true,
							Description: "HTTP headers to include in requests",
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
						},
						"external_host": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "External host for HTTP requests",
						},
					},
				},
			},
			// MySQL Target Configuration
			"mysql_options": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "MySQL target options",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"host": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The MySQL server hostname or IP address",
						},
						"port": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "The MySQL server port",
						},
						"username": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The MySQL username",
						},
						"password": {
							Type:        schema.TypeString,
							Computed:    true,
							Sensitive:   true,
							Description: "The MySQL password",
						},
						"iam_role_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "AWS IAM authentication instead of a password",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{},
							},
						},
						"tls": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "TLS configuration",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"mode": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "TLS mode (Disabled, Preferred, Required)",
									},
									"verify": {
										Type:        schema.TypeBool,
										Computed:    true,
										Description: "Verify TLS certificates",
									},
								},
							},
						},
					},
				},
			},
			// PostgreSQL Target Configuration
			"postgres_options": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "PostgreSQL target options",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"host": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The PostgreSQL server hostname or IP address",
						},
						"port": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "The PostgreSQL server port",
						},
						"username": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The PostgreSQL username",
						},
						"default_database_name": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The default PostgreSQL database name to connect to",
						},
						"protocol_version": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The PostgreSQL protocol version requested by the target",
						},
						"idle_timeout": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Idle connection timeout as a duration string",
						},
						"password": {
							Type:        schema.TypeString,
							Computed:    true,
							Sensitive:   true,
							Description: "The PostgreSQL password",
						},
						"iam_role_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "AWS IAM authentication instead of a password",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{},
							},
						},
						"tls": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "TLS configuration",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"mode": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "TLS mode (Disabled, Preferred, Required)",
									},
									"verify": {
										Type:        schema.TypeBool,
										Computed:    true,
										Description: "Verify TLS certificates",
									},
								},
							},
						},
					},
				},
			},
			// Kubernetes Target Configuration
			"kubernetes_options": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Kubernetes target options",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"cluster_url": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The Kubernetes cluster URL",
						},
						"tls": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "TLS configuration",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"mode": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "TLS mode (Disabled, Preferred, Required)",
									},
									"verify": {
										Type:        schema.TypeBool,
										Computed:    true,
										Description: "Verify TLS certificates",
									},
								},
							},
						},
						"token_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "Token authentication for Kubernetes",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"token": {
										Type:        schema.TypeString,
										Computed:    true,
										Sensitive:   true,
										Description: "The bearer token for Kubernetes authentication",
									},
								},
							},
						},
						"certificate_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "Certificate authentication for Kubernetes",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"certificate": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The client certificate PEM",
									},
									"private_key": {
										Type:        schema.TypeString,
										Computed:    true,
										Sensitive:   true,
										Description: "The client private key PEM",
									},
								},
							},
						},
						"iam_role_auth": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "AWS IAM authentication (EKS) instead of a token or certificate",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{},
							},
						},
						"impersonation": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "What reaches the cluster as Impersonate-* headers",
						},
					},
				},
			},
			// RDP Target Configuration
			"rdp_options": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "RDP target options",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"host": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The RDP server hostname or IP address",
						},
						"port": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "The RDP server port",
						},
						"username": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The RDP username",
						},
						"domain": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The RDP authentication domain",
						},
						"kdc_url": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Kerberos KDC or KDC proxy URL",
						},
						"password": {
							Type:        schema.TypeString,
							Computed:    true,
							Sensitive:   true,
							Description: "The password for RDP authentication",
						},
						"verify_tls": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "Verify the RDP server's TLS certificate",
						},
						"tls_security": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "TLS security profile for the RDP connection",
						},
						"compression": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Codec advertised to the RDP server",
						},
						"interactive_logon": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "Whether the target's own sign-in screen is shown",
						},
					},
				},
			},
			// VNC Target Configuration
			"vnc_options": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "VNC target options",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"host": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The VNC server hostname or IP address",
						},
						"port": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "The VNC server port",
						},
						"password": {
							Type:        schema.TypeString,
							Computed:    true,
							Sensitive:   true,
							Description: "The VNC password, empty for a server without authentication",
						},
					},
				},
			},
		},
	}
}

// dataSourceTargetRead retrieves target data from Warpgate by ID and populates
// the Terraform state.
func dataSourceTargetRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	var diags diag.Diagnostics
	var target *client.Target

	id, idOk := d.GetOk("id")
	name, nameOk := d.GetOk("name")

	if !idOk && !nameOk {
		return diag.Errorf("either 'id' or 'name' must be specified")
	}

	if nameStr, ok := name.(string); ok && name != "" {
		targets, err := c.GetTargets(ctx, nameStr)
		if err != nil {
			return diag.FromErr(fmt.Errorf("failed to search targets: %w", err))
		}

		for i := range targets {
			if targets[i].Name == nameStr {
				target = &targets[i]
				break
			}
		}

		if target == nil {
			return diag.Errorf("target with name %s not found", nameStr)
		}
	} else {
		idStr := id.(string)
		var err error
		target, err = c.GetTarget(ctx, idStr)
		if err != nil {
			return diag.FromErr(fmt.Errorf("failed to read target: %w", err))
		}

		if target == nil {
			return diag.Errorf("target with ID %s not found", idStr)
		}
	}

	d.SetId(target.ID)
	if err := d.Set("name", target.Name); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set name: %w", err))
	}

	if err := d.Set("description", target.Description); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set description: %w", err))
	}

	if err := d.Set(managedByKey, client.ProviderLabel(target.Provider)); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set managed_by: %w", err))
	}

	if err := d.Set("group_id", target.GroupId); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set group_id: %w", err))
	}

	if err := setOptionalInt(d, rateLimitBytesPerSecondKey, target.RateLimitBytesPerSecond); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set rate_limit_bytes_per_second: %w", err))
	}

	if err := d.Set("allow_roles", target.AllowRoles); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set allow_roles: %w", err))
	}

	if err := setOptionalInt64(d, "ticket_max_duration_seconds", target.TicketMaxDurationSeconds); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set ticket_max_duration_seconds: %w", err))
	}

	if err := d.Set("ticket_requests_disabled", target.TicketRequestsDisabled); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set ticket_requests_disabled: %w", err))
	}

	if err := d.Set("ticket_require_approval", target.TicketRequireApproval); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set ticket_require_approval: %w", err))
	}

	if err := d.Set("require_approval", target.RequireApproval); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set require_approval: %w", err))
	}

	if err := setOptionalInt(d, "ticket_max_uses", target.TicketMaxUses); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set ticket_max_uses: %w", err))
	}

	// Set the appropriate options block based on target type
	if err := setTargetOptions(d, target.Options); err != nil {
		return diag.FromErr(fmt.Errorf("failed to set target options: %w", err))
	}

	return diags
}
