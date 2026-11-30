package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func (b backend) glenHasWebhookSecret(want bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		w, err := b.api.GitHubWebhook(context.Background())
		if err != nil {
			return err
		}
		if w.Secret.Set != want {
			return fmt.Errorf("the GitHub webhook secret is set: %v, want %v", w.Secret.Set, want)
		}
		return nil
	}
}

func webhookConfig(secret string, version int) string {
	return fmt.Sprintf(`
resource "glen_github_webhook_secret" "org" {
  secret_wo         = %q
  secret_wo_version = %d
}
`, secret, version)
}

func TestGitHubWebhookSecretIsSetRotatedAndRemovedOnDestroy(t *testing.T) {
	t.Parallel()
	eachBackend(t, func(t *testing.T, b backend) {
		b.test(t, resource.TestCase{
			CheckDestroy: b.glenHasWebhookSecret(false),
			Steps: []resource.TestStep{
				{
					Config: b.config(webhookConfig("first-webhook-secret-0001", 1)),
					Check: resource.ComposeTestCheckFunc(
						b.glenHasWebhookSecret(true),
						resource.TestMatchResourceAttr("glen_github_webhook_secret.org", "path", saying("/webhooks/github/")),
						resource.TestCheckResourceAttrSet("glen_github_webhook_secret.org", "set_by"),
						resource.TestCheckNoResourceAttr("glen_github_webhook_secret.org", "secret_wo"),
					),
				},
				{
					Config: b.config(webhookConfig("second-webhook-secret-002", 2)),
					Check:  b.glenHasWebhookSecret(true),
				},
				{
					// Removed in the console, the next apply sets it again.
					PreConfig: func() {
						if err := b.api.DeleteGitHubWebhookSecret(context.Background()); err != nil {
							t.Fatal(err)
						}
					},
					Config: b.config(webhookConfig("second-webhook-secret-002", 2)),
					Check:  b.glenHasWebhookSecret(true),
				},
			},
		})
	})
}

func TestGitHubWebhookSecretGlenRefusesShowsItsMessage(t *testing.T) {
	t.Parallel()
	eachBackend(t, func(t *testing.T, b backend) {
		b.test(t, resource.TestCase{
			Steps: []resource.TestStep{{
				Config:      b.config(webhookConfig("short", 1)),
				ExpectError: saying("a webhook secret is 16 to 256 printable characters with no spaces"),
			}},
		})
	})
}
