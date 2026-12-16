package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

// recordingsStorageKinds are the storage blocks, of which exactly one is set.
var recordingsStorageKinds = []string{
	"recordings_storage.0.disk",
	"recordings_storage.0.s3",
	"recordings_storage.0.azure",
}

// azureCredentialModes are the azure credential blocks, of which exactly one is set.
var azureCredentialModes = []string{
	"recordings_storage.0.azure.0.managed_identity",
	"recordings_storage.0.azure.0.workload_identity",
	"recordings_storage.0.azure.0.service_principal",
	"recordings_storage.0.azure.0.developer_tools",
}

// The values each post-quantum policy list takes, as the admin API spells them.
var (
	postQuantumClientProtocols = []string{"Http", "Ssh", "MySql", "Postgres", "Kubernetes", "Vnc", "Rdp"}
	postQuantumTargetProtocols = []string{"Http", "Ssh", "MySql", "Postgres", "Kubernetes", "Rdp"}
	postQuantumServices        = []string{"Ldap", "Sso", "SecretBackends", "RecordingStorage", "Aws", "Gitops", "Analytics"}
	postQuantumPolicyKeys      = []string{"post_quantum_only_clients", "post_quantum_only_targets", "post_quantum_only_services"}
)

func resourceParameters() *schema.Resource {
	intAtLeastZero := validation.ToDiagFunc(validation.IntAtLeast(0))

	return &schema.Resource{
		CreateContext: resourceParametersCreate,
		ReadContext:   resourceParametersRead,
		UpdateContext: resourceParametersUpdate,
		DeleteContext: resourceParametersDelete,
		CustomizeDiff: clearConfiguredEmptyPostQuantumPolicies,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"allow_own_credential_management": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "Allow users to manage their own credentials",
			},
			"rate_limit_bytes_per_second": optionalIntParameter(
				"Global bandwidth limit",
				intAtLeastZero,
			),
			"ssh_client_auth_publickey": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Enable SSH public key authentication",
			},
			"ssh_client_auth_password": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Enable SSH password authentication",
			},
			"ssh_client_auth_keyboard_interactive": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Enable SSH keyboard interactive authentication",
			},
			"password_login_mode": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "How the password login form is presented on the gateway login page.",
				ValidateFunc: validation.StringInSlice([]string{"Enabled", "Minimized", "Disabled"}, false),
			},
			"mfa_enforcement": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "Second-factor policy for password logins: Off, Enroll (users are prompted to set one up), or Require.",
				ValidateFunc: validation.StringInSlice([]string{"Off", "Enroll", "Require"}, false),
			},
			"mfa_policy_exempt_sso_users": optionalComputedBoolParameter(
				"Exempt users who log in through SSO from mfa_enforcement.",
			),
			"default_credential_policy": credentialPolicySchema("Credential policy applied to users that have none of their own."),
			"ticket_self_service_enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Enable ticket self-service.",
			},
			"ticket_auto_approve_existing_access": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Automatically approve ticket requests when the requester already has access.",
			},
			"ticket_max_duration_seconds": optionalIntParameter(
				"Maximum ticket duration in seconds.",
				intAtLeastZero,
			),
			"ticket_max_uses": optionalIntParameter(
				"Maximum number of uses for tickets.",
				validation.ToDiagFunc(validation.IntBetween(0, 32767)),
			),
			"ticket_require_description": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Require a description for ticket requests.",
			},
			"ticket_request_show_all_targets": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Show all targets when requesting tickets.",
			},
			"target_click_action": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "Action to take when clicking a target.",
				ValidateFunc: validation.StringInSlice([]string{"Connect", "ShowInstructions"}, false),
			},
			"open_targets_in_new_tab": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "How the portal decides whether targets open in a new browser tab.",
				ValidateFunc: validation.StringInSlice([]string{"DefaultOn", "DefaultOff", "ForcedOn", "ForcedOff"}, false),
			},
			"show_session_menu": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "When enabled, Warpgate injects a session menu into HTTP sessions, allowing users to log out or return to the home page.",
			},
			"password_policy": {
				Type:        schema.TypeList,
				Optional:    true,
				Computed:    true,
				MaxItems:    1,
				Description: "Password policy rules.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"min_length": optionalIntParameter(
							"Minimum number of characters, or 0 for no requirement.",
							intAtLeastZero,
						),
						"require_uppercase": optionalComputedBoolParameter("Require at least one uppercase character."),
						"require_lowercase": optionalComputedBoolParameter("Require at least one lowercase character."),
						"require_digits":    optionalComputedBoolParameter("Require at least one digit."),
						"require_special":   optionalComputedBoolParameter("Require at least one special character."),
					},
				},
			},
			"max_api_token_duration_seconds": optionalIntParameter(
				"Maximum API token duration in seconds.",
				intAtLeastZero,
			),
			"record_scp": optionalComputedBoolParameter("Record SCP sessions."),
			"record_desktop_keyboard_input": optionalComputedBoolParameter(
				"Record keyboard input in RDP and VNC session recordings.",
			),
			"login_protection_enabled": optionalComputedBoolParameter(
				"Enable login protection.",
			),
			"login_protection_retention_seconds": optionalIntParameter(
				"How long login protection records are retained, in seconds.",
				intAtLeastZero,
			),
			"lp_ip_max_attempts": optionalIntParameter(
				"Maximum failed login attempts per IP address.",
				intAtLeastZero,
			),
			"lp_ip_time_window_seconds": optionalIntParameter(
				"Time window for failed login attempts per IP address, in seconds.",
				intAtLeastZero,
			),
			"lp_ip_base_block_duration_seconds": optionalIntParameter(
				"Base IP block duration in seconds.",
				intAtLeastZero,
			),
			"lp_ip_block_duration_multiplier": {
				Type:         schema.TypeFloat,
				Optional:     true,
				Computed:     true,
				Description:  "Multiplier applied to repeated IP block durations.",
				ValidateFunc: validation.FloatAtLeast(0),
			},
			"lp_ip_max_block_duration_seconds": optionalIntParameter(
				"Maximum IP block duration in seconds.",
				intAtLeastZero,
			),
			"lp_ip_cooldown_reset_seconds": optionalIntParameter(
				"Cooldown period before the IP block escalation resets, in seconds.",
				intAtLeastZero,
			),
			"lp_user_max_attempts": optionalIntParameter(
				"Maximum failed login attempts per user.",
				intAtLeastZero,
			),
			"lp_user_time_window_seconds": optionalIntParameter(
				"Time window for failed login attempts per user, in seconds.",
				intAtLeastZero,
			),
			"lp_user_auto_unlock": optionalComputedBoolParameter(
				"Automatically unlock users after the lockout duration.",
			),
			"lp_user_lockout_duration_seconds": optionalIntParameter(
				"User lockout duration in seconds.",
				intAtLeastZero,
			),
			"lp_user_exempt_admins": optionalComputedBoolParameter(
				"Exempt administrators from user login protection lockouts.",
			),
			"lp_preauth_max_connections": optionalIntParameter(
				"Maximum connections that have not authenticated yet, across all listeners. Requires Warpgate 0.32 or later.",
				validation.ToDiagFunc(validation.IntBetween(1, 100000)),
			),
			"lp_preauth_max_connections_per_source": optionalIntParameter(
				"Maximum connections that have not authenticated yet, from one source address. Requires Warpgate 0.32 or later.",
				validation.ToDiagFunc(validation.IntBetween(1, 100000)),
			),
			"lp_preauth_timeout_seconds": optionalIntParameter(
				"Time a connection has to authenticate, in seconds. Reaching it counts as a failed login attempt for its source address. Requires Warpgate 0.32 or later.",
				validation.ToDiagFunc(validation.IntAtLeast(1)),
			),
			"banner": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Banner shown to clients before authentication.",
			},
			"web_clients_enabled": optionalComputedBoolParameter(
				"Enable the web-based session clients.",
			),
			"ssh_host_key_verification": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "What to do when a target's SSH host key isn't in the known hosts list.",
				ValidateFunc: validation.StringInSlice([]string{"Prompt", "AutoAccept", "AutoReject", "Ignore"}, false),
			},
			"ssh_post_quantum_host_key_enabled": optionalComputedBoolParameter(
				"Offer the ssh-mldsa44-ed25519 host key to SSH clients. Requires Warpgate 0.32 or later.",
			),
			"post_quantum_only_clients": postQuantumPolicyParameter(
				"Protocols whose clients must use a post-quantum key exchange: "+quotedList(postQuantumClientProtocols)+
					". Warpgate refuses a policy that would lock out the connection making the change. An empty set clears the policy; leaving the attribute out keeps the stored one. Requires Warpgate 0.32 or later.",
				postQuantumClientProtocols,
			),
			"post_quantum_only_targets": postQuantumPolicyParameter(
				"Protocols whose targets Warpgate must reach with a post-quantum key exchange: "+quotedList(postQuantumTargetProtocols)+
					". An empty set clears the policy; leaving the attribute out keeps the stored one. Requires Warpgate 0.32 or later.",
				postQuantumTargetProtocols,
			),
			"post_quantum_only_services": postQuantumPolicyParameter(
				"Services Warpgate must reach with a post-quantum key exchange: "+quotedList(postQuantumServices)+
					". An empty set clears the policy; leaving the attribute out keeps the stored one. Requires Warpgate 0.32 or later.",
				postQuantumServices,
			),
			// 0 is rejected: the API distinguishes unset (reauthentication never
			// required) from 0 (reauthentication required on every action), and
			// the unset value reads back as 0, inviting the wrong meaning.
			"web_auth_max_age_seconds": optionalIntParameter(
				"How long a web login stays valid before reauthentication is required, in seconds. Unset means reauthentication is never required.",
				validation.ToDiagFunc(validation.IntAtLeast(1)),
			),
			"web_approval_grace_period_seconds": optionalIntParameter(
				"How long a remembered web approval stays valid, in seconds.",
				intAtLeastZero,
			),
			// Same unset-vs-0 distinction as web_auth_max_age_seconds: the API
			// rejects 0 and reads an unset value back as 0.
			"admin_approval_timeout_seconds": optionalIntParameter(
				"How long a session held for administrator approval waits before it is rejected, in seconds. Unset uses the login timeout.",
				validation.ToDiagFunc(validation.IntAtLeast(1)),
			),
			"admin_approval_grace_period_seconds": optionalIntParameter(
				"How long a remembered administrator approval stays valid, in seconds. Unset means approvals are not remembered.",
				validation.ToDiagFunc(validation.IntAtLeast(1)),
			),
			"recordings_enable": optionalComputedBoolParameter("Record sessions."),
			"recordings_storage": {
				Type:        schema.TypeList,
				Optional:    true,
				Computed:    true,
				MaxItems:    1,
				Description: "Where session recordings are stored.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"disk": {
							Type:         schema.TypeList,
							Optional:     true,
							MaxItems:     1,
							ExactlyOneOf: recordingsStorageKinds,
							Description:  "Local filesystem storage",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"path": {
										Type:        schema.TypeString,
										Required:    true,
										Description: "Directory recordings are written to",
									},
								},
							},
						},
						"s3": {
							Type:         schema.TypeList,
							Optional:     true,
							MaxItems:     1,
							ExactlyOneOf: recordingsStorageKinds,
							Description:  "S3 or S3-compatible object storage",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"bucket": {
										Type:        schema.TypeString,
										Required:    true,
										Description: "Bucket name",
									},
									"region": {
										Type:        schema.TypeString,
										Required:    true,
										Description: "Bucket region",
									},
									"endpoint": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "Custom endpoint for S3-compatible services. Empty means AWS.",
									},
									"path_style": {
										Type:        schema.TypeBool,
										Optional:    true,
										Description: "Path-style addressing, required by most S3-compatible services",
									},
									"prefix": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "Key prefix prepended to every object path",
									},
									"scratch_path": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "Local directory buffering recordings before upload, relative to the config file's directory unless absolute. Empty means data/recordings-scratch.",
									},
									"serve_through_warpgate": {
										Type:        schema.TypeBool,
										Optional:    true,
										Description: "Stream recordings through Warpgate instead of redirecting the browser to the storage. Needed when the browser cannot reach it.",
									},
									"auto_credentials": {
										Type:     schema.TypeList,
										Optional: true,
										MaxItems: 1,
										ExactlyOneOf: []string{
											"recordings_storage.0.s3.0.auto_credentials",
											"recordings_storage.0.s3.0.static_credentials",
										},
										Description: "Authenticate with the ambient AWS credential chain",
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{},
										},
									},
									"static_credentials": {
										Type:     schema.TypeList,
										Optional: true,
										MaxItems: 1,
										ExactlyOneOf: []string{
											"recordings_storage.0.s3.0.auto_credentials",
											"recordings_storage.0.s3.0.static_credentials",
										},
										Description: "Authenticate with an explicit key pair",
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												"access_key_id": {
													Type:        schema.TypeString,
													Required:    true,
													Description: "Access key ID",
												},
												"secret_access_key": {
													Type:        schema.TypeString,
													Optional:    true,
													Sensitive:   true,
													Description: "Secret access key. The API never returns it, so it is carried over from configuration on read; omit to keep the secret already stored in Warpgate.",
												},
											},
										},
									},
								},
							},
						},
						"azure": {
							Type:         schema.TypeList,
							Optional:     true,
							MaxItems:     1,
							ExactlyOneOf: recordingsStorageKinds,
							Description:  "Azure Blob Storage",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"account": {
										Type:        schema.TypeString,
										Required:    true,
										Description: "Storage account name",
									},
									"container": {
										Type:        schema.TypeString,
										Required:    true,
										Description: "Blob container name",
									},
									"endpoint": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "Blob service endpoint for a sovereign cloud. Empty means public Azure.",
									},
									"prefix": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "Prefix prepended to every blob name",
									},
									"scratch_path": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "Local directory buffering recordings before upload, relative to the config file's directory unless absolute. Empty means data/recordings-scratch.",
									},
									"serve_through_warpgate": {
										Type:        schema.TypeBool,
										Optional:    true,
										Description: "Stream recordings through Warpgate instead of redirecting the browser to the storage. Needed when the browser cannot reach it.",
									},
									"managed_identity": {
										Type:         schema.TypeList,
										Optional:     true,
										MaxItems:     1,
										ExactlyOneOf: azureCredentialModes,
										Description:  "Authenticate with a managed identity",
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												"client_id": {
													Type:        schema.TypeString,
													Optional:    true,
													Description: "Client ID of a user-assigned identity. Empty selects the system-assigned one.",
												},
											},
										},
									},
									"workload_identity": {
										Type:         schema.TypeList,
										Optional:     true,
										MaxItems:     1,
										ExactlyOneOf: azureCredentialModes,
										Description:  "Authenticate with a federated workload identity (AKS)",
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{},
										},
									},
									"service_principal": {
										Type:         schema.TypeList,
										Optional:     true,
										MaxItems:     1,
										ExactlyOneOf: azureCredentialModes,
										Description:  "Authenticate with an Entra ID application",
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{
												"tenant_id": {
													Type:        schema.TypeString,
													Required:    true,
													Description: "Directory (tenant) ID",
												},
												"client_id": {
													Type:        schema.TypeString,
													Required:    true,
													Description: "Application (client) ID",
												},
												"client_secret": {
													Type:        schema.TypeString,
													Optional:    true,
													Sensitive:   true,
													Description: "Client secret. The API never returns it, so it is carried over from configuration on read; omit to keep the secret already stored in Warpgate.",
												},
											},
										},
									},
									"developer_tools": {
										Type:         schema.TypeList,
										Optional:     true,
										MaxItems:     1,
										ExactlyOneOf: azureCredentialModes,
										Description:  "Authenticate with the Azure CLI or azd login of the user Warpgate runs as",
										Elem: &schema.Resource{
											Schema: map[string]*schema.Schema{},
										},
									},
								},
							},
						},
					},
				},
			},
			"analytics_consent": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				Description:  "Whether the instance reports anonymous usage analytics.",
				ValidateFunc: validation.StringInSlice([]string{"Undecided", "Off", "On"}, false),
			},
			"analytics_normal": optionalComputedBoolParameter(
				"Enable the normal analytics payload level.",
			),
		},
	}
}

