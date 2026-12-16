package provider

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

// The settings Warpgate 0.32 added. warpgate_parameters is a singleton: the
// last step puts back the values a fresh instance starts with.

const testAccParametersPostQuantum = `
resource "warpgate_parameters" "test" {
  allow_own_credential_management = true

  post_quantum_only_clients             = ["Ssh"]
  ssh_post_quantum_host_key_enabled     = true
  lp_preauth_max_connections            = 128
  lp_preauth_max_connections_per_source = 16
  lp_preauth_timeout_seconds            = 60
}
`

const testAccParametersPostQuantumCleared = `
resource "warpgate_parameters" "test" {
  allow_own_credential_management = true

  post_quantum_only_clients             = []
  ssh_post_quantum_host_key_enabled     = false
  lp_preauth_max_connections            = 256
  lp_preauth_max_connections_per_source = 32
  lp_preauth_timeout_seconds            = 120
}
`

const testAccParametersPostQuantumUnset = `
resource "warpgate_parameters" "test" {
  allow_own_credential_management = true
}
`

func TestAccParametersPostQuantum(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccParametersPostQuantum,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_parameters.test", "post_quantum_only_clients.#", "1"),
					resource.TestCheckTypeSetElemAttr("warpgate_parameters.test", "post_quantum_only_clients.*", "Ssh"),
					resource.TestCheckResourceAttr("warpgate_parameters.test", "ssh_post_quantum_host_key_enabled", "true"),
					resource.TestCheckResourceAttr("warpgate_parameters.test", "lp_preauth_max_connections", "128"),
					testAccCheckParameters(t, func(p *client.ParameterValues) error {
						if !slices.Equal(p.PostQuantumOnlyClients, []string{"Ssh"}) {
							return fmt.Errorf("expected post_quantum_only_clients [Ssh], got %v", p.PostQuantumOnlyClients)
						}
						if !p.SSHPostQuantumHostKeyEnabled {
							return fmt.Errorf("expected the post-quantum host key to be enabled")
						}
						if p.LPPreauthMaxConnections != 128 || p.LPPreauthMaxConnectionsPerSource != 16 || p.LPPreauthTimeoutSeconds != 60 {
							return fmt.Errorf("unexpected preauth limits %d/%d/%d", p.LPPreauthMaxConnections, p.LPPreauthMaxConnectionsPerSource, p.LPPreauthTimeoutSeconds)
						}
						return nil
					}),
				),
			},
			// An empty set must reach Warpgate and clear the policy.
			{
				Config: testAccParametersPostQuantumCleared,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_parameters.test", "post_quantum_only_clients.#", "0"),
					testAccCheckParameters(t, func(p *client.ParameterValues) error {
						if len(p.PostQuantumOnlyClients) != 0 {
							return fmt.Errorf("expected an empty post_quantum_only_clients, got %v", p.PostQuantumOnlyClients)
						}
						return nil
					}),
				),
			},
			// Leaving the attributes out keeps the stored values: no change.
			{
				Config:   testAccParametersPostQuantumUnset,
				PlanOnly: true,
			},
		},
	})
}

const testAccTargetSSHCryptoLevel = `
resource "warpgate_target" "ssh" {
  name        = "acctest-ssh-crypto"
  description = "%s"

  ssh_options {
    host     = "ssh.example.com"
    port     = 22
    username = "root"
    %s
    password_auth {
      password = "AccTestPassword123!"
    }
  }
}
`

func testAccTargetSSHCryptoLevelConfig(description, setting string) string {
	return fmt.Sprintf(testAccTargetSSHCryptoLevel, description, setting)
}

func TestAccTargetSSHCryptoLevel(t *testing.T) {
	resourceName := "warpgate_target.ssh"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		CheckDestroy:      testAccCheckTargetDestroyed(t, resourceName),
		Steps: []resource.TestStep{
			{
				Config: testAccTargetSSHCryptoLevelConfig("one", `crypto_level = "PostQuantumOnly"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "ssh_options.0.crypto_level", "PostQuantumOnly"),
					resource.TestCheckResourceAttr(resourceName, "ssh_options.0.allow_insecure_algos", "false"),
					testAccCheckTargetCryptoLevel(t, resourceName, "", "PostQuantumOnly"),
				),
			},
			// An update that leaves the level out keeps it: a level set outside
			// Terraform takes the same path.
			{
				Config: testAccTargetSSHCryptoLevelConfig("two", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", "two"),
					testAccCheckTargetCryptoLevel(t, resourceName, "", "PostQuantumOnly"),
				),
			},
			{
				Config: testAccTargetSSHCryptoLevelConfig("three", `allow_insecure_algos = true`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "ssh_options.0.crypto_level", "AllowLegacy"),
					testAccCheckTargetCryptoLevel(t, resourceName, "", "AllowLegacy"),
				),
			},
			{
				Config: testAccTargetSSHCryptoLevelConfig("four", `allow_insecure_algos = false`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "ssh_options.0.crypto_level", "Modern"),
					testAccCheckTargetCryptoLevel(t, resourceName, "", "Modern"),
				),
			},
		},
	})
}

const testAccTargetHTTPCryptoLevel = `
resource "warpgate_target" "http" {
  name        = "acctest-http-crypto"
  description = "%s"

  http_options {
    url = "https://www.example.com"
    tls {
      mode   = "Required"
      verify = true
      %s
    }
  }
}
`

func TestAccTargetTLSCryptoLevel(t *testing.T) {
	resourceName := "warpgate_target.http"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		CheckDestroy:      testAccCheckTargetDestroyed(t, resourceName),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccTargetHTTPCryptoLevel, "one", `crypto_level = "PostQuantumOnly"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "http_options.0.tls.0.crypto_level", "PostQuantumOnly"),
					testAccCheckTargetCryptoLevel(t, resourceName, "tls", "PostQuantumOnly"),
				),
			},
			{
				Config: fmt.Sprintf(testAccTargetHTTPCryptoLevel, "two", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", "two"),
					testAccCheckTargetCryptoLevel(t, resourceName, "tls", "PostQuantumOnly"),
				),
			},
			{
				Config: fmt.Sprintf(testAccTargetHTTPCryptoLevel, "three", `crypto_level = "Normal"`),
				Check:  testAccCheckTargetCryptoLevel(t, resourceName, "tls", "Normal"),
			},
		},
	})
}

// testAccCheckParameters asserts against the parameters Warpgate stored.
func testAccCheckParameters(t *testing.T, check func(*client.ParameterValues) error) resource.TestCheckFunc {
	t.Helper()

	return func(*terraform.State) error {
		params, err := testAccClient(t).GetParameters(context.Background())
		if err != nil {
			return fmt.Errorf("failed to read parameters: %w", err)
		}

		return check(params)
	}
}

// testAccCheckTargetCryptoLevel asserts the crypto_level Warpgate stored for the
// target, in its options or in the options' block named block.
func testAccCheckTargetCryptoLevel(t *testing.T, resourceName, block, want string) resource.TestCheckFunc {
	t.Helper()

	return testAccCheckTargetOptions(t, resourceName, func(_ *testing.T, options map[string]any) error {
		if block != "" {
			nested, ok := options[block].(map[string]any)
			if !ok {
				return fmt.Errorf("expected a %s object in the target options, got %v", block, options[block])
			}
			options = nested
		}

		if got := options["crypto_level"]; got != want {
			return fmt.Errorf("expected crypto_level %q, got %v", want, got)
		}

		return nil
	})
}
