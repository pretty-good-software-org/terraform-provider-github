package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccGithubOrganizationSettings(t *testing.T) {
	// IMPORTANT: Do not run these tests in parallel as they modify the organization state.

	t.Skip("TODO: Make this test cleanup correctly")

	t.Run("creates organization settings without error", func(t *testing.T) {
		config := `
		resource "github_organization_settings" "test" {
			billing_email = "test@example.com"
			company = "Test Company"
			blog = "https://example.com"
			email = "test@example.com"
			twitter_username = "Test"
			location = "Test Location"
			name = "Test Name"
			description = "Test Description"
			has_organization_projects = true
			has_repository_projects = true
			default_repository_permission = "read"
			members_can_create_repositories = true
			members_can_create_public_repositories = true
			members_can_create_private_repositories = true
			members_can_create_internal_repositories = false
			members_can_create_pages = true
			members_can_create_public_pages = true
			members_can_create_private_pages = true
			members_can_fork_private_repositories = true
			web_commit_signoff_required = true
			advanced_security_enabled_for_new_repositories = false
			  dependabot_alerts_enabled_for_new_repositories=  false
			dependabot_security_updates_enabled_for_new_repositories = false
			dependency_graph_enabled_for_new_repositories = false
			secret_scanning_enabled_for_new_repositories = false
			secret_scanning_push_protection_enabled_for_new_repositories = false
		  }`

		check := resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"billing_email", "test@example.com",
			),
		)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					Check:  check,
				},
			},
		})
	})

	t.Run("updates organization settings without error", func(t *testing.T) {
		billingEmail := "test1@example.com"
		company := "Test Company"
		blog := "https://test.com"
		updatedBillingEmail := "test2@example.com"
		updatedCompany := "Test Company 2"
		updatedBlog := "https://test2.com"

		configs := map[string]string{
			"before": fmt.Sprintf(`
			resource "github_organization_settings" "test" {
				billing_email = "%s"
				company = "%s"
				blog = "%s"
				}`, billingEmail, company, blog),

			"after": fmt.Sprintf(`
			resource "github_organization_settings" "test" {
				billing_email = "%s"
				company = "%s"
				blog = "%s"
				}`, updatedBillingEmail, updatedCompany, updatedBlog),
		}
		checks := map[string]resource.TestCheckFunc{
			"before": resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"billing_email", billingEmail,
			),
			"after": resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"billing_email", updatedBillingEmail,
			),
		}
		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: configs["before"],
					Check:  checks["before"],
				},
				{
					Config: configs["after"],
					Check:  checks["after"],
				},
			},
		})
	})

	t.Run("imports organization settings without error", func(t *testing.T) {
		billingEmail := "test@example.com"
		company := "Test Company"
		blog := "https://example.com"

		config := fmt.Sprintf(`
		resource "github_organization_settings" "test" {
			billing_email = "%s"
			company = "%s"
			blog = "%s"
			}`, billingEmail, company, blog)

		check := resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"billing_email", billingEmail,
			),
		)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					Check:  check,
				},
				{
					ResourceName:      "github_organization_settings.test",
					ImportState:       true,
					ImportStateVerify: true,
				},
			},
		})
	})

	t.Run("handles boolean false values correctly", func(t *testing.T) {
		config := `
		resource "github_organization_settings" "test" {
			billing_email = "test@example.com"
			members_can_create_private_repositories = false
			members_can_create_internal_repositories = false
			members_can_fork_private_repositories = false
			web_commit_signoff_required = false
			advanced_security_enabled_for_new_repositories = false
			dependabot_alerts_enabled_for_new_repositories = false
			dependabot_security_updates_enabled_for_new_repositories = false
			dependency_graph_enabled_for_new_repositories = false
			secret_scanning_enabled_for_new_repositories = false
			secret_scanning_push_protection_enabled_for_new_repositories = false
		}`

		check := resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"billing_email", "test@example.com",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"members_can_create_private_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"members_can_create_internal_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"members_can_fork_private_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"web_commit_signoff_required", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"advanced_security_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"dependabot_alerts_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"dependabot_security_updates_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"dependency_graph_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"secret_scanning_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"secret_scanning_push_protection_enabled_for_new_repositories", "false",
			),
		)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					Check:  check,
				},
			},
		})
	})

	t.Run("handles mixed boolean values correctly", func(t *testing.T) {
		config := `
		resource "github_organization_settings" "test" {
			billing_email = "test@example.com"
			members_can_create_private_repositories = false
			members_can_create_internal_repositories = true
			members_can_fork_private_repositories = false
			web_commit_signoff_required = true
			advanced_security_enabled_for_new_repositories = false
			dependabot_alerts_enabled_for_new_repositories = true
			dependabot_security_updates_enabled_for_new_repositories = false
			dependency_graph_enabled_for_new_repositories = true
			secret_scanning_enabled_for_new_repositories = false
			secret_scanning_push_protection_enabled_for_new_repositories = true
		}`

		check := resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"billing_email", "test@example.com",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"members_can_create_private_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"members_can_create_internal_repositories", "true",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"members_can_fork_private_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"web_commit_signoff_required", "true",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"advanced_security_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"dependabot_alerts_enabled_for_new_repositories", "true",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"dependabot_security_updates_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"dependency_graph_enabled_for_new_repositories", "true",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"secret_scanning_enabled_for_new_repositories", "false",
			),
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"secret_scanning_push_protection_enabled_for_new_repositories", "true",
			),
		)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					Check:  check,
				},
			},
		})
	})

	t.Run("handles minimal configuration without errors", func(t *testing.T) {
		config := `
		resource "github_organization_settings" "test" {
			billing_email = "test@example.com"
		}`

		check := resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(
				"github_organization_settings.test",
				"billing_email", "test@example.com",
			),
		)

		resource.Test(t, resource.TestCase{
			PreCheck:          func() { skipUnlessHasOrgs(t) },
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: config,
					Check:  check,
				},
			},
		})
	})

	t.Run("comprehensive parameter testing", func(t *testing.T) {
		t.Run("test all string fields", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				company = "Test Company"
				email = "contact@test.com"
				twitter_username = "testorg"
				location = "Test City, Country"
				name = "Test Organization"
				description = "Test organization description"
				blog = "https://test.com/blog"
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "company", "Test Company"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "email", "contact@test.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "twitter_username", "testorg"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "location", "Test City, Country"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "name", "Test Organization"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "description", "Test organization description"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "blog", "https://test.com/blog"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})

		t.Run("test all security boolean fields", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				advanced_security_enabled_for_new_repositories = true
				dependabot_alerts_enabled_for_new_repositories = true
				dependabot_security_updates_enabled_for_new_repositories = true
				dependency_graph_enabled_for_new_repositories = true
				secret_scanning_enabled_for_new_repositories = true
				secret_scanning_push_protection_enabled_for_new_repositories = true
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "advanced_security_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependabot_alerts_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependabot_security_updates_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependency_graph_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "secret_scanning_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "secret_scanning_push_protection_enabled_for_new_repositories", "true"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})

		t.Run("test repository creation fields", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				members_can_create_private_repositories = true
				members_can_create_internal_repositories = true
				members_can_create_pages = true
				members_can_create_public_pages = true
				members_can_create_private_pages = true
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_private_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_internal_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_pages", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_public_pages", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_private_pages", "true"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})

		t.Run("test other boolean fields", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				web_commit_signoff_required = true
				has_organization_projects = true
				has_repository_projects = true
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "web_commit_signoff_required", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "has_organization_projects", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "has_repository_projects", "true"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})

		t.Run("test enum fields", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				default_repository_permission = "write"
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "default_repository_permission", "write"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})

		t.Run("test comprehensive configuration", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				company = "Test Company"
				email = "contact@test.com"
				twitter_username = "testorg"
				location = "Test City, Country"
				name = "Test Organization"
				description = "Test organization description"
				blog = "https://test.com/blog"

				advanced_security_enabled_for_new_repositories = true
				dependabot_alerts_enabled_for_new_repositories = true
				dependabot_security_updates_enabled_for_new_repositories = true
				dependency_graph_enabled_for_new_repositories = true
				secret_scanning_enabled_for_new_repositories = true
				secret_scanning_push_protection_enabled_for_new_repositories = true

				members_can_create_private_repositories = true
				members_can_create_internal_repositories = true
				members_can_create_pages = true
				members_can_create_public_pages = true
				members_can_create_private_pages = true

				web_commit_signoff_required = true
				default_repository_permission = "write"
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "company", "Test Company"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "email", "contact@test.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "twitter_username", "testorg"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "location", "Test City, Country"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "name", "Test Organization"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "description", "Test organization description"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "blog", "https://test.com/blog"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "advanced_security_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependabot_alerts_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependabot_security_updates_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependency_graph_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "secret_scanning_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "secret_scanning_push_protection_enabled_for_new_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_private_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_internal_repositories", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_pages", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_public_pages", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_private_pages", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "web_commit_signoff_required", "true"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "default_repository_permission", "write"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})

		t.Run("test boolean false values for all fields", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				advanced_security_enabled_for_new_repositories = false
				dependabot_alerts_enabled_for_new_repositories = false
				dependabot_security_updates_enabled_for_new_repositories = false
				dependency_graph_enabled_for_new_repositories = false
				secret_scanning_enabled_for_new_repositories = false
				secret_scanning_push_protection_enabled_for_new_repositories = false
				members_can_create_private_repositories = false
				members_can_create_internal_repositories = false
				members_can_create_pages = false
				members_can_create_public_pages = false
				members_can_create_private_pages = false
				web_commit_signoff_required = false
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "advanced_security_enabled_for_new_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependabot_alerts_enabled_for_new_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependabot_security_updates_enabled_for_new_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "dependency_graph_enabled_for_new_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "secret_scanning_enabled_for_new_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "secret_scanning_push_protection_enabled_for_new_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_private_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_internal_repositories", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_pages", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_public_pages", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "members_can_create_private_pages", "false"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "web_commit_signoff_required", "false"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})

		t.Run("test enum field variations", func(t *testing.T) {
			config := `
			resource "github_organization_settings" "test" {
				billing_email = "test@example.com"
				default_repository_permission = "admin"
			}`

			check := resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("github_organization_settings.test", "billing_email", "test@example.com"),
				resource.TestCheckResourceAttr("github_organization_settings.test", "default_repository_permission", "admin"),
			)

			resource.Test(t, resource.TestCase{
				PreCheck:          func() { skipUnlessHasOrgs(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{
					{
						Config: config,
						Check:  check,
					},
				},
			})
		})
	})
}

func TestGithubOrganizationSettingsDeployKeys(t *testing.T) {
	t.Parallel()

	newOrgSettingsResourceData := func(
		t *testing.T,
		res *schema.Resource,
		prior map[string]string,
		diffAttrs map[string]*terraform.ResourceAttrDiff,
		rawDeployKeys cty.Value,
	) *schema.ResourceData {
		t.Helper()
		state := &terraform.InstanceState{Attributes: prior}
		if id, ok := prior["id"]; ok {
			state.ID = id
		}
		diff := &terraform.InstanceDiff{
			Attributes: diffAttrs,
			RawConfig: cty.ObjectVal(map[string]cty.Value{
				"billing_email":                        cty.StringVal("ops@example.com"),
				"deploy_keys_enabled_for_repositories": rawDeployKeys,
			}),
		}
		d, err := schema.InternalMap(res.Schema).Data(state, diff)
		if err != nil {
			t.Fatalf("build ResourceData: %v", err)
		}
		return d
	}

	t.Run("read_populates_deploy_keys_enabled_for_repositories", func(t *testing.T) {
		t.Parallel()

		for _, liveValue := range []bool{true, false} {
			t.Run(fmt.Sprintf("live_%t", liveValue), func(t *testing.T) {
				t.Parallel()

				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if r.Method != http.MethodGet || r.URL.Path != "/orgs/test-org" {
						t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
						w.WriteHeader(http.StatusNotFound)
						return
					}
					_, _ = fmt.Fprintf(w, `{"id":123,"billing_email":"ops@example.com","deploy_keys_enabled_for_repositories":%t}`, liveValue)
				})

				meta := newTestOrgOwner(t, handler)
				res := resourceGithubOrganizationSettings()
				d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
					"billing_email": "ops@example.com",
				})
				d.SetId("123")

				if err := resourceGithubOrganizationSettingsRead(d, meta); err != nil {
					t.Fatalf("Read failed: %v", err)
				}
				if got, ok := d.Get("deploy_keys_enabled_for_repositories").(bool); !ok || got != liveValue {
					t.Errorf("deploy_keys_enabled_for_repositories: got (%t, ok=%t), want (%t, true)", got, ok, liveValue)
				}
			})
		}
	})

	t.Run("create_explicit_false_sends_false_and_persists", func(t *testing.T) {
		t.Parallel()

		var patchBody map[string]any
		liveDeployKeys := true

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org":
				_, _ = fmt.Fprintf(w, `{"id":123,"billing_email":"ops@example.com","deploy_keys_enabled_for_repositories":%t,"plan":{"name":"enterprise"}}`, liveDeployKeys)
			case r.Method == http.MethodPatch && r.URL.Path == "/orgs/test-org":
				if err := json.NewDecoder(r.Body).Decode(&patchBody); err != nil {
					t.Errorf("decode PATCH body: %v", err)
				}
				if v, ok := patchBody["deploy_keys_enabled_for_repositories"].(bool); ok {
					liveDeployKeys = v
				}
				_, _ = fmt.Fprintf(w, `{"id":123,"billing_email":"ops@example.com","deploy_keys_enabled_for_repositories":%t}`, liveDeployKeys)
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationSettings()
		d := newOrgSettingsResourceData(
			t,
			res,
			map[string]string{},
			map[string]*terraform.ResourceAttrDiff{
				"billing_email":                        {New: "ops@example.com"},
				"deploy_keys_enabled_for_repositories": {New: "false"},
			},
			cty.False,
		)

		if err := resourceGithubOrganizationSettingsCreateOrUpdate(d, meta); err != nil {
			t.Fatalf("Create failed: %v", err)
		}
		gotPatch, present := patchBody["deploy_keys_enabled_for_repositories"]
		if !present {
			t.Fatalf("PATCH body omitted deploy_keys_enabled_for_repositories: %#v", patchBody)
		}
		if gotPatch != false {
			t.Errorf("PATCH deploy_keys_enabled_for_repositories: got %v, want false", gotPatch)
		}
		if got, ok := d.Get("deploy_keys_enabled_for_repositories").(bool); !ok || got {
			t.Errorf("state deploy_keys_enabled_for_repositories: got (%t, ok=%t), want (false, true)", got, ok)
		}
	})

	t.Run("create_omitted_does_not_send_deploy_keys_and_preserves_false", func(t *testing.T) {
		t.Parallel()

		var patchBody map[string]any

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org":
				_, _ = fmt.Fprint(w, `{"id":123,"billing_email":"ops@example.com","deploy_keys_enabled_for_repositories":false,"plan":{"name":"enterprise"}}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/orgs/test-org":
				if err := json.NewDecoder(r.Body).Decode(&patchBody); err != nil {
					t.Errorf("decode PATCH body: %v", err)
				}
				_, _ = fmt.Fprint(w, `{"id":123,"billing_email":"ops@example.com","deploy_keys_enabled_for_repositories":false}`)
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationSettings()
		d := newOrgSettingsResourceData(
			t,
			res,
			map[string]string{},
			map[string]*terraform.ResourceAttrDiff{
				"billing_email": {New: "ops@example.com"},
			},
			cty.NullVal(cty.Bool),
		)

		if err := resourceGithubOrganizationSettingsCreateOrUpdate(d, meta); err != nil {
			t.Fatalf("Create failed: %v", err)
		}
		if _, present := patchBody["deploy_keys_enabled_for_repositories"]; present {
			t.Errorf("PATCH body unexpectedly included deploy_keys_enabled_for_repositories when omitted: %#v", patchBody)
		}
		if got, ok := d.Get("deploy_keys_enabled_for_repositories").(bool); !ok || got {
			t.Errorf("state deploy_keys_enabled_for_repositories: got (%t, ok=%t), want (false, true)", got, ok)
		}
	})

	t.Run("update_true_to_false_sends_false", func(t *testing.T) {
		t.Parallel()

		var patchBody map[string]any
		liveDeployKeys := true

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org":
				_, _ = fmt.Fprintf(w, `{"id":123,"billing_email":"ops@example.com","deploy_keys_enabled_for_repositories":%t,"plan":{"name":"enterprise"}}`, liveDeployKeys)
			case r.Method == http.MethodPatch && r.URL.Path == "/orgs/test-org":
				if err := json.NewDecoder(r.Body).Decode(&patchBody); err != nil {
					t.Errorf("decode PATCH body: %v", err)
				}
				if v, ok := patchBody["deploy_keys_enabled_for_repositories"].(bool); ok {
					liveDeployKeys = v
				}
				_, _ = fmt.Fprintf(w, `{"id":123,"billing_email":"ops@example.com","deploy_keys_enabled_for_repositories":%t}`, liveDeployKeys)
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationSettings()
		d := newOrgSettingsResourceData(
			t,
			res,
			map[string]string{
				"id":                                   "123",
				"billing_email":                        "ops@example.com",
				"deploy_keys_enabled_for_repositories": "true",
			},
			map[string]*terraform.ResourceAttrDiff{
				"deploy_keys_enabled_for_repositories": {Old: "true", New: "false"},
			},
			cty.False,
		)

		if err := resourceGithubOrganizationSettingsCreateOrUpdate(d, meta); err != nil {
			t.Fatalf("Update failed: %v", err)
		}
		gotPatch, present := patchBody["deploy_keys_enabled_for_repositories"]
		if !present || gotPatch != false {
			t.Fatalf("PATCH deploy_keys_enabled_for_repositories: got (%v, present=%t), want (false, true)", gotPatch, present)
		}
		if got, ok := d.Get("deploy_keys_enabled_for_repositories").(bool); !ok || got {
			t.Errorf("state deploy_keys_enabled_for_repositories: got (%t, ok=%t), want (false, true)", got, ok)
		}
	})

	t.Run("update_unchanged_omits_deploy_keys_from_patch", func(t *testing.T) {
		t.Parallel()

		var patchBody map[string]any

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org":
				_, _ = fmt.Fprint(w, `{"id":123,"billing_email":"ops@example.com","company":"New Co","deploy_keys_enabled_for_repositories":false,"plan":{"name":"enterprise"}}`)
			case r.Method == http.MethodPatch && r.URL.Path == "/orgs/test-org":
				if err := json.NewDecoder(r.Body).Decode(&patchBody); err != nil {
					t.Errorf("decode PATCH body: %v", err)
				}
				_, _ = fmt.Fprint(w, `{"id":123,"billing_email":"ops@example.com","company":"New Co","deploy_keys_enabled_for_repositories":false}`)
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationSettings()
		d := newOrgSettingsResourceData(
			t,
			res,
			map[string]string{
				"id":                                   "123",
				"billing_email":                        "ops@example.com",
				"company":                              "Old Co",
				"deploy_keys_enabled_for_repositories": "false",
			},
			map[string]*terraform.ResourceAttrDiff{
				"company": {Old: "Old Co", New: "New Co"},
			},
			cty.NullVal(cty.Bool),
		)

		if err := resourceGithubOrganizationSettingsCreateOrUpdate(d, meta); err != nil {
			t.Fatalf("Update failed: %v", err)
		}
		if _, present := patchBody["deploy_keys_enabled_for_repositories"]; present {
			t.Errorf("PATCH body unexpectedly included unchanged deploy_keys_enabled_for_repositories: %#v", patchBody)
		}
		if got, ok := d.Get("deploy_keys_enabled_for_repositories").(bool); !ok || got {
			t.Errorf("state deploy_keys_enabled_for_repositories: got (%t, ok=%t), want (false, true)", got, ok)
		}
	})
}