func optionalComputedBoolParameter(description string) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeBool,
		Optional:    true,
		Computed:    true,
		Description: description,
	}
}

// postQuantumPolicyParameter is a set of the given values. Optional and computed:
// unset keeps the stored policy, and clearConfiguredEmptyPostQuantumPolicies
// turns an explicitly empty set into a planned change.
func postQuantumPolicyParameter(description string, values []string) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeSet,
		Optional:    true,
		Computed:    true,
		Description: description,
		Elem: &schema.Schema{
			Type:         schema.TypeString,
			ValidateFunc: validation.StringInSlice(values, false),
		},
	}
}

func quotedList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = "`" + value + "`"
	}

	return strings.Join(quoted, ", ")
}

// clearConfiguredEmptyPostQuantumPolicies plans an empty policy when the
// configuration sets one: for an optional and computed set the SDK otherwise
// keeps the stored value, and the policy could never be cleared.
func clearConfiguredEmptyPostQuantumPolicies(_ context.Context, d *schema.ResourceDiff, _ any) error {
	for _, key := range postQuantumPolicyKeys {
		value, diags := d.GetRawConfigAt(cty.GetAttrPath(key))
		if diags.HasError() || !value.IsKnown() || value.IsNull() || value.LengthInt() > 0 {
			continue
		}

		if old, _ := d.GetChange(key); old.(*schema.Set).Len() > 0 {
			if err := d.SetNew(key, []any{}); err != nil {
				return fmt.Errorf("failed to plan an empty %s: %w", key, err)
			}
		}
	}

	return nil
}

