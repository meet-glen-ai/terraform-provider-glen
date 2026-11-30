package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meet-glen-ai/terraform-provider-glen/internal/glen"
)

var toolPolicies = []string{"auto", "approve", "never"}

type toolPolicyModel struct {
	Tool     types.String `tfsdk:"tool"`
	Function types.String `tfsdk:"function"`
	Policy   types.String `tfsdk:"policy"`
	SetBy    types.String `tfsdk:"set_by"`
}

type toolPolicyResource struct {
	client *glen.Client
}

var (
	_ resource.ResourceWithConfigure      = &toolPolicyResource{}
	_ resource.ResourceWithImportState    = &toolPolicyResource{}
	_ resource.ResourceWithValidateConfig = &toolPolicyResource{}
)

func newToolPolicyResource() resource.Resource { return &toolPolicyResource{} }

func (r *toolPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tool_policy"
}

func (r *toolPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "What Glen does when any agent of the org calls one function of a tool, as the tool's page in the console sets it: auto runs it, approve holds the call until a person allows it, never refuses it. Destroying the resource puts the function back to its tool's default.",
		Attributes: map[string]schema.Attribute{
			"tool": schema.StringAttribute{
				Description:   "The tool's name, as glen_tool's name. Changing it replaces the policy.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"function": schema.StringAttribute{
				Description:   "The function's name, as the tool lists it, such as create_issue. Changing it replaces the policy.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"policy": schema.StringAttribute{
				Description: "auto, approve or never.",
				Required:    true,
			},
			"set_by": schema.StringAttribute{
				Description: "Who set the policy Glen holds, after the last apply or refresh.",
				Computed:    true,
			},
		},
	}
}

func (r *toolPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *toolPolicyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var p types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("policy"), &p)...)
	if p.IsNull() || p.IsUnknown() {
		return
	}
	if v := p.ValueString(); !slices.Contains(toolPolicies, v) {
		resp.Diagnostics.AddAttributeError(path.Root("policy"), "Invalid policy", fmt.Sprintf("policy %q is not auto, approve or never.", v))
	}
}

// shown reads the policy Glen holds into m; false when the function has
// none set, so it has its tool's default.
func (r *toolPolicyResource) shown(ctx context.Context, m *toolPolicyModel, diags *diag.Diagnostics) bool {
	policies, err := r.client.ToolPolicies(ctx)
	if err != nil {
		diags.AddError("Reading the org's tool policies", glenMessage(err))
		return false
	}
	for _, p := range policies {
		if p.Server == m.Tool.ValueString() && p.Tool == m.Function.ValueString() {
			m.Policy, m.SetBy = types.StringValue(p.Policy), types.StringValue(p.SetBy)
			return true
		}
	}
	return false
}

func (r *toolPolicyResource) write(ctx context.Context, m toolPolicyModel, set func(any) diag.Diagnostics, diags *diag.Diagnostics) {
	if !requireClient(r.client, diags) {
		return
	}
	tool, function, policy := m.Tool.ValueString(), m.Function.ValueString(), m.Policy.ValueString()
	if err := r.client.PutToolPolicy(ctx, tool, function, &policy); err != nil {
		diags.AddError("Glen refused the policy of "+tool+"'s "+function, glenMessage(err))
		return
	}
	if !r.shown(ctx, &m, diags) {
		diags.AddError("Reading the policy of "+tool+"'s "+function, "Glen took the policy and then showed none set.")
		return
	}
	diags.Append(set(m)...)
}

func (r *toolPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m toolPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.write(ctx, m, func(v any) diag.Diagnostics { return resp.State.Set(ctx, v) }, &resp.Diagnostics)
}

func (r *toolPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m toolPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.write(ctx, m, func(v any) diag.Diagnostics { return resp.State.Set(ctx, v) }, &resp.Diagnostics)
}

func (r *toolPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m toolPolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || !requireClient(r.client, &resp.Diagnostics) {
		return
	}
	if !r.shown(ctx, &m, &resp.Diagnostics) {
		if !resp.Diagnostics.HasError() {
			resp.State.RemoveResource(ctx)
		}
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *toolPolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m toolPolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || !requireClient(r.client, &resp.Diagnostics) {
		return
	}
	// A tool deleted first took its policies with it: 404 is nothing to do.
	if err := r.client.PutToolPolicy(ctx, m.Tool.ValueString(), m.Function.ValueString(), nil); err != nil && !glen.IsNotFound(err) {
		resp.Diagnostics.AddError("Glen refused to put "+m.Tool.ValueString()+"'s "+m.Function.ValueString()+" back to its default", glenMessage(err))
	}
}

// ImportState takes tool/function, such as github/create_issue.
func (r *toolPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tool, function, ok := strings.Cut(req.ID, "/")
	if !ok || tool == "" || function == "" {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("%q is not tool/function, such as github/create_issue.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tool"), tool)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("function"), function)...)
}
