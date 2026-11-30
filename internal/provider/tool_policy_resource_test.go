package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// glenHasPolicy checks the policy Glen holds for tickets' function, "" for none.
func (b backend) glenHasPolicy(function, want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		policies, err := b.api.ToolPolicies(context.Background())
		if err != nil {
			return err
		}
		got := ""
		for _, p := range policies {
			if p.Server == "tickets" && p.Tool == function {
				got = p.Policy
			}
		}
		if got != want {
			return fmt.Errorf("tickets' %s has policy %q, want %q", function, got, want)
		}
		return nil
	}
}

func policyConfig(policy string) string {
	return ticketsConfig("https://tickets.example/mcp") + fmt.Sprintf(`
resource "glen_tool_policy" "close" {
  tool     = glen_tool.tickets.name
  function = "close_ticket"
  policy   = %q
}
`, policy)
}

func TestToolPolicyIsSetChangedImportedAndPutBackOnDestroy(t *testing.T) {
	t.Parallel()
	eachBackend(t, func(t *testing.T, b backend) {
		b.test(t, resource.TestCase{
			CheckDestroy: b.toolsGone("tickets"),
			Steps: []resource.TestStep{
				{
					Config: b.config(policyConfig("approve")),
					Check: resource.ComposeTestCheckFunc(
						b.glenHasPolicy("close_ticket", "approve"),
						resource.TestCheckResourceAttrSet("glen_tool_policy.close", "set_by"),
					),
				},
				{
					Config: b.config(policyConfig("never")),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("glen_tool_policy.close", plancheck.ResourceActionUpdate)},
					},
					Check: b.glenHasPolicy("close_ticket", "never"),
				},
				{
					ResourceName:                         "glen_tool_policy.close",
					ImportState:                          true,
					ImportStateId:                        "tickets/close_ticket",
					ImportStateVerify:                    true,
					ImportStateVerifyIdentifierAttribute: "function",
				},
				{
					// Changed in the console, Terraform puts it back.
					PreConfig: func() {
						auto := "auto"
						if err := b.api.PutToolPolicy(context.Background(), "tickets", "close_ticket", &auto); err != nil {
							t.Fatal(err)
						}
					},
					Config: b.config(policyConfig("never")),
					Check:  b.glenHasPolicy("close_ticket", "never"),
				},
				{
					// Without the resource, the function is back on its tool's default.
					Config: b.config(ticketsConfig("https://tickets.example/mcp")),
					Check:  b.glenHasPolicy("close_ticket", ""),
				},
			},
		})
	})
}

func TestToolPolicyIsCheckedAtPlanAndGlenRefusesAnUnknownTool(t *testing.T) {
	t.Parallel()
	eachBackend(t, func(t *testing.T, b backend) {
		b.test(t, resource.TestCase{
			Steps: []resource.TestStep{
				{
					Config:      b.config(policyConfig("sometimes")),
					PlanOnly:    true,
					ExpectError: saying(`policy "sometimes" is not auto, approve or never.`),
				},
				{
					Config:      b.config("resource \"glen_tool_policy\" \"x\" {\n  tool     = \"nowhere\"\n  function = \"f\"\n  policy   = \"never\"\n}\n"),
					ExpectError: saying("no tool named nowhere"),
				},
			},
		})
	})
}