func optionalIntParameter(description string, validateFunc schema.SchemaValidateDiagFunc) *schema.Schema {
	return &schema.Schema{
		Type:             schema.TypeInt,
		Optional:         true,
		Computed:         true,
		Description:      description,
		ValidateDiagFunc: validateFunc,
	}
}

// resourceParametersCreate handles the creation of Warpgate parameters (singleton resource)
func resourceParametersCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	req := expandParametersUpdateRequest(d)

	_, err := c.UpdateParameters(ctx, req)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to create parameters: %w", err))
	}

	d.SetId("parameters")

	return resourceParametersRead(ctx, d, meta)
}

// resourceParametersRead retrieves the parameters from Warpgate and updates the Terraform state
func resourceParametersRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	var diags diag.Diagnostics

	params, err := c.GetParameters(ctx)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to read parameters: %w", err))
	}

	if params == nil {
		d.SetId("")
		return diags
	}

	d.SetId("parameters")

	for _, field := range []struct {
		name  string
		value any
	}{
		{"allow_own_credential_management", params.AllowOwnCredentialManagement},
		{"rate_limit_bytes_per_second", params.RateLimitBytesPerSecond},
		{"ssh_client_auth_publickey", params.SSHClientAuthPublickey},
		{"ssh_client_auth_password", params.SSHClientAuthPassword},
		{"ssh_client_auth_keyboard_interactive", params.SSHClientAuthKeyboardInteractive},
		{"password_login_mode", params.PasswordLoginMode},
		{"mfa_enforcement", params.MfaEnforcement},
		{"mfa_policy_exempt_sso_users", params.MfaPolicyExemptSsoUsers},
		{"default_credential_policy", flattenCredentialPolicy(&params.DefaultCredentialPolicy)},
		{"ticket_self_service_enabled", params.TicketSelfServiceEnabled},
		{"ticket_auto_approve_existing_access", params.TicketAutoApproveExistingAccess},
		{"ticket_max_duration_seconds", int(params.TicketMaxDurationSeconds)},
		{"ticket_max_uses", params.TicketMaxUses},
		{"ticket_require_description", params.TicketRequireDescription},
		{"ticket_request_show_all_targets", params.TicketRequestShowAllTargets},
		{"target_click_action", params.TargetClickAction},
		{"open_targets_in_new_tab", params.OpenTargetsInNewTab},
		{"show_session_menu", params.ShowSessionMenu},
		{"password_policy", flattenPasswordPolicy(params.PasswordPolicy)},
		{"max_api_token_duration_seconds", int(params.MaxAPITokenDurationSeconds)},
		{"record_scp", params.RecordSCP},
		{"record_desktop_keyboard_input", params.RecordDesktopKeyboardInput},
		{"login_protection_enabled", params.LoginProtectionEnabled},
		{"login_protection_retention_seconds", params.LoginProtectionRetentionSeconds},
		{"lp_ip_max_attempts", params.LPIPMaxAttempts},
		{"lp_ip_time_window_seconds", params.LPIPTimeWindowSeconds},
		{"lp_ip_base_block_duration_seconds", params.LPIPBaseBlockDurationSeconds},
		{"lp_ip_block_duration_multiplier", params.LPIPBlockDurationMultiplier},
		{"lp_ip_max_block_duration_seconds", params.LPIPMaxBlockDurationSeconds},
		{"lp_ip_cooldown_reset_seconds", params.LPIPCooldownResetSeconds},
		{"lp_user_max_attempts", params.LPUserMaxAttempts},
		{"lp_user_time_window_seconds", params.LPUserTimeWindowSeconds},
		{"lp_user_auto_unlock", params.LPUserAutoUnlock},
		{"lp_user_lockout_duration_seconds", params.LPUserLockoutDurationSeconds},
		{"lp_user_exempt_admins", params.LPUserExemptAdmins},
		{"lp_preauth_max_connections", params.LPPreauthMaxConnections},
		{"lp_preauth_max_connections_per_source", params.LPPreauthMaxConnectionsPerSource},
		{"lp_preauth_timeout_seconds", params.LPPreauthTimeoutSeconds},
		{"banner", params.Banner},
		{"web_clients_enabled", params.WebClientsEnabled},
		{"analytics_consent", params.AnalyticsConsent},
		{"analytics_normal", params.AnalyticsNormal},
		{"ssh_host_key_verification", params.SSHHostKeyVerification},
		{"ssh_post_quantum_host_key_enabled", params.SSHPostQuantumHostKeyEnabled},
		{"post_quantum_only_clients", stringsToAny(params.PostQuantumOnlyClients)},
		{"post_quantum_only_targets", stringsToAny(params.PostQuantumOnlyTargets)},
		{"post_quantum_only_services", stringsToAny(params.PostQuantumOnlyServices)},
		{"web_auth_max_age_seconds", int(params.WebAuthMaxAgeSeconds)},
		{"web_approval_grace_period_seconds", int(params.WebApprovalGracePeriodSeconds)},
		{"admin_approval_timeout_seconds", int(params.AdminApprovalTimeoutSeconds)},
		{"admin_approval_grace_period_seconds", int(params.AdminApprovalGracePeriodSeconds)},
		{"recordings_enable", params.RecordingsEnable},
		{"recordings_storage", flattenRecordingsStorage(d, params.RecordingsStorage)},
	} {
		if err := d.Set(field.name, field.value); err != nil {
			return diag.FromErr(fmt.Errorf("failed to set %s: %w", field.name, err))
		}
	}

	return diags
}

