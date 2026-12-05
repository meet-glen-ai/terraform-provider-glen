package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/try-tex-ai/terraform-provider-tex/internal/tex"
)

const webAddr = "tex_agent.web"

func sandboxConfig(sandbox string) string {
	return fmt.Sprintf(`
resource "tex_agent" "web" {
  name         = "web-reader"
  instructions = "Read the advisories.\n"
  model        = "claude-opus-5-5"
%s}
`, sandbox)
}

func webSpec(sandbox tex.Sandbox) tex.AgentSpec {
	return tex.AgentSpec{Agent: "web-reader", Instructions: "Read the advisories.\n", Harness: "claude-code", Model: "claude-opus-5-5", Sandbox: sandbox}
}

func TestAgentSandboxEgressAndWebSearch(t *testing.T) {
	t.Parallel()
	open := `
  sandbox {
    egress     = ["api.github.com", "*.githubusercontent.com"]
    web_search = true
  }
`
	opened := tex.Sandbox{Egress: []string{"api.github.com", "*.githubusercontent.com"}, WebSearch: true}
	eachBackend(t, func(t *testing.T, b backend) {
		b.test(t, resource.TestCase{
			CheckDestroy: b.agentGone("web-reader"),
			Steps: []resource.TestStep{
				{
					Config: b.config(sandboxConfig(open)),
					Check:  b.glenHas(webSpec(opened), 1),
				},
				{
					ResourceName:                         webAddr,
					ImportState:                          true,
					ImportStateId:                        "web-reader",
					ImportStateVerify:                    true,
					ImportStateVerifyIdentifierAttribute: "name",
				},
				{
					// Someone narrows the list and turns search off in the console.
					PreConfig: func() {
						if _, err := b.api.PutAgent(context.Background(), webSpec(tex.Sandbox{Egress: []string{"api.github.com"}})); err != nil {
							t.Fatal(err)
						}
					},
					Config: b.config(sandboxConfig(open)),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(webAddr, plancheck.ResourceActionUpdate)},
					},
					Check: b.glenHas(webSpec(opened), 3),
				},
				{
					Config: b.config(sandboxConfig("")),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(webAddr, plancheck.ResourceActionUpdate)},
					},
					Check: b.glenHas(webSpec(tex.Sandbox{}), 4),
				},
			},
		})
	})
}

func TestAgentEgressGlenRefusesAtPlan(t *testing.T) {
	t.Parallel()
	eachBackend(t, func(t *testing.T, b backend) {
		b.test(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config:      b.config(sandboxConfig("\n  sandbox {\n    egress = [\"169.254.169.254\"]\n  }\n")),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`sandbox.egress\s+"169.254.169.254"`),
			}},
		})
	})
}

// glenPicksHarness checks that the state holds the harness Tex gave the
// agent, whichever Tex it is.
func (b backend) glenPicksHarness(addr, name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		a, err := b.api.GetAgent(context.Background(), name)
		if err != nil {
			return err
		}
		if a.Spec.Harness == "" {
			return fmt.Errorf("glen gave %s no harness", name)
		}
		return resource.TestCheckResourceAttr(addr, "harness", a.Spec.Harness)(s)
	}
}

func coderConfig(model, harness string) string {
	h := ""
	if harness != "" {
		h = fmt.Sprintf("  harness      = %q\n", harness)
	}
	return fmt.Sprintf(`
resource "tex_agent" "coder" {
  name         = "coder"
  instructions = "Fix the bug.\n"
  model        = %q
%s}
`, model, h)
}

func TestAgentHarnessLeftOutIsGlensChoice(t *testing.T) {
	t.Parallel()
	eachBackend(t, func(t *testing.T, b backend) {
		b.test(t, resource.TestCase{
			Steps: []resource.TestStep{
				{Config: b.config(coderConfig("gpt-6-luna", "")), Check: b.glenPicksHarness("tex_agent.coder", "coder")},
				{
					Config: b.config(coderConfig("gpt-6-luna", "")),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					},
				},
				{
					Config: b.config(coderConfig("claude-opus-5-5", "")),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction("tex_agent.coder", plancheck.ResourceActionUpdate),
							plancheck.ExpectUnknownValue("tex_agent.coder", tfjsonpath.New("harness")),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						b.glenPicksHarness("tex_agent.coder", "coder"),
						resource.TestCheckResourceAttr("tex_agent.coder", "harness", "claude-code"),
					),
				},
				{
					ResourceName:                         "tex_agent.coder",
					ImportState:                          true,
					ImportStateId:                        "coder",
					ImportStateVerify:                    true,
					ImportStateVerifyIdentifierAttribute: "name",
				},
			},
		})
	})
}

// The fake answers as a Tex whose harness follows the model, the rule
// Tex takes on.
func TestAgentOnAnOpenAIModelRunsOnCodexWhereGlenSaysSo(t *testing.T) {
	t.Parallel()
	key := randomKey(t)
	b := newBackend(startFake(t, key), key, false)
	b.test(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: b.config(coderConfig("gpt-6-luna", "")),
				Check:  resource.TestCheckResourceAttr("tex_agent.coder", "harness", "codex"),
			},
			{
				Config: b.config(coderConfig("gpt-6-luna", "codex")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config:      b.config(coderConfig("gpt-6-luna", "claude-code")),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`model gpt-6-luna runs on codex`),
			},
		},
	})
}
