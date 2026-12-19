package provider

import (
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

const (
	gitopsSourceKey         = "gitops_source"
	gitopsSyncIntervalKey   = "gitops_sync_interval_seconds"
	gitopsWebhookSecretKey  = "gitops_webhook_secret"
	gitopsGitPasswordKey    = "gitops_source.0.git.0.password"
	gitopsSyncOnStartupKey  = "gitops_sync_on_startup"
	gitopsPruneKey          = "gitops_prune"
	gitopsSourceDirectory   = "gitops_source.0.directory"
	gitopsSourceGit         = "gitops_source.0.git"
	gitopsUnmanagedBehavior = " Leaving it out of the configuration leaves the value in Warpgate alone; removing it once set here clears it."
)

var gitopsSourceKinds = []string{gitopsSourceDirectory, gitopsSourceGit}

// gitopsParameterSchema holds the GitOps settings of warpgate_parameters (Warpgate 0.31+).
// gitops_source, gitops_sync_interval_seconds and gitops_webhook_secret are
// not computed: Terraform only follows them once configured, so removing one
// from the configuration can send the null that turns it off.
func gitopsParameterSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		gitopsSourceKey: {
			Type:        schema.TypeList,
			Optional:    true,
			MaxItems:    1,
			Description: "Where the GitOps provider reads resource files from." + gitopsUnmanagedBehavior,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"directory": {
						Type:         schema.TypeList,
						Optional:     true,
						MaxItems:     1,
						ExactlyOneOf: gitopsSourceKinds,
						Description:  "A directory on the Warpgate node, such as a mounted ConfigMap or git-sync volume. In a cluster every node must see the same files.",
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"path": {
									Type:         schema.TypeString,
									Required:     true,
									ValidateFunc: validation.StringLenBetween(1, 4096),
									Description:  "Directory holding the resource files",
								},
							},
						},
					},
					"git": {
						Type:         schema.TypeList,
						Optional:     true,
						MaxItems:     1,
						ExactlyOneOf: gitopsSourceKinds,
						Description:  "A Git repository Warpgate clones over HTTPS",
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"url": {
									Type:     schema.TypeString,
									Required: true,
									ValidateFunc: validation.All(
										validation.StringLenBetween(1, 2048),
										validation.StringMatch(regexp.MustCompile(`^(https|file)://[^@/]*(/.*)?$`), "must be an https:// URL without credentials"),
									),
									Description: "Repository URL, `https://` without credentials",
								},
								"reference": {
									Type:         schema.TypeString,
									Required:     true,
									ValidateFunc: validation.StringLenBetween(1, 255),
									Description:  "Branch, tag, full ref name or commit",
								},
								"username": {
									Type:         schema.TypeString,
									Optional:     true,
									ValidateFunc: validation.StringLenBetween(1, 255),
									Description:  "Username sent with the password. Without it, the password is sent as user `git`.",
								},
								"password": {
									Type:        schema.TypeString,
									Optional:    true,
									Sensitive:   true,
									Description: "Password or access token, inline or a `secret://` reference. Warpgate never returns an inline value, so it is carried over from configuration on read. Removing it keeps the stored one while `url` stays the same.",
								},
								"path": {
									Type:     schema.TypeString,
									Optional: true,
									ValidateFunc: validation.All(
										validation.StringLenBetween(1, 4096),
										validation.StringMatch(regexp.MustCompile(`^[^/\\.][^/\\]*(/[^/\\.][^/\\]*)*$`), "must be relative, with no segment starting with a dot"),
									),
									Description: "Directory inside the repository that holds the files. Empty means the root.",
								},
							},
						},
					},
				},
			},
		},
		gitopsSyncIntervalKey: {
			Type:             schema.TypeInt,
			Optional:         true,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IntAtLeast(1)),
			Description:      "Seconds between syncs, checked every 15 seconds. Unset syncs at startup and on request only." + gitopsUnmanagedBehavior,
		},
		gitopsSyncOnStartupKey: optionalComputedBoolParameter("Sync when Warpgate starts."),
		gitopsWebhookSecretKey: {
			Type:         schema.TypeString,
			Optional:     true,
			Sensitive:    true,
			ValidateFunc: validation.StringLenBetween(16, 255),
			Description:  "Secret that authenticates pushes to `/@warpgate/api/gitops/webhook`, sent as `X-Hub-Signature-256` or `X-Gitlab-Token`. Write-only: carried over from configuration on read. Unset turns the webhook off." + gitopsUnmanagedBehavior,
		},
		gitopsPruneKey: optionalComputedBoolParameter("Delete objects the GitOps provider created once they are removed from the resource files."),
	}
}