// resourceParametersUpdate handles the update of Warpgate parameters
func resourceParametersUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	providerMeta := meta.(*providerMeta)
	c := providerMeta.client

	req := expandParametersUpdateRequest(d)

	_, err := c.UpdateParameters(ctx, req)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to update parameters: %w", err))
	}

	return resourceParametersRead(ctx, d, meta)
}

func expandParametersUpdateRequest(d *schema.ResourceData) *client.ParametersUpdateRequest {
	req := &client.ParametersUpdateRequest{
		AllowOwnCredentialManagement:     d.Get("allow_own_credential_management").(bool),
		RateLimitBytesPerSecond:          optionalIntPointer(d, "rate_limit_bytes_per_second"),
		SSHClientAuthPublickey:           optionalBoolPointer(d, "ssh_client_auth_publickey"),
		SSHClientAuthPassword:            optionalBoolPointer(d, "ssh_client_auth_password"),
		SSHClientAuthKeyboardInteractive: optionalBoolPointer(d, "ssh_client_auth_keyboard_interactive"),
		MfaEnforcement:                   optionalStringPointer(d, "mfa_enforcement"),
		MfaPolicyExemptSsoUsers:          optionalBoolPointer(d, "mfa_policy_exempt_sso_users"),
		DefaultCredentialPolicy:          expandDefaultCredentialPolicy(d),
		TicketSelfServiceEnabled:         optionalBoolPointer(d, "ticket_self_service_enabled"),
		TicketAutoApproveExistingAccess:  optionalBoolPointer(d, "ticket_auto_approve_existing_access"),
		TicketMaxDurationSeconds:         optionalInt64Pointer(d, "ticket_max_duration_seconds"),
		TicketMaxUses:                    optionalIntPointer(d, "ticket_max_uses"),
		TicketRequireDescription:         optionalBoolPointer(d, "ticket_require_description"),
		TicketRequestShowAllTargets:      optionalBoolPointer(d, "ticket_request_show_all_targets"),
		TargetClickAction:                optionalStringPointer(d, "target_click_action"),
		OpenTargetsInNewTab:              optionalStringPointer(d, "open_targets_in_new_tab"),
		ShowSessionMenu:                  optionalBoolPointer(d, "show_session_menu"),
		PasswordPolicy:                   expandPasswordPolicy(d),
		MaxAPITokenDurationSeconds:       optionalInt64Pointer(d, "max_api_token_duration_seconds"),
		RecordSCP:                        optionalBoolPointer(d, "record_scp"),
		RecordDesktopKeyboardInput:       optionalBoolPointer(d, "record_desktop_keyboard_input"),
		LoginProtectionEnabled:           optionalBoolPointer(d, "login_protection_enabled"),
		LoginProtectionRetentionSeconds:  optionalIntPointer(d, "login_protection_retention_seconds"),
		LPIPMaxAttempts:                  optionalIntPointer(d, "lp_ip_max_attempts"),
		LPIPTimeWindowSeconds:            optionalIntPointer(d, "lp_ip_time_window_seconds"),
		LPIPBaseBlockDurationSeconds:     optionalIntPointer(d, "lp_ip_base_block_duration_seconds"),
		LPIPBlockDurationMultiplier:      optionalFloat64Pointer(d, "lp_ip_block_duration_multiplier"),
		LPIPMaxBlockDurationSeconds:      optionalIntPointer(d, "lp_ip_max_block_duration_seconds"),
		LPIPCooldownResetSeconds:         optionalIntPointer(d, "lp_ip_cooldown_reset_seconds"),
		LPUserMaxAttempts:                optionalIntPointer(d, "lp_user_max_attempts"),
		LPUserTimeWindowSeconds:          optionalIntPointer(d, "lp_user_time_window_seconds"),
		LPUserAutoUnlock:                 optionalBoolPointer(d, "lp_user_auto_unlock"),
		LPUserLockoutDurationSeconds:     optionalIntPointer(d, "lp_user_lockout_duration_seconds"),
		LPUserExemptAdmins:               optionalBoolPointer(d, "lp_user_exempt_admins"),
		LPPreauthMaxConnections:          optionalIntPointer(d, "lp_preauth_max_connections"),
		LPPreauthMaxConnectionsPerSource: optionalIntPointer(d, "lp_preauth_max_connections_per_source"),
		LPPreauthTimeoutSeconds:          optionalIntPointer(d, "lp_preauth_timeout_seconds"),
		Banner:                           optionalStringPointer(d, "banner"),
		WebClientsEnabled:                optionalBoolPointer(d, "web_clients_enabled"),
		AnalyticsConsent:                 optionalStringPointer(d, "analytics_consent"),
		AnalyticsNormal:                  optionalBoolPointer(d, "analytics_normal"),
		SSHHostKeyVerification:           optionalStringPointer(d, "ssh_host_key_verification"),
		SSHPostQuantumHostKeyEnabled:     optionalBoolPointer(d, "ssh_post_quantum_host_key_enabled"),
		PostQuantumOnlyClients:           optionalStringSetPointer(d, "post_quantum_only_clients"),
		PostQuantumOnlyTargets:           optionalStringSetPointer(d, "post_quantum_only_targets"),
		PostQuantumOnlyServices:          optionalStringSetPointer(d, "post_quantum_only_services"),
		WebAuthMaxAgeSeconds:             optionalInt64Pointer(d, "web_auth_max_age_seconds"),
		WebApprovalGracePeriodSeconds:    optionalInt64Pointer(d, "web_approval_grace_period_seconds"),
		AdminApprovalTimeoutSeconds:      optionalInt64Pointer(d, "admin_approval_timeout_seconds"),
		AdminApprovalGracePeriodSeconds:  optionalInt64Pointer(d, "admin_approval_grace_period_seconds"),
		RecordingsEnable:                 optionalBoolPointer(d, "recordings_enable"),
		RecordingsStorage:                expandRecordingsStorage(d),
	}

	if passwordLoginMode := optionalStringPointer(d, "password_login_mode"); passwordLoginMode != nil {
		req.PasswordLoginMode = passwordLoginMode
	}

	return req
}

