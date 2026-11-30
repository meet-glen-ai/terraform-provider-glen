package glen

import (
	"context"
	"net/http"
	"net/url"
)

// ToolPolicy is one policy an admin set on a tool's function: auto, approve
// or never, for every agent of the org.
type ToolPolicy struct {
	Server string `json:"server"`
	Tool   string `json:"tool"`
	Policy string `json:"policy"`
	SetBy  string `json:"set_by"`
	SetAt  string `json:"set_at"`
}

// ToolPolicies lists every policy the org's admins set; a function with
// none has its tool's default.
func (c *Client) ToolPolicies(ctx context.Context) ([]ToolPolicy, error) {
	var policies []ToolPolicy
	err := c.do(ctx, http.MethodGet, "/api/tool-policies", nil, &policies)
	return policies, err
}

// PutToolPolicy sets server's function tool to policy, or back to its
// default when policy is nil.
func (c *Client) PutToolPolicy(ctx context.Context, server, tool string, policy *string) error {
	return c.do(ctx, http.MethodPut, "/api/tool-policies/"+url.PathEscape(server)+"/"+url.PathEscape(tool), map[string]*string{"policy": policy}, nil)
}

// GitHubWebhook is where the org's GitHub webhook delivers and whether its
// secret is set.
type GitHubWebhook struct {
	Path        string `json:"path"`
	ContentType string `json:"content_type"`
	Secret      struct {
		Set      bool    `json:"set"`
		Settable bool    `json:"settable"`
		SetBy    *string `json:"set_by"`
		SetAt    *string `json:"set_at"`
	} `json:"secret"`
}

func (c *Client) GitHubWebhook(ctx context.Context) (GitHubWebhook, error) {
	var w GitHubWebhook
	err := c.do(ctx, http.MethodGet, "/v1/webhooks/github", nil, &w)
	return w, err
}

// PutGitHubWebhookSecret sets the secret GitHub signs the org's webhook
// deliveries with. Glen keeps it in the org's vault and never answers it.
func (c *Client) PutGitHubWebhookSecret(ctx context.Context, secret string) error {
	return c.do(ctx, http.MethodPut, "/v1/webhooks/github/secret", map[string]string{"secret": secret}, nil)
}

// DeleteGitHubWebhookSecret removes it: Glen refuses every delivery after.
func (c *Client) DeleteGitHubWebhookSecret(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/v1/webhooks/github/secret", nil, nil)
}
