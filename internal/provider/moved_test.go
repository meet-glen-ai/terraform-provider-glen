package provider

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/try-tex-ai/terraform-provider-tex/internal/tex"
)

// oldGlenProvider is this provider under its old type name, glen, as
// meet-glen-ai/glen 0.2.0 was: the same resources, named glen_*.
type oldGlenProvider struct{ provider.Provider }

func (p oldGlenProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	p.Provider.Metadata(ctx, req, resp)
	resp.TypeName = "glen"
}

// everyResource is one of each resource type, and their addresses. A
// member needs WorkOS, which the glen serve the tests start lacks, so it
// is only on the fake.
func everyResource(b backend) (string, []string) {
	config := secopsConfig("One page per host group.\n") + triageOnSecops + zeroWireConfig("") +
		policyConfig("never") +
		"\nresource \"tex_role\" \"security\" {\n  name = \"security\"\n}\n" +
		modelKeyConfig("sk-ant-0000-0001", 1) + webhookConfig("first-webhook-secret-0001", 1) +
		"\nresource \"tex_auto_refill\" \"org\" {\n  enabled = true\n}\n"
	addrs := []string{
		"tex_knowledge_base.secops", "tex_agent.triage", "tex_feed.zero_wire", "tex_tool.tickets",
		"tex_tool_policy.close", "tex_role.security", "tex_model_key.anthropic",
		"tex_github_webhook_secret.org", "tex_auto_refill.org",
	}
	if !b.real {
		config += memberConfig("ben", "ben@tf.example", "admin")
		addrs = append(addrs, "tex_member.ben")
	}
	return config, addrs
}

// asGlen is config written for the glen provider: glen_* resources in a
// provider "glen" block.
func (b backend) asGlen(resources string) string {
	return strings.ReplaceAll(strings.Replace(b.config(resources), `provider "tex"`, `provider "glen"`, 1), "tex_", "glen_")
}

func TestEveryGlenResourceMovesToTexWithNoChange(t *testing.T) {
	t.Parallel()
	eachBackend(t, func(t *testing.T, b backend) {
		config, addrs := everyResource(b)
		var moved strings.Builder
		var noop []plancheck.PlanCheck
		for _, addr := range addrs {
			fmt.Fprintf(&moved, "\nmoved {\n  from = %s\n  to   = %s\n}\n", strings.Replace(addr, "tex_", "glen_", 1), addr)
			noop = append(noop, plancheck.ExpectResourceAction(addr, plancheck.ResourceActionNoop))
		}
		b.test(t, resource.TestCase{
			CheckDestroy: resource.ComposeTestCheckFunc(b.knowledgeBaseAndTriageGone, b.feedAndIntelGone, b.toolsGone("tickets"), b.roleGone("security"), b.memberGone("ben@tf.example")),
			Steps: []resource.TestStep{
				{Config: b.asGlen(config)},
				{
					Config:           b.config(config + moved.String()),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: append(noop, plancheck.ExpectEmptyPlan())},
					// Nothing was written to Tex: each still has its first version.
					Check: resource.ComposeTestCheckFunc(
						b.glenHasKnowledgeBase(secopsSpec("One page per host group.\n"), 1),
						b.glenHas(triageOnKnowledgeBase("secops"), 1),
						b.glenHasTool(tex.ToolSpec{Name: "tickets", URL: str("https://tickets.example/mcp")}, 1),
						b.glenHasPolicy("close_ticket", "never"),
					),
				},
			},
		})
	})
}

// TestATexResourceTakesOnlyItsOwnGlenType checks a moved block from a
// glen_* resource of another type is refused, not taken as this one.
func TestATexResourceTakesOnlyItsOwnGlenType(t *testing.T) {
	t.Parallel()
	key := randomKey(t)
	b := newBackend(startFake(t, key), key, false)
	tickets := ticketsConfig("https://tickets.example/mcp")
	b.test(t, resource.TestCase{
		CheckDestroy: b.toolsGone("tickets"),
		Steps: []resource.TestStep{
			{Config: b.asGlen(tickets)},
			{
				Config:      b.config("resource \"tex_role\" \"tickets\" {\n  name = \"tickets\"\n}\n\nmoved {\n  from = glen_tool.tickets\n  to   = tex_role.tickets\n}\n"),
				ExpectError: saying("Unable to Move Resource State"),
			},
			{
				Config:           b.config(tickets + "\nmoved {\n  from = glen_tool.tickets\n  to   = tex_tool.tickets\n}\n"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
}
