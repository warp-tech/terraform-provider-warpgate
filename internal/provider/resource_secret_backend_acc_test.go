package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// Warpgate never returns a backend's login secrets and refuses to keep a stored
// one when the address moves, so these tests walk the update paths against a
// real instance rather than only checking state. The backends point at
// addresses nothing listens on: creating one does not contact it.

func testAccCheckSecretBackendDestroyed(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		c := testAccClient(t)

		for _, rs := range s.RootModule().Resources {
			if rs.Type != "warpgate_secret_backend" {
				continue
			}

			backend, err := c.GetSecretBackend(context.Background(), rs.Primary.ID)
			if err != nil {
				return err
			}
			if backend != nil {
				return fmt.Errorf("secret backend %s still exists", rs.Primary.ID)
			}
		}

		return nil
	}
}

func testAccSecretBackendVault(address, auth string, paths string) string {
	return fmt.Sprintf(`
resource "warpgate_secret_backend" "vault" {
  name            = "acctest-vault"
  type            = "vault"
  address         = %q
  namespace       = "team"
  tls_skip_verify = true
  allowed_paths   = %s

  %s
}
`, address, paths, auth)
}

const (
	testAccVaultTokenAuth    = `token_auth { token = "acctest-token" }`
	testAccVaultNoSecretAuth = `token_auth {}`
)

func TestAccSecretBackendVaultLifecycle(t *testing.T) {
	const addr = "https://vault.acctest.invalid:8200"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		CheckDestroy:      testAccCheckSecretBackendDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSecretBackendVault(addr, testAccVaultTokenAuth, `["kv/app", "ssh/sign/ops"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "type", "vault"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "namespace", "team"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "tls_skip_verify", "true"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "allowed_paths.#", "2"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "allowed_paths.1", "ssh/sign/ops"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "token_auth.0.token", "acctest-token"),
				),
			},
			{
				// Warpgate returns the token blank; a second plan must still be empty.
				Config:   testAccSecretBackendVault(addr, testAccVaultTokenAuth, `["kv/app", "ssh/sign/ops"]`),
				PlanOnly: true,
			},
			{
				// A blank secret keeps the stored one while the destination is unchanged.
				Config: testAccSecretBackendVault(addr, testAccVaultNoSecretAuth, `["kv/other"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "allowed_paths.#", "1"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "token_auth.0.token", ""),
				),
			},
			{
				Config:   testAccSecretBackendVault(addr, testAccVaultNoSecretAuth, `["kv/other"]`),
				PlanOnly: true,
			},
			{
				// Warpgate will not carry the stored secret to another address.
				Config:      testAccSecretBackendVault("https://elsewhere.acctest.invalid:8200", testAccVaultNoSecretAuth, `["kv/other"]`),
				ExpectError: regexp.MustCompile(`login secret is required`),
			},
			{
				Config: testAccSecretBackendVault("https://elsewhere.acctest.invalid:8200", testAccVaultTokenAuth, `["kv/other"]`),
				Check:  resource.TestCheckResourceAttr("warpgate_secret_backend.vault", "address", "https://elsewhere.acctest.invalid:8200"),
			},
			{
				ResourceName:            "warpgate_secret_backend.vault",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"token_auth.0.token"},
			},
		},
	})
}

func testAccSecretBackendTags(tags string) string {
	return fmt.Sprintf(`
resource "warpgate_secret_backend" "kv" {
  name         = "acctest-tags"
  type         = "azurekeyvault"
  address      = "https://acctest.vault.azure.net"
  allowed_tags = %s

  azure_auth { mode = "DeveloperTools" }
}
`, tags)
}

