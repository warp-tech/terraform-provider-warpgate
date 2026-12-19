package provider

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const testAccParametersGitopsGit = `
resource "warpgate_parameters" "test" {
  allow_own_credential_management = true

  gitops_source {
    git {
      url       = "https://git.example.invalid/infra.git"
      reference = "main"
      username  = "warpgate"
      password  = "acctest-git-token"
      path      = "warpgate"
    }
  }
  gitops_sync_interval_seconds = 3600
  gitops_sync_on_startup       = false
  gitops_webhook_secret        = "acctest-webhook-secret"
  gitops_prune                 = true
}
`

const testAccParametersGitopsDirectory = `
resource "warpgate_parameters" "test" {
  allow_own_credential_management = true

  gitops_source {
    directory {
      path = "/tmp/warpgate-acctest-gitops-resources"
    }
  }
  gitops_sync_on_startup = false
  gitops_prune           = true
}
`

const testAccParametersGitopsOff = `
resource "warpgate_parameters" "test" {
  allow_own_credential_management = true

  gitops_sync_on_startup = true
  gitops_prune           = false
}
`

// The Git URL never resolves and the interval is an hour, so no sync runs
// while the source is set.
func TestAccParametersGitops(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			t.Cleanup(func() {
				testAccAdminAPI(t, http.MethodPut, "/parameters", map[string]any{"gitops_source": nil})
			})
		},
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccParametersGitopsGit,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_parameters.test", "gitops_source.0.git.0.password", "acctest-git-token"),
					resource.TestCheckResourceAttr("warpgate_parameters.test", "gitops_sync_interval_seconds", "3600"),
					testAccCheckGitops(t, func(t *testing.T, params gitopsParameters) error {
						if params.kind != "Git" || params.url != "https://git.example.invalid/infra.git" || params.path != "warpgate" {
							return fmt.Errorf("unexpected Git source in Warpgate: %+v", params)
						}
						if !params.passwordSet || !params.webhookSecretSet {
							return fmt.Errorf("expected the password and webhook secret to be stored: %+v", params)
						}
						if params.interval != 3600 || params.syncOnStartup || !params.prune {
							return fmt.Errorf("unexpected sync settings in Warpgate: %+v", params)
						}
						return nil
					}),
				),
			},
			{
				// Dropping the interval and the webhook secret clears them in Warpgate
				Config: testAccParametersGitopsDirectory,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_parameters.test", "gitops_source.0.directory.0.path", "/tmp/warpgate-acctest-gitops-resources"),
					resource.TestCheckResourceAttr("warpgate_parameters.test", "gitops_source.0.git.#", "0"),
					testAccCheckGitops(t, func(t *testing.T, params gitopsParameters) error {
						if params.kind != "Directory" || params.path != "/tmp/warpgate-acctest-gitops-resources" {
							return fmt.Errorf("unexpected Directory source in Warpgate: %+v", params)
						}
						if params.interval != 0 || params.webhookSecretSet {
							return fmt.Errorf("expected no interval and no webhook secret in Warpgate: %+v", params)
						}
						return nil
					}),
				),
			},
			{
				Config: testAccParametersGitopsOff,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_parameters.test", "gitops_source.#", "0"),
					testAccCheckGitops(t, func(t *testing.T, params gitopsParameters) error {
						if params.kind != "" {
							return fmt.Errorf("expected GitOps to be off in Warpgate, got a %s source", params.kind)
						}
						if !params.syncOnStartup || params.prune {
							return fmt.Errorf("unexpected sync settings in Warpgate: %+v", params)
						}
						return nil
					}),
				),
			},
			{
				// A source set outside Terraform is left alone while the configuration leaves it out
				PreConfig: func() {
					testAccAdminAPI(t, http.MethodPut, "/parameters", map[string]any{
						"gitops_source": map[string]any{"kind": "Directory", "path": "/tmp/warpgate-acctest-outside"},
					})
				},
				Config: testAccParametersGitopsOff,
				Check: testAccCheckGitops(t, func(t *testing.T, params gitopsParameters) error {
					if params.kind != "Directory" || params.path != "/tmp/warpgate-acctest-outside" {
						return fmt.Errorf("expected the source set outside Terraform to remain, got %+v", params)
					}
					return nil
				}),
			},
		},
	})
}

type gitopsParameters struct {
	kind, url, path               string
	interval                      int64
	passwordSet, webhookSecretSet bool
	syncOnStartup, prune          bool
}

func testAccCheckGitops(t *testing.T, check func(*testing.T, gitopsParameters) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		params := testAccParameters(t)
		got := gitopsParameters{
			passwordSet:      params.GitopsGitPasswordSet,
			webhookSecretSet: params.GitopsWebhookSecretSet,
			syncOnStartup:    params.GitopsSyncOnStartup,
			prune:            params.GitopsPrune,
		}
		if source := params.GitopsSource; source != nil {
			got.kind, got.url, got.path = source.Kind, source.URL, source.Path
		}
		if params.GitopsSyncIntervalSeconds != nil {
			got.interval = *params.GitopsSyncIntervalSeconds
		}
		return check(t, got)
	}
}

