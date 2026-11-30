package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/meet-glen-ai/terraform-provider-glen/internal/glen"
)

type policyKey struct{ server, tool string }

func (f *fakeGlen) policyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tool-policies", f.getPolicies)
	mux.HandleFunc("PUT /api/tool-policies/{server}/{tool}", f.putPolicy)
	mux.HandleFunc("GET /v1/webhooks/github", f.getWebhook)
	mux.HandleFunc("PUT /v1/webhooks/github/secret", f.putWebhookSecret)
	mux.HandleFunc("DELETE /v1/webhooks/github/secret", f.deleteWebhookSecret)
}

// getPolicies lists them by tool, then function, as Glen does.
func (f *fakeGlen) getPolicies(w http.ResponseWriter, _ *http.Request) {
	all := []glen.ToolPolicy{}
	for _, p := range f.policies {
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b glen.ToolPolicy) int {
		return strings.Compare(a.Server+"\x00"+a.Tool, b.Server+"\x00"+b.Tool)
	})
	answer(w, all)
}

func (f *fakeGlen) putPolicy(w http.ResponseWriter, r *http.Request) {
	server, tool := r.PathValue("server"), r.PathValue("tool")
	if f.liveTool(server) == nil {
		fail(w, http.StatusNotFound, "no tool named "+server)
		return
	}
	var body struct {
		Policy *string `json:"policy"`
	}
	raw, _ := io.ReadAll(r.Body)
	if err := strictJSON(raw, &body); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	key := policyKey{server, tool}
	switch {
	case body.Policy == nil:
		delete(f.policies, key)
	case slices.Contains(toolPolicies, *body.Policy):
		f.policies[key] = glen.ToolPolicy{Server: server, Tool: tool, Policy: *body.Policy, SetBy: "terraform-admin@example.com", SetAt: "2026-11-29T12:00:00Z"}
	default:
		raw, _ := json.Marshal(*body.Policy)
		fail(w, http.StatusBadRequest, "policy "+string(raw)+" is not auto, approve or never")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeGlen) getWebhook(w http.ResponseWriter, _ *http.Request) {
	secret := map[string]any{"set": false, "settable": true}
	if f.webhookSecret != "" {
		secret = map[string]any{"set": true, "settable": true, "set_by": "terraform-admin@example.com", "set_at": "2026-11-29T12:00:00Z"}
	}
	answer(w, map[string]any{"path": "/webhooks/github/00000000-0000-0000-0000-000000000001", "content_type": "application/json", "secret": secret})
}

// putWebhookSecret keeps Glen's rule for a secret.
func (f *fakeGlen) putWebhookSecret(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Secret string `json:"secret"`
	}
	raw, _ := io.ReadAll(r.Body)
	if json.Unmarshal(raw, &body) != nil {
		fail(w, http.StatusBadRequest, `the body is JSON {"secret": "<the secret>"}`)
		return
	}
	body.Secret = strings.TrimSpace(body.Secret)
	if v := body.Secret; len(v) < 16 || len(v) > 256 || strings.ContainsFunc(v, func(c rune) bool { return c <= ' ' || c > '~' }) {
		fail(w, http.StatusBadRequest, "a webhook secret is 16 to 256 printable characters with no spaces")
		return
	}
	f.webhookSecret = body.Secret
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeGlen) deleteWebhookSecret(w http.ResponseWriter, _ *http.Request) {
	f.webhookSecret = ""
	w.WriteHeader(http.StatusNoContent)
}
