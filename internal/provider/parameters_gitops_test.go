package provider

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

func TestGitopsUpdateEncodesAbsentNullAndValue(t *testing.T) {
	body, err := json.Marshal(client.ParametersUpdateRequest{
		GitopsSource:              client.Null[client.GitopsSource](),
		GitopsSyncIntervalSeconds: client.Value(int64(300)),
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`"gitops_source":null`, `"gitops_sync_interval_seconds":300`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("expected %s in %s", want, body)
		}
	}
	// Left out keeps the stored value, so an untouched field must not be sent as null
	for _, absent := range []string{"gitops_webhook_secret", "gitops_prune", "gitops_sync_on_startup"} {
		if strings.Contains(string(body), absent) {
			t.Errorf("expected no %s in %s", absent, body)
		}
	}
}

func TestExpandGitopsParametersFromConfiguration(t *testing.T) {
	d := resourceDataWithConfig(t, resourceParameters(), nil, map[string]any{
		"allow_own_credential_management": true,
		"gitops_source": []any{map[string]any{
			"git": []any{map[string]any{
				"url":       "https://git.example.com/infra.git",
				"reference": "main",
				"password":  "secret://vault/kv/git#token",
				"path":      "warpgate",
			}},
		}},
		"gitops_sync_interval_seconds": 300,
		"gitops_prune":                 false,
	})

	req := &client.ParametersUpdateRequest{}
	expandGitopsParameters(d, req)

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"gitops_source":{"kind":"Git","path":"warpgate","url":"https://git.example.com/infra.git","reference":"main","password":"secret://vault/kv/git#token"}`,
		`"gitops_sync_interval_seconds":300`,
		`"gitops_prune":false`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("expected %s in %s", want, body)
		}
	}
	for _, absent := range []string{"gitops_webhook_secret", "gitops_sync_on_startup"} {
		if strings.Contains(string(body), absent) {
			t.Errorf("expected no %s in %s", absent, body)
		}
	}
}

func TestExpandGitopsParametersUnconfiguredSendsNothing(t *testing.T) {
	d := resourceDataWithConfig(t, resourceParameters(), nil, map[string]any{
		"allow_own_credential_management": true,
	})

	req := &client.ParametersUpdateRequest{}
	expandGitopsParameters(d, req)

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "gitops") {
		t.Fatalf("expected no gitops field, got %s", body)
	}
}

func TestExpandGitopsParametersRemovedSendsNull(t *testing.T) {
	d := resourceDataWithConfig(t, resourceParameters(), map[string]string{
		"id":                               "parameters",
		"allow_own_credential_management":  "true",
		"gitops_source.#":                  "1",
		"gitops_source.0.directory.#":      "1",
		"gitops_source.0.directory.0.path": "/srv/resources",
		"gitops_source.0.git.#":            "0",
		"gitops_sync_interval_seconds":     "300",
		"gitops_webhook_secret":            "0123456789abcdef",
		"gitops_prune":                     "true",
	}, map[string]any{
		"allow_own_credential_management": true,
	})

	req := &client.ParametersUpdateRequest{}
	expandGitopsParameters(d, req)

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"gitops_source":null`, `"gitops_sync_interval_seconds":null`, `"gitops_webhook_secret":null`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("expected %s in %s", want, body)
		}
	}
	// Optional and computed: removing it keeps what Warpgate has
	if strings.Contains(string(body), "gitops_prune") {
		t.Errorf("expected no gitops_prune in %s", body)
	}
}

func TestFlattenGitopsSourceKeepsInlinePassword(t *testing.T) {
	git := &client.GitopsSource{Kind: "Git", URL: "https://git.example.com/a.git", Reference: "main"}

	got := flattenGitopsSource(git, true, "from-state")
	password := got[0].(map[string]any)["git"].([]any)[0].(map[string]any)["password"]
	if password != "from-state" {
		t.Fatalf("expected the configured password to be kept, got %v", password)
	}

	// Gone from Warpgate: the blank shows as drift
	got = flattenGitopsSource(git, false, "from-state")
	if password := got[0].(map[string]any)["git"].([]any)[0].(map[string]any)["password"]; password != "" {
		t.Fatalf("expected a blank password, got %v", password)
	}

	git.Password = "secret://vault/kv/git#token"
	got = flattenGitopsSource(git, false, "from-state")
	if password := got[0].(map[string]any)["git"].([]any)[0].(map[string]any)["password"]; password != git.Password {
		t.Fatalf("expected the reference Warpgate returns, got %v", password)
	}
}

func TestFlattenGitopsSourceDirectoryAndNone(t *testing.T) {
	got := flattenGitopsSource(&client.GitopsSource{Kind: "Directory", Path: "/etc/warpgate/resources"}, false, "")
	if path := got[0].(map[string]any)["directory"].([]any)[0].(map[string]any)["path"]; path != "/etc/warpgate/resources" {
		t.Fatalf("unexpected directory path %v", path)
	}

	if got := flattenGitopsSource(nil, false, ""); got != nil {
		t.Fatalf("expected no block without a source, got %v", got)
	}
}

func TestValidateGitopsSource(t *testing.T) {
	for name, tc := range map[string]struct {
		source map[string]any
		valid  bool
	}{
		"directory":         {map[string]any{"directory": []any{map[string]any{"path": "/srv/resources"}}}, true},
		"git":               {map[string]any{"git": []any{map[string]any{"url": "https://git.example.com/a.git", "reference": "main"}}}, true},
		"both kinds":        {map[string]any{"directory": []any{map[string]any{"path": "/srv"}}, "git": []any{map[string]any{"url": "https://git.example.com/a.git", "reference": "main"}}}, false},
		"credentials inurl": {map[string]any{"git": []any{map[string]any{"url": "https://bot:pw@git.example.com/a.git", "reference": "main"}}}, false},
		"http":              {map[string]any{"git": []any{map[string]any{"url": "http://git.example.com/a.git", "reference": "main"}}}, false},
		"path escapes":      {map[string]any{"git": []any{map[string]any{"url": "https://git.example.com/a.git", "reference": "main", "path": "../etc"}}}, false},
	} {
		diags := resourceParameters().Validate(terraform.NewResourceConfigRaw(map[string]any{
			"allow_own_credential_management": true,
			"gitops_source":                   []any{tc.source},
		}))
		if diags.HasError() == tc.valid {
			t.Errorf("%s: expected valid=%v, got %+v", name, tc.valid, diags)
		}
	}
}
