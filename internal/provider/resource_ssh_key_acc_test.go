package provider

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"golang.org/x/crypto/ssh"
)

// Warpgate echoes a generated key's type back as the OpenSSH algorithm name and
// stores a public key without its comment, so both resources only settle if the
// provider compares those on their normalized form. A leftover diff here means
// every plan would replace the key or rewrite the credential.
const testAccSSHKeyAndCredential = `
resource "warpgate_ssh_key" "generated" {
  label = "acctest-generated"
  kind  = "Ed25519"
}

resource "warpgate_user" "u" {
  username = "acctest-key-user"
}

resource "warpgate_public_key_credential" "u" {
  user_id    = warpgate_user.u.id
  label      = "laptop"
  public_key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ3bKQmMpPLVrTEQJ1bGnqLXQ1NfFHSy7lI6BoY7DDBM acctest@example.com"
}
`

func TestAccSSHKeyAndPublicKeyCredentialAreStable(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSSHKeyAndCredential,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("warpgate_ssh_key.generated", "public_key"),
					resource.TestCheckResourceAttr("warpgate_public_key_credential.u", "label", "laptop"),
				),
			},
			{
				// A second apply of the same config must be a no-op.
				Config:   testAccSSHKeyAndCredential,
				PlanOnly: true,
			},
		},
	})
}

func TestAccSSHKeyPostQuantum(t *testing.T) {
	config := `resource "warpgate_ssh_key" "pq" {
  label = "acctest-post-quantum"
  kind  = "MlDsa44Ed25519"
}`

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("warpgate_ssh_key.pq", "public_key"),
					resource.TestCheckResourceAttr("warpgate_ssh_key.pq", "secret_backend", ""),
				),
			},
			{
				// The kind is read back as the algorithm name and must not force a replacement
				Config:   config,
				PlanOnly: true,
			},
		},
	})
}

// Needs an OpenBao or Vault dev server that Warpgate can reach, e.g.
// docker run -d --network host openbao/openbao server -dev -dev-root-token-id=root
// with WARPGATE_TEST_OPENBAO_ADDR=http://127.0.0.1:8200 WARPGATE_TEST_OPENBAO_TOKEN=root
func TestAccSSHKeySecretReference(t *testing.T) {
	addr, token := os.Getenv("WARPGATE_TEST_OPENBAO_ADDR"), os.Getenv("WARPGATE_TEST_OPENBAO_TOKEN")
	if addr == "" || token == "" {
		t.Skip("WARPGATE_TEST_OPENBAO_ADDR and WARPGATE_TEST_OPENBAO_TOKEN are not set")
	}

	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		t.Fatal(err)
	}
	sshPublic, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	testAccOpenBaoWrite(t, addr, token, "secret/data/acctest-ssh-key", map[string]any{
		"data": map[string]string{"private_key": string(pem.EncodeToMemory(block))},
	})

	config := fmt.Sprintf(`resource "warpgate_secret_backend" "b" {
  name          = "acctest-key-bao"
  backend_type  = "openbao"
  address       = "%s"
  allowed_paths = ["secret/acctest-ssh-key"]

  token_auth {
    token = "%s"
  }
}

resource "warpgate_ssh_key" "ref" {
  label            = "acctest-referenced"
  secret_reference = "secret://${warpgate_secret_backend.b.name}/secret/acctest-ssh-key#private_key"
}`, addr, token)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_ssh_key.ref", "secret_backend", "acctest-key-bao"),
					resource.TestCheckResourceAttr("warpgate_ssh_key.ref", "public_key_base64", base64.StdEncoding.EncodeToString(sshPublic.Marshal())),
				),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
		},
	})
}

func testAccOpenBaoWrite(t *testing.T, addr, token, path string, body any) {
	t.Helper()

	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, addr+"/v1/"+path, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Vault-Token", token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		t.Fatalf("writing %s to OpenBao: status %d", path, resp.StatusCode)
	}
}