func TestAccSecretBackendAllowedTags(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		CheckDestroy:      testAccCheckSecretBackendDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSecretBackendTags(`["team=platform", "shared"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "allowed_tags.#", "2"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "allowed_tags.0", "team=platform"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "allowed_tags.1", "shared"),
				),
			},
			{Config: testAccSecretBackendTags(`["team=platform", "shared"]`), PlanOnly: true},
			{
				Config: testAccSecretBackendTags(`["env=prod"]`),
				Check:  resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "allowed_tags.#", "1"),
			},
			{
				ResourceName:      "warpgate_secret_backend.kv",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

const testAccSecretBackendAppRole = `
resource "warpgate_secret_backend" "bao" {
  name    = "acctest-bao"
  type    = "openbao"
  address = "https://bao.acctest.invalid:8200"

  approle_auth {
    role_id   = "acctest-role"
    secret_id = "acctest-secret-id"
    mount     = "approle-ci"
  }
}
`

const testAccSecretBackendKubernetes = `
resource "warpgate_secret_backend" "bao" {
  name    = "acctest-bao"
  type    = "openbao"
  address = "https://bao.acctest.invalid:8200"

  kubernetes_auth {
    role = "warpgate"
  }
}
`

func TestAccSecretBackendSwitchesSignInMethod(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		CheckDestroy:      testAccCheckSecretBackendDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSecretBackendAppRole,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_secret_backend.bao", "type", "openbao"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.bao", "approle_auth.0.mount", "approle-ci"),
				),
			},
			{Config: testAccSecretBackendAppRole, PlanOnly: true},
			{
				Config: testAccSecretBackendKubernetes,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_secret_backend.bao", "kubernetes_auth.0.role", "warpgate"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.bao", "approle_auth.#", "0"),
				),
			},
			{Config: testAccSecretBackendKubernetes, PlanOnly: true},
		},
	})
}

func testAccSecretBackendAzure(auth string) string {
	return fmt.Sprintf(`
resource "warpgate_secret_backend" "kv" {
  name          = "acctest-kv"
  type          = "azurekeyvault"
  address       = "https://acctest.vault.azure.net"
  allowed_paths = ["ssh-ca"]

  %s
}

resource "warpgate_target" "bastion" {
  name = "acctest-kv-bastion"

  ssh_options {
    host                 = "bastion.acctest.invalid"
    port                 = 22
    username             = "ops"
    allow_insecure_algos = false

    certificate_auth {
      backend = warpgate_secret_backend.kv.name
      role    = "ssh-ca"
    }
  }
}
`, auth)
}

const (
	testAccAzureServicePrincipal = `azure_auth {
    mode          = "ServicePrincipal"
    tenant_id     = "00000000-0000-0000-0000-000000000001"
    client_id     = "00000000-0000-0000-0000-000000000002"
    client_secret = "acctest-client-secret"
  }`
	testAccAzureServicePrincipalNoSecret = `azure_auth {
    mode      = "ServicePrincipal"
    tenant_id = "00000000-0000-0000-0000-000000000001"
    client_id = "00000000-0000-0000-0000-000000000002"
  }`
	testAccAzureManagedIdentity = `azure_auth { mode = "ManagedIdentity" }`
)

func TestAccSecretBackendAzureKeyVault(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		CheckDestroy:      testAccCheckSecretBackendDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSecretBackendAzure(testAccAzureServicePrincipal),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "type", "azurekeyvault"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "azure_auth.0.mode", "ServicePrincipal"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "azure_auth.0.tenant_id", "00000000-0000-0000-0000-000000000001"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "azure_auth.0.client_secret", "acctest-client-secret"),
					// mount is left out: the provider's default is what Warpgate returns.
					resource.TestCheckResourceAttr("warpgate_target.bastion", "ssh_options.0.certificate_auth.0.mount", "ssh"),
					resource.TestCheckResourceAttr("warpgate_target.bastion", "ssh_options.0.certificate_auth.0.role", "ssh-ca"),
				),
			},
			{
				Config:   testAccSecretBackendAzure(testAccAzureServicePrincipal),
				PlanOnly: true,
			},
			{
				Config: testAccSecretBackendAzure(testAccAzureServicePrincipalNoSecret),
				Check:  resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "azure_auth.0.client_secret", ""),
			},
			{
				Config:   testAccSecretBackendAzure(testAccAzureServicePrincipalNoSecret),
				PlanOnly: true,
			},
			{
				Config: testAccSecretBackendAzure(testAccAzureManagedIdentity),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "azure_auth.0.mode", "ManagedIdentity"),
					resource.TestCheckResourceAttr("warpgate_secret_backend.kv", "azure_auth.0.tenant_id", ""),
				),
			},
			{
				ResourceName:      "warpgate_secret_backend.kv",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccSecretBackendRejectsMismatchedAuthAtPlanTime(t *testing.T) {
	cases := map[string]struct {
		config string
		err    string
	}{
		"azure auth on vault": {
			config: `
resource "warpgate_secret_backend" "bad" {
  name    = "acctest-bad"
  type    = "vault"
  address = "https://v.acctest.invalid"
  azure_auth { mode = "DeveloperTools" }
}`,
			err: `azure_auth is only for azurekeyvault`,
		},
		"token auth on key vault": {
			config: `
resource "warpgate_secret_backend" "bad" {
  name    = "acctest-bad"
  type    = "azurekeyvault"
  address = "https://v.vault.azure.net"
  token_auth { token = "t" }
}`,
			err: `signs in with azure_auth`,
		},
		"namespace on key vault": {
			config: `
resource "warpgate_secret_backend" "bad" {
  name      = "acctest-bad"
  type      = "azurekeyvault"
  address   = "https://v.vault.azure.net"
  namespace = "ns"
  azure_auth { mode = "DeveloperTools" }
}`,
			err: `takes no namespace`,
		},
		"service principal without ids": {
			config: `
resource "warpgate_secret_backend" "bad" {
  name    = "acctest-bad"
  type    = "azurekeyvault"
  address = "https://v.vault.azure.net"
  azure_auth { mode = "ServicePrincipal" }
}`,
			err: `requires tenant_id and client_id`,
		},
		"no auth": {
			config: `
resource "warpgate_secret_backend" "bad" {
  name    = "acctest-bad"
  type    = "vault"
  address = "https://v.acctest.invalid"
}`,
			err: `one of token_auth`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { testAccPreCheck(t) },
				ProviderFactories: testAccProviderFactories,
				Steps: []resource.TestStep{
					{Config: tc.config, PlanOnly: true, ExpectError: regexp.MustCompile(tc.err)},
				},
			})
		})
	}
}

// A secret:// reference is an ordinary string to the provider, and Warpgate
// returns it as written.
const testAccTargetWithSecretReference = `
resource "warpgate_secret_backend" "vault" {
  name    = "acctest-ref-vault"
  type    = "vault"
  address = "https://vault.acctest.invalid:8200"

  token_auth { token = "acctest-token" }
}

resource "warpgate_target" "db" {
  name = "acctest-ref-db"

  # The reference is only a string, so Terraform cannot see that the target
  # needs the backend and would destroy them in the wrong order.
  depends_on = [warpgate_secret_backend.vault]

  postgres_options {
    host     = "db.acctest.invalid"
    port     = 5432
    username = "app"
    password = "secret://acctest-ref-vault/kv/app/db#password"

    tls {
      mode   = "Preferred"
      verify = true
    }
  }
}
`

func TestAccTargetPasswordSecretReference(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		CheckDestroy:      testAccCheckSecretBackendDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccTargetWithSecretReference,
				Check: resource.TestCheckResourceAttr("warpgate_target.db", "postgres_options.0.password",
					"secret://acctest-ref-vault/kv/app/db#password"),
			},
			{Config: testAccTargetWithSecretReference, PlanOnly: true},
		},
	})
}