// Objects a sync creates report their owner and stay read-only for Terraform.
func TestAccGitopsManagedBy(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			t.Cleanup(func() { testAccGitopsPruneAll(t) })
		},
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig: func() { testAccGitopsSync(t, testAccGitopsResources(t), false) },
				Config: `
data "warpgate_target" "managed" {
  name = "acctest-gitops-web"
}

data "warpgate_role" "managed" {
  name = "acctest-gitops-role"
}

data "warpgate_ssh_key" "managed" {
  label = "acctest-gitops-key"
}

resource "warpgate_role" "manual" {
  name = "acctest-gitops-manual"
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.warpgate_target.managed", "managed_by", "GitOps"),
					resource.TestCheckResourceAttr("data.warpgate_role.managed", "managed_by", "GitOps"),
					resource.TestCheckResourceAttr("data.warpgate_ssh_key.managed", "managed_by", "GitOps"),
					resource.TestCheckResourceAttr("warpgate_role.manual", "managed_by", ""),
				),
			},
			{
				// Adopting a synced object into state shows who owns it
				ResourceName: "warpgate_target_group.managed",
				ImportState:  true,
				ImportStateIdFunc: func(*terraform.State) (string, error) {
					return testAccGitopsTargetGroupID(t), nil
				},
				Config: `resource "warpgate_target_group" "managed" { name = "acctest-gitops-group" }`,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if got := states[0].Attributes["managed_by"]; got != "GitOps" {
						return fmt.Errorf("expected managed_by GitOps, got %q", got)
					}
					return nil
				},
			},
		},
	})
}

func testAccGitopsResources(t *testing.T) string {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	privateKey, err := json.Marshal(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}

	return `apiVersion: warpgate/v1
kind: Role
metadata: {name: acctest-gitops-role}
spec: {}
---
apiVersion: warpgate/v1
kind: TargetGroup
metadata: {name: acctest-gitops-group}
spec: {}
---
apiVersion: warpgate/v1
kind: Target
metadata: {name: acctest-gitops-web}
spec:
  group: acctest-gitops-group
  roles: [acctest-gitops-role]
  options: {http: {url: "https://example.com"}}
---
apiVersion: warpgate/v1
kind: SshClientKey
metadata: {name: acctest-gitops-key}
spec:
  private_key: ` + string(privateKey) + "\n"
}

// testAccGitopsPruneAll deletes what the sync created: a sync of no documents
// with pruning on removes every object GitOps owns.
func testAccGitopsPruneAll(t *testing.T) {
	testAccAdminAPI(t, http.MethodPut, "/parameters", map[string]any{"gitops_prune": true})
	testAccGitopsSync(t, "", true)
	testAccAdminAPI(t, http.MethodPut, "/parameters", map[string]any{"gitops_prune": false})
}

func testAccGitopsSync(t *testing.T, yaml string, forcePrune bool) {
	t.Helper()

	var sync struct {
		Status string  `json:"status"`
		Error  *string `json:"error"`
	}
	body := testAccAdminAPI(t, http.MethodPost, "/gitops/sync", map[string]any{"yaml": yaml, "force_prune": forcePrune})
	if err := json.Unmarshal(body, &sync); err != nil {
		t.Fatalf("unexpected sync response %s: %v", body, err)
	}
	if sync.Error != nil {
		t.Fatalf("GitOps sync failed: %s", *sync.Error)
	}
}

func testAccGitopsTargetGroupID(t *testing.T) string {
	t.Helper()

	var groups []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(testAccAdminAPI(t, http.MethodGet, "/target-groups", nil), &groups); err != nil {
		t.Fatal(err)
	}
	for _, group := range groups {
		if group.Name == "acctest-gitops-group" {
			return group.ID
		}
	}
	t.Fatal("the synced target group is missing")
	return ""
}

// testAccAdminAPI calls an admin endpoint the provider has no client method for.
func testAccAdminAPI(t *testing.T, method, path string, payload any) []byte {
	t.Helper()

	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(encoded)
	}

	host := strings.TrimSuffix(os.Getenv("WARPGATE_HOST"), "/")
	if !strings.Contains(host, "/@warpgate/admin/api") {
		host += "/@warpgate/admin/api"
	}
	req, err := http.NewRequest(method, host+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Warpgate-Token", os.Getenv("WARPGATE_TOKEN"))
	req.Header.Set("Content-Type", "application/json")

	httpClient := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: os.Getenv("WARPGATE_INSECURE_SKIP_VERIFY") != ""}, //nolint:gosec // test instance with a self-signed certificate
	}}
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	result, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode >= 300 {
		t.Fatalf("%s %s: %s: %s", method, path, resp.Status, result)
	}
	return result
}

// gitops_manage is kept by Warpgate when left out, so removing it from the
// configuration must not revoke it.
func TestAccAdminRoleGitopsManage(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `resource "warpgate_admin_role" "r" {
  name          = "acctest-gitops-admins"
  gitops_manage = true
}`,
				Check: testAccCheckAdminRoleGitopsManage(t, "warpgate_admin_role.r", true),
			},
			{
				Config: `resource "warpgate_admin_role" "r" {
  name = "acctest-gitops-admins"
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_admin_role.r", "gitops_manage", "true"),
					testAccCheckAdminRoleGitopsManage(t, "warpgate_admin_role.r", true),
				),
			},
			{
				Config: `resource "warpgate_admin_role" "r" {
  name          = "acctest-gitops-admins"
  gitops_manage = false
}

data "warpgate_admin_role" "r" {
  id = warpgate_admin_role.r.id
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.warpgate_admin_role.r", "gitops_manage", "false"),
					testAccCheckAdminRoleGitopsManage(t, "warpgate_admin_role.r", false),
				),
			},
		},
	})
}

func testAccCheckAdminRoleGitopsManage(t *testing.T, resourceName string, want bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		role, err := testAccClient(t).GetAdminRole(context.Background(), s.RootModule().Resources[resourceName].Primary.ID)
		if err != nil {
			return err
		}
		if got := role.GitopsManage; got == nil || *got != want {
			return fmt.Errorf("expected gitops_manage %t in Warpgate, got %v", want, got)
		}
		return nil
	}
}
