package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/meet-glen-ai/terraform-provider-glen/internal/glen"
)

type githubWebhookSecretModel struct {
	ID types.String `tfsdk:"id"`
	// The secret: write-only, so never in plan or state.
	SecretWO        types.String `tfsdk:"secret_wo"`
	SecretWOVersion types.Int64  `tfsdk:"secret_wo_version"`
	Path            types.String `tfsdk:"path"`
	SetBy           types.String `tfsdk:"set_by"`
}

type githubWebhookSecretResource struct {
	client *glen.Client
}

var (
	_ resource.ResourceWithConfigure   = &githubWebhookSecretResource{}
	_ resource.ResourceWithImportState = &githubWebhookSecretResource{}
)

func newGitHubWebhookSecretResource() resource.Resource { return &githubWebhookSecretResource{} }

func (r *githubWebhookSecretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_github_webhook_secret"
}

func (r *githubWebhookSecretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The secret GitHub signs the org's webhook deliveries with, as the console's Settings sets it; agents with a webhook trigger start on those deliveries. Glen keeps it in the org's vault and never answers it. One per org; destroying the resource removes it, and Glen then refuses every delivery.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Always github: the org has one.",
				Computed:    true,
			},
			"secret_wo": schema.StringAttribute{
				Description: "The secret, the same as GitHub's webhook has. Write-only: Terraform sends it to Glen and keeps it in neither plan nor state. It is written at create and whenever secret_wo_version changes. Needs Terraform 1.11 or later.",
				Required:    true,
				Sensitive:   true,
				WriteOnly:   true,
			},
			"secret_wo_version": schema.Int64Attribute{
				Description: "Change it to write secret_wo again, such as to rotate the secret. Terraform compares it, never the secret.",
				Optional:    true,
			},
			"path": schema.StringAttribute{
				Description: "The path on Glen's address that GitHub delivers to, for the webhook's Payload URL.",
				Computed:    true,
			},
			"set_by": schema.StringAttribute{
				Description: "Who set the secret Glen holds, after the last apply or refresh.",
				Computed:    true,
			},
		},
	}
}

func (r *githubWebhookSecretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

// shown reads what Glen shows of the secret into m; false when none is set.
func (r *githubWebhookSecretResource) shown(ctx context.Context, m *githubWebhookSecretModel, diags *diag.Diagnostics) bool {
	w, err := r.client.GitHubWebhook(ctx)
	if err != nil {
		diags.AddError("Reading the org's GitHub webhook", glenMessage(err))
		return false
	}
	if !w.Secret.Set {
		return false
	}
	m.ID, m.Path, m.SetBy = types.StringValue("github"), types.StringValue(w.Path), types.StringPointerValue(w.Secret.SetBy)
	return true
}

func (r *githubWebhookSecretResource) write(ctx context.Context, m githubWebhookSecretModel, config tfsdk.Config, state *tfsdk.State, diags *diag.Diagnostics) {
	var secret types.String
	diags.Append(config.GetAttribute(ctx, path.Root("secret_wo"), &secret)...)
	if diags.HasError() || !requireClient(r.client, diags) {
		return
	}
	if err := r.client.PutGitHubWebhookSecret(ctx, secret.ValueString()); err != nil {
		diags.AddError("Glen refused the GitHub webhook secret", glenMessage(err))
		return
	}
	if !r.shown(ctx, &m, diags) {
		diags.AddError("Reading the GitHub webhook secret", "Glen took the secret and then showed none set.")
		return
	}
	m.SecretWO = types.StringNull()
	diags.Append(state.Set(ctx, m)...)
}

func (r *githubWebhookSecretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m githubWebhookSecretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.write(ctx, m, req.Config, &resp.State, &resp.Diagnostics)
}

func (r *githubWebhookSecretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m githubWebhookSecretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.write(ctx, m, req.Config, &resp.State, &resp.Diagnostics)
}

func (r *githubWebhookSecretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m githubWebhookSecretModel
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

func (r *githubWebhookSecretResource) Delete(ctx context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !requireClient(r.client, &resp.Diagnostics) {
		return
	}
	if err := r.client.DeleteGitHubWebhookSecret(ctx); err != nil && !glen.IsNotFound(err) {
		resp.Diagnostics.AddError("Glen refused to remove the GitHub webhook secret", glenMessage(err))
	}
}

// ImportState takes github, the org's one webhook.
func (r *githubWebhookSecretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
