package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The provider was published as meet-glen-ai/glen, with glen_* resources,
// before Glen became Tex. Each tex_* resource takes the state of its
// glen_* resource, so a configuration moves with a moved block and
// nothing is replaced:
//
//	moved {
//	  from = glen_agent.triage
//	  to   = tex_agent.triage
//	}
var (
	_ resource.ResourceWithMoveState = &agentResource{}
	_ resource.ResourceWithMoveState = &knowledgeBaseResource{}
	_ resource.ResourceWithMoveState = &feedResource{}
	_ resource.ResourceWithMoveState = &toolResource{}
	_ resource.ResourceWithMoveState = &memberResource{}
	_ resource.ResourceWithMoveState = &roleResource{}
	_ resource.ResourceWithMoveState = &modelKeyResource{}
	_ resource.ResourceWithMoveState = &autoRefillResource{}
	_ resource.ResourceWithMoveState = &toolPolicyResource{}
	_ resource.ResourceWithMoveState = &githubWebhookSecretResource{}
)

// fromGlen moves the state of glen<suffix> into this provider's
// tex<suffix>. The glen provider's schemas are this one's, so its state is
// taken as it is; an attribute an older glen provider lacked is left
// null, and the refresh that follows fills it in. Any provider whose type
// is glen counts, wherever it was installed from.
func fromGlen(suffix string) []resource.StateMover {
	return []resource.StateMover{{
		StateMover: func(ctx context.Context, req resource.MoveStateRequest, resp *resource.MoveStateResponse) {
			if req.SourceTypeName != "glen"+suffix || !isGlenProvider(req.SourceProviderAddress) || req.SourceRawState == nil {
				return
			}
			v, err := req.SourceRawState.UnmarshalWithOpts(resp.TargetState.Schema.Type().TerraformType(ctx), tfprotov6.UnmarshalOpts{
				ValueFromJSONOpts: tftypes.ValueFromJSONOpts{IgnoreUndefinedAttributes: true},
			})
			if err != nil {
				resp.Diagnostics.AddError("Moving "+req.SourceTypeName+" to tex"+suffix, "Its state could not be read: "+err.Error())
				return
			}
			resp.TargetState.Raw = v
		},
	}}
}

// isGlenProvider says whether address, such as
// registry.terraform.io/meet-glen-ai/glen, names a provider of type glen.
func isGlenProvider(address string) bool {
	return address == "glen" || strings.HasSuffix(address, "/glen")
}

func (r *agentResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_agent")
}

func (r *knowledgeBaseResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_knowledge_base")
}

func (r *feedResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_feed")
}

func (r *toolResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_tool")
}

func (r *memberResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_member")
}

func (r *roleResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_role")
}

func (r *modelKeyResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_model_key")
}

func (r *autoRefillResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_auto_refill")
}

func (r *toolPolicyResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_tool_policy")
}

func (r *githubWebhookSecretResource) MoveState(context.Context) []resource.StateMover {
	return fromGlen("_github_webhook_secret")
}