// expandDefaultCredentialPolicy sends the policy only when it is configured:
// the update is partial, and an unconfigured block must not wipe the stored one.
func expandDefaultCredentialPolicy(d *schema.ResourceData) *client.UserRequireCredentialsPolicy {
	if !configuredValueExists(d, "default_credential_policy") {
		return nil
	}

	return expandCredentialPolicy(d.Get("default_credential_policy").([]any))
}

func flattenRecordingsStorage(d *schema.ResourceData, cfg client.RecordingsStorageConfig) []any {
	switch cfg.Kind {
	case "Disk":
		return []any{
			map[string]any{
				"disk": []any{
					map[string]any{"path": stringValue(cfg.Path)},
				},
			},
		}
	case "S3":
		s3 := map[string]any{
			"bucket":     stringValue(cfg.Bucket),
			"region":     stringValue(cfg.Region),
			"endpoint":   stringValue(cfg.Endpoint),
			"path_style": boolValue(cfg.PathStyle),
			"prefix":     stringValue(cfg.Prefix),

			"scratch_path":           stringValue(cfg.ScratchPath),
			"serve_through_warpgate": boolValue(cfg.ServeThroughWarpgate),
		}

		if cfg.Credentials != nil {
			switch cfg.Credentials.Mode {
			case "Static":
				s3["static_credentials"] = []any{
					map[string]any{
						"access_key_id": stringValue(cfg.Credentials.AccessKeyID),
						// The API redacts the secret, so echoing the response
						// would wipe it from state on every read.
						"secret_access_key": d.Get("recordings_storage.0.s3.0.static_credentials.0.secret_access_key"),
					},
				}
			case "Auto":
				s3["auto_credentials"] = []any{map[string]any{}}
			}
		}

		return []any{map[string]any{"s3": []any{s3}}}
	case "Azure":
		azure := map[string]any{
			"account":   stringValue(cfg.Account),
			"container": stringValue(cfg.Container),
			"endpoint":  stringValue(cfg.Endpoint),
			"prefix":    stringValue(cfg.Prefix),

			"scratch_path":           stringValue(cfg.ScratchPath),
			"serve_through_warpgate": boolValue(cfg.ServeThroughWarpgate),
		}

		if cfg.Credentials != nil {
			switch cfg.Credentials.Mode {
			case "ManagedIdentity":
				azure["managed_identity"] = []any{
					map[string]any{"client_id": stringValue(cfg.Credentials.ClientID)},
				}
			case "WorkloadIdentity":
				azure["workload_identity"] = []any{map[string]any{}}
			case "ServicePrincipal":
				azure["service_principal"] = []any{
					map[string]any{
						"tenant_id": stringValue(cfg.Credentials.TenantID),
						"client_id": stringValue(cfg.Credentials.ClientID),
						// Redacted by the API, like the S3 secret above.
						"client_secret": d.Get("recordings_storage.0.azure.0.service_principal.0.client_secret"),
					},
				}
			case "DeveloperTools":
				azure["developer_tools"] = []any{map[string]any{}}
			}
		}

		return []any{map[string]any{"azure": []any{azure}}}
	default:
		return nil
	}
}