// setGitopsParameters reads the GitOps settings into state, touching the
// non-computed ones only when the state already follows them.
func setGitopsParameters(d *schema.ResourceData, params *client.ParameterValues) error {
	if managed, ok := d.Get(gitopsSourceKey).([]any); ok && len(managed) > 0 {
		if err := d.Set(gitopsSourceKey, flattenGitopsSource(params.GitopsSource, params.GitopsGitPasswordSet, d.Get(gitopsGitPasswordKey).(string))); err != nil {
			return fmt.Errorf("failed to set %s: %w", gitopsSourceKey, err)
		}
	}

	if d.Get(gitopsSyncIntervalKey).(int) != 0 {
		interval := 0
		if params.GitopsSyncIntervalSeconds != nil {
			interval = int(*params.GitopsSyncIntervalSeconds)
		}
		if err := d.Set(gitopsSyncIntervalKey, interval); err != nil {
			return fmt.Errorf("failed to set %s: %w", gitopsSyncIntervalKey, err)
		}
	}

	// The secret is never returned: only a secret removed in Warpgate shows as drift
	if d.Get(gitopsWebhookSecretKey).(string) != "" && !params.GitopsWebhookSecretSet {
		if err := d.Set(gitopsWebhookSecretKey, ""); err != nil {
			return fmt.Errorf("failed to set %s: %w", gitopsWebhookSecretKey, err)
		}
	}

	for key, value := range map[string]bool{
		gitopsSyncOnStartupKey: params.GitopsSyncOnStartup,
		gitopsPruneKey:         params.GitopsPrune,
	} {
		if err := d.Set(key, value); err != nil {
			return fmt.Errorf("failed to set %s: %w", key, err)
		}
	}

	return nil
}

func flattenGitopsSource(source *client.GitopsSource, passwordSet bool, statePassword string) []any {
	if source == nil {
		return nil
	}

	switch source.Kind {
	case "Directory":
		return []any{map[string]any{
			"directory": []any{map[string]any{"path": source.Path}},
		}}
	case "Git":
		password := source.Password
		if password == "" && passwordSet {
			password = statePassword
		}
		return []any{map[string]any{
			"git": []any{map[string]any{
				"url":       source.URL,
				"reference": source.Reference,
				"username":  source.Username,
				"password":  password,
				"path":      source.Path,
			}},
		}}
	default:
		return nil
	}
}

// expandGitopsParameters sends what is configured, null for what was
// configured and has been removed, and leaves the rest out.
func expandGitopsParameters(d *schema.ResourceData, req *client.ParametersUpdateRequest) {
	if source := expandGitopsSource(d.Get(gitopsSourceKey).([]any)); source != nil {
		req.GitopsSource = client.Value(*source)
	} else if d.HasChange(gitopsSourceKey) {
		req.GitopsSource = client.Null[client.GitopsSource]()
	}

	if interval := d.Get(gitopsSyncIntervalKey).(int); interval != 0 {
		req.GitopsSyncIntervalSeconds = client.Value(int64(interval))
	} else if d.HasChange(gitopsSyncIntervalKey) {
		req.GitopsSyncIntervalSeconds = client.Null[int64]()
	}

	if secret := d.Get(gitopsWebhookSecretKey).(string); secret != "" {
		req.GitopsWebhookSecret = client.Value(secret)
	} else if d.HasChange(gitopsWebhookSecretKey) {
		req.GitopsWebhookSecret = client.Null[string]()
	}

	req.GitopsSyncOnStartup = optionalBoolPointer(d, gitopsSyncOnStartupKey)
	req.GitopsPrune = optionalBoolPointer(d, gitopsPruneKey)
}

func expandGitopsSource(raw []any) *client.GitopsSource {
	if len(raw) == 0 || raw[0] == nil {
		return nil
	}
	source := raw[0].(map[string]any)

	if directory, ok := firstBlock(source, "directory"); ok {
		return &client.GitopsSource{Kind: "Directory", Path: blockString(directory, "path")}
	}

	if git, ok := firstBlock(source, "git"); ok {
		return &client.GitopsSource{
			Kind:      "Git",
			URL:       blockString(git, "url"),
			Reference: blockString(git, "reference"),
			Username:  blockString(git, "username"),
			Password:  blockString(git, "password"),
			Path:      blockString(git, "path"),
		}
	}

	return nil
}
