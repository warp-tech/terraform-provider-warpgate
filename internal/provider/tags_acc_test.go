package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/warp-tech/terraform-provider-warpgate/internal/client"
)

// testAccCheckServerTags asserts the tags Warpgate stores, not only what the
// provider wrote to state.
func testAccCheckServerTags(t *testing.T, address string, fetch func(context.Context, *client.Client, string) (map[string]string, error), want map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("%s not found in state", address)
		}

		got, err := fetch(context.Background(), testAccClient(t), rs.Primary.ID)
		if err != nil {
			return err
		}
		if len(got) != len(want) {
			return fmt.Errorf("expected tags %v on the server, got %v", want, got)
		}
		for k, v := range want {
			if gv, ok := got[k]; !ok || gv != v {
				return fmt.Errorf("expected tags %v on the server, got %v", want, got)
			}
		}
		return nil
	}
}

type taggedObject struct {
	resource string
	fetch    func(context.Context, *client.Client, string) (map[string]string, error)
	// config renders the resource with the given tags block, or none when empty.
	config func(tags string) string
	// data renders a data source reading the resource back, if there is one.
	data string
}

func testAccTagsSteps(t *testing.T, o taggedObject) []resource.TestStep {
	address := "warpgate_" + o.resource + ".t"

	created := map[string]string{"env": "prod", "team": "platform"}
	changed := map[string]string{"env": "staging", "example.com/owner": "ops", "bare": ""}

	step := func(tags string, want map[string]string, extra ...resource.TestCheckFunc) resource.TestStep {
		checks := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr(address, "tags.%", fmt.Sprint(len(want))),
			testAccCheckServerTags(t, address, o.fetch, want),
		}
		for k, v := range want {
			checks = append(checks, resource.TestCheckResourceAttr(address, "tags."+k, v))
		}
		checks = append(checks, extra...)
		return resource.TestStep{Config: o.config(tags) + o.data, Check: resource.ComposeAggregateTestCheckFunc(checks...)}
	}

	dataChecks := func(want map[string]string) []resource.TestCheckFunc {
		if o.data == "" {
			return nil
		}
		checks := []resource.TestCheckFunc{resource.TestCheckResourceAttr("data.warpgate_"+o.resource+".t", "tags.%", fmt.Sprint(len(want)))}
		for k, v := range want {
			checks = append(checks, resource.TestCheckResourceAttr("data.warpgate_"+o.resource+".t", "tags."+k, v))
		}
		return checks
	}

	return []resource.TestStep{
		step(`tags = { env = "prod", team = "platform" }`, created, dataChecks(created)...),
		step(`tags = { env = "staging", "example.com/owner" = "ops", bare = "" }`, changed, dataChecks(changed)...),
		{ResourceName: address, ImportState: true, ImportStateVerify: true},
		step("", map[string]string{}, dataChecks(map[string]string{})...),
	}
}

func TestAccRoleTags(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: testAccTagsSteps(t, taggedObject{
			resource: "role",
			fetch: func(ctx context.Context, c *client.Client, id string) (map[string]string, error) {
				r, err := c.GetRole(ctx, id)
				if err != nil || r == nil {
					return nil, fmt.Errorf("get role: %v", err)
				}
				return r.Tags, nil
			},
			config: func(tags string) string {
				return `resource "warpgate_role" "t" {
  name = "acctest-tags-role"
  ` + tags + `
}`
			},
			data: `
data "warpgate_role" "t" {
  name = warpgate_role.t.name
}`,
		}),
	})
}

func TestAccUserTags(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: testAccTagsSteps(t, taggedObject{
			resource: "user",
			fetch: func(ctx context.Context, c *client.Client, id string) (map[string]string, error) {
				u, err := c.GetUser(ctx, id)
				if err != nil || u == nil {
					return nil, fmt.Errorf("get user: %v", err)
				}
				return u.Tags, nil
			},
			config: func(tags string) string {
				return `resource "warpgate_user" "t" {
  username = "acctest-tags-user"
  ` + tags + `
}`
			},
			data: `
data "warpgate_user" "t" {
  username = warpgate_user.t.username
}`,
		}),
	})
}

func TestAccTargetTags(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: testAccProviderFactories,
		Steps: testAccTagsSteps(t, taggedObject{
			resource: "target",
			fetch: func(ctx context.Context, c *client.Client, id string) (map[string]string, error) {
				tg, err := c.GetTarget(ctx, id)
				if err != nil || tg == nil {
					return nil, fmt.Errorf("get target: %v", err)
				}
				return tg.Tags, nil
			},
			config: func(tags string) string {
				return `resource "warpgate_target" "t" {
  name = "acctest-tags-target"
  ` + tags + `

  ssh_options {
    host     = "ssh.example.com"
    port     = 22
    username = "root"
    public_key_auth {}
  }
}`
			},
			data: `
data "warpgate_target" "t" {
  name = warpgate_target.t.name
}`,
		}),
	})
}