func expandRecordingsStorage(d *schema.ResourceData) *client.RecordingsStorageConfig {
	if !configuredValueExists(d, "recordings_storage") {
		return nil
	}

	raw := d.Get("recordings_storage").([]any)
	if len(raw) == 0 || raw[0] == nil {
		return nil
	}

	return buildRecordingsStorage(raw[0].(map[string]any))
}

func buildRecordingsStorage(storage map[string]any) *client.RecordingsStorageConfig {
	if disk, ok := firstBlock(storage, "disk"); ok {
		path := blockString(disk, "path")

		return &client.RecordingsStorageConfig{Kind: "Disk", Path: &path}
	}

	if azure, ok := firstBlock(storage, "azure"); ok {
		return buildAzureRecordingsStorage(azure)
	}

	s3, ok := firstBlock(storage, "s3")
	if !ok {
		return nil
	}

	bucket := blockString(s3, "bucket")
	region := blockString(s3, "region")
	pathStyle := blockBool(s3, "path_style")
	prefix := blockString(s3, "prefix")

	cfg := &client.RecordingsStorageConfig{
		Kind:      "S3",
		Bucket:    &bucket,
		Region:    &region,
		PathStyle: &pathStyle,
		Prefix:    &prefix,
	}

	setObjectStorageOptions(cfg, s3)

	if static, ok := firstBlock(s3, "static_credentials"); ok {
		accessKeyID := blockString(static, "access_key_id")

		cfg.Credentials = &client.RecordingsStorageCredentials{Mode: "Static", AccessKeyID: &accessKeyID}
		// Omitting the secret tells Warpgate to keep the one it already has.
		if secret := blockString(static, "secret_access_key"); secret != "" {
			cfg.Credentials.SecretAccessKey = &secret
		}
	} else if hasBlock(s3, "auto_credentials") {
		cfg.Credentials = &client.RecordingsStorageCredentials{Mode: "Auto"}
	}

	return cfg
}

