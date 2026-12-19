package provider

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"golang.org/x/crypto/ssh"
)

// A key from ssh-keyscan of a throwaway host
const testAccKnownHostKey = "AAAAC3NzaC1lZDI1NTE5AAAAIJ3bKQmMpPLVrTEQJ1bGnqLXQ1NfFHSy7lI6BoY7DDBM"

func TestAccSSHKnownHost(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `resource "warpgate_ssh_known_host" "h" {
  host = "acctest-host.invalid"
}`,
				ExpectError: regexp.MustCompile(`key_type and key_base64 are required without target_id`),
			},
			{
				Config: fmt.Sprintf(`resource "warpgate_ssh_known_host" "h" {
  host       = "acctest-host.invalid"
  key_type   = "ssh-ed25519"
  key_base64 = "%s"
}`, testAccKnownHostKey),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_ssh_known_host.h", "port", "22"),
					testAccCheckSSHKnownHost(t, "warpgate_ssh_known_host.h", "acctest-host.invalid", 22, "ssh-ed25519", testAccKnownHostKey),
				),
			},
			{
				ResourceName:      "warpgate_ssh_known_host.h",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Trusting a target's key has Warpgate connect to it, so the test serves SSH
// on a local port with a host key it knows.
func TestAccSSHKnownHostFromTarget(t *testing.T) {
	hostKey, port := testAccSSHServer(t)
	keyBase64 := base64.StdEncoding.EncodeToString(hostKey.Marshal())

	config := fmt.Sprintf(`resource "warpgate_target" "t" {
  name = "acctest-known-host-target"

  ssh_options {
    host     = "127.0.0.1"
    port     = %d
    username = "root"

    password_auth {
      password = "unused"
    }
  }
}

resource "warpgate_ssh_known_host" "h" {
  target_id = warpgate_target.t.id
}`, port)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("warpgate_ssh_known_host.h", "host", "127.0.0.1"),
					resource.TestCheckResourceAttr("warpgate_ssh_known_host.h", "port", strconv.Itoa(port)),
					resource.TestCheckResourceAttr("warpgate_ssh_known_host.h", "key_type", "ssh-ed25519"),
					resource.TestCheckResourceAttr("warpgate_ssh_known_host.h", "key_base64", keyBase64),
					testAccCheckSSHKnownHost(t, "warpgate_ssh_known_host.h", "127.0.0.1", port, "ssh-ed25519", keyBase64),
				),
			},
			{
				// The key is fetched once: a later plan does not connect again
				Config:   config,
				PlanOnly: true,
			},
		},
	})
}

// testAccSSHServer accepts SSH connections on a local port until the test ends
// and returns its host key and port. Clients only get as far as the key exchange.
func testAccSSHServer(t *testing.T) (ssh.PublicKey, int) {
	t.Helper()

	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}

	config := &ssh.ServerConfig{
		PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) {
			return nil, fmt.Errorf("denied")
		},
	}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				_, _, _, _ = ssh.NewServerConn(conn, config)
			}()
		}
	}()

	return signer.PublicKey(), listener.Addr().(*net.TCPAddr).Port
}

func testAccCheckSSHKnownHost(t *testing.T, name, host string, port int, keyType, keyBase64 string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("resource %s not found in state", name)
		}

		known, err := testAccClient(t).GetSSHKnownHost(context.Background(), rs.Primary.ID)
		if err != nil {
			return err
		}
		if known == nil {
			return fmt.Errorf("known host %s not found in Warpgate", rs.Primary.ID)
		}
		if known.Host != host || known.Port != port || known.KeyType != keyType || known.KeyBase64 != keyBase64 {
			return fmt.Errorf("Warpgate trusts %s:%d %s %s, want %s:%d %s %s",
				known.Host, known.Port, known.KeyType, known.KeyBase64, host, port, keyType, keyBase64)
		}

		return nil
	}
}