func buildAzureRecordingsStorage(azure map[string]any) *client.RecordingsStorageConfig {
	account := blockString(azure, "account")
	container := blockString(azure, "container")
	prefix := blockString(azure, "prefix")

	cfg := &client.RecordingsStorageConfig{
		Kind:      "Azure",
		Account:   &account,
		Container: &container,
		Prefix:    &prefix,
	}

	setObjectStorageOptions(cfg, azure)

	if principal, ok := firstBlock(azure, "service_principal"); ok {
		tenantID := blockString(principal, "tenant_id")
		clientID := blockString(principal, "client_id")

		// The API requires the field; a blank one keeps the secret Warpgate already has.
		secret := blockString(principal, "client_secret")

		cfg.Credentials = &client.RecordingsStorageCredentials{Mode: "ServicePrincipal", TenantID: &tenantID, ClientID: &clientID, ClientSecret: &secret}
	} else if hasBlock(azure, "managed_identity") {
		cfg.Credentials = &client.RecordingsStorageCredentials{Mode: "ManagedIdentity"}
		// A block with nothing set arrives as nil rather than as an empty map
		if identity, ok := firstBlock(azure, "managed_identity"); ok {
			if clientID := blockString(identity, "client_id"); clientID != "" {
				cfg.Credentials.ClientID = &clientID
			}
		}
	} else if hasBlock(azure, "workload_identity") {
		cfg.Credentials = &client.RecordingsStorageCredentials{Mode: "WorkloadIdentity"}
	} else if hasBlock(azure, "developer_tools") {
		cfg.Credentials = &client.RecordingsStorageCredentials{Mode: "DeveloperTools"}
	}

	return cfg
}

// setObjectStorageOptions fills the options the s3 and azure blocks share.
func setObjectStorageOptions(cfg *client.RecordingsStorageConfig, block map[string]any) {
	if endpoint := blockString(block, "endpoint"); endpoint != "" {
		cfg.Endpoint = &endpoint
	}

	if scratchPath := blockString(block, "scratch_path"); scratchPath != "" {
		cfg.ScratchPath = &scratchPath
	}

	serveThroughWarpgate := blockBool(block, "serve_through_warpgate")
	cfg.ServeThroughWarpgate = &serveThroughWarpgate
}

// hasBlock reports whether a MaxItems:1 nested block is present, including one
// with nothing set in it.
func hasBlock(m map[string]any, key string) bool {
	items, ok := m[key].([]any)

	return ok && len(items) > 0
}

// firstBlock returns the single element of a MaxItems:1 nested block.
func firstBlock(m map[string]any, key string) (map[string]any, bool) {
	items, ok := m[key].([]any)
	if !ok || len(items) == 0 || items[0] == nil {
		return nil, false
	}

	block, ok := items[0].(map[string]any)

	return block, ok
}

func blockString(m map[string]any, key string) string {
	v, _ := m[key].(string)

	return v
}

func blockBool(m map[string]any, key string) bool {
	v, _ := m[key].(bool)

	return v
}

func stringValue(v *string) string {
	if v == nil {
		return ""
	}

	return *v
}

func boolValue(v *bool) bool {
	return v != nil && *v
}

func flattenPasswordPolicy(policy client.PasswordPolicy) []any {
	return []any{
		map[string]any{
			"min_length":        policy.MinLength,
			"require_uppercase": policy.RequireUppercase,
			"require_lowercase": policy.RequireLowercase,
			"require_digits":    policy.RequireDigits,
			"require_special":   policy.RequireSpecial,
		},
	}
}

func expandPasswordPolicy(d *schema.ResourceData) *client.PasswordPolicy {
	if !configuredValueExists(d, "password_policy") {
		return nil
	}

	rawPolicies := d.Get("password_policy").([]any)
	if len(rawPolicies) == 0 || rawPolicies[0] == nil {
		return nil
	}

	rawPolicy := rawPolicies[0].(map[string]any)

	return &client.PasswordPolicy{
		MinLength:        rawPolicy["min_length"].(int),
		RequireUppercase: rawPolicy["require_uppercase"].(bool),
		RequireLowercase: rawPolicy["require_lowercase"].(bool),
		RequireDigits:    rawPolicy["require_digits"].(bool),
		RequireSpecial:   rawPolicy["require_special"].(bool),
	}
}

// resourceParametersDelete handles the deletion of Warpgate parameters
func resourceParametersDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	var diags diag.Diagnostics

	// For a global parameters resource, we don't actually delete it from the API.
	d.SetId("")

	return diags
}
