package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccGithubActionsOrganizationPermissions(t *testing.T) {
	// IMPORTANT: Do not run these tests in parallel as they modify the organization state.
	skipUnlessHasOrgs(t)

	t.Run("full_lifecycle", func(t *testing.T) {
		repo := mustCreateTestRepository(t)

		configNone := `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "none"
}
`

		configMinimal := `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "%s"

  allowed_actions = "%s"
}
`

		configFull := `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "selected"

  enabled_repositories_config {
    repository_ids = [%v]
  }

  allowed_actions = "selected"

  allowed_actions_config {
    github_owned_allowed = true
    patterns_allowed     = ["actions/cache@*", "actions/checkout@*"]
    verified_allowed     = true
  }

  sha_pinning_required = true
}
`

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(configMinimal, "all", "all"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("github_actions_organization_permissions.test", tfjsonpath.New("allowed_actions_config"), knownvalue.ListSizeExact(0)),
						statecheck.ExpectKnownValue("github_actions_organization_permissions.test", tfjsonpath.New("enabled_repositories_config"), knownvalue.ListSizeExact(0)),
						statecheck.ExpectKnownValue("github_actions_organization_permissions.test", tfjsonpath.New("sha_pinning_required"), knownvalue.NotNull()),
					},
				},
				{
					Config: configNone,
				},
				{
					Config: fmt.Sprintf(configMinimal, "all", "local_only"),
				},
				{
					Config: fmt.Sprintf(configFull, ""),
				},
				{
					Config: fmt.Sprintf(configFull, repo.GetID()),
				},
				{
					ResourceName:      "github_actions_organization_permissions.test",
					ImportState:       true,
					ImportStateVerify: true,
				},
			},
		})
	})

	t.Run("selected_repos_unmanaged", func(t *testing.T) {
		repo := mustCreateTestRepository(t)

		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: fmt.Sprintf(`
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "selected"

  enabled_repositories_config {
    repository_ids = [%v]
  }
}`, repo.GetID()),
				},
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "selected"
}`,
					ConfigStateChecks: []statecheck.StateCheck{
						ExpectFunc(func(ctx context.Context, _ statecheck.CheckStateRequest) error {
							// Need to wait for GitHub to catch up
							time.Sleep(5 * time.Second)

							found := false
							for _, err := range testAccConf.meta.v3client.Actions.ListEnabledReposInOrgIter(ctx, testAccConf.meta.name, &github.ListOptions{PerPage: testAccConf.meta.maxPerPage}) {
								if err != nil {
									return err
								}

								found = true
								break
							}

							if !found {
								return fmt.Errorf("seleced repositories no longer set")
							}

							return nil
						}),
					},
				},
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "selected"

  enabled_repositories_config {
    repository_ids = []
  }
}`,
					ConfigStateChecks: []statecheck.StateCheck{
						ExpectFunc(func(ctx context.Context, _ statecheck.CheckStateRequest) error {
							// Need to wait for GitHub to catch up
							time.Sleep(5 * time.Second)

							found := false
							for _, err := range testAccConf.meta.v3client.Actions.ListEnabledReposInOrgIter(ctx, testAccConf.meta.name, &github.ListOptions{PerPage: testAccConf.meta.maxPerPage}) {
								if err != nil {
									return err
								}

								found = true
								break
							}

							if found {
								return fmt.Errorf("seleced repositories should be empty")
							}

							return nil
						}),
					},
				},
			},
		})
	})

	t.Run("selected_allowed_actions_unmanaged", func(t *testing.T) {
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "selected"
}`,
				},
			},
		})
	})

	t.Run("disabled_actions", func(t *testing.T) {
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "none"

  allowed_actions = "all"
}`,
					ExpectError: regexp.MustCompile(regexp.QuoteMeta("allowed_actions is only valid when enabled_repositories is set to all or selected")),
				},
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "none"
}`,
				},
			},
		})
	})

	t.Run("sha_pinning_can_be_disabled", func(t *testing.T) {
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "all"

  sha_pinning_required = true
}`,
				},
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "all"

  sha_pinning_required = false
}`,
				},
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "all"

  sha_pinning_required = true
}`,
				},
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "all"
}`,
				},
			},
		})
	})

	t.Run("sha_pinning_can_be_enabled", func(t *testing.T) {
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "all"
}`,
				},
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "all"

  sha_pinning_required = true
}`,
				},
			},
		})
	})

	t.Run("invalid_repository_config_set", func(t *testing.T) {
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  enabled_repositories_config {
    repository_ids = []
  }

  allowed_actions = "all"
}`,
					ExpectError: regexp.MustCompile(regexp.QuoteMeta("enabled_repositories_config is only valid when enabled_repositories is set to selected")),
				},
			},
		})
	})

	t.Run("invalid_actions_config_set", func(t *testing.T) {
		resource.Test(t, resource.TestCase{
			ProviderFactories: providerFactories,
			Steps: []resource.TestStep{
				{
					Config: `
resource "github_actions_organization_permissions" "test" {
  enabled_repositories = "all"

  allowed_actions = "all"

  allowed_actions_config {
    github_owned_allowed = true
    patterns_allowed     = ["actions/cache@*", "actions/checkout@*"]
    verified_allowed     = true
  }
}`,
					ExpectError: regexp.MustCompile(regexp.QuoteMeta("allowed_actions_config is only valid when allowed_actions is set to selected")),
				},
			},
		})
	})
}

func TestGithubActionsOrganizationPermissionsForkPRContributorApproval(t *testing.T) {
	t.Parallel()

	t.Run("schema_validation", func(t *testing.T) {
		t.Parallel()

		attr := resourceGithubActionsOrganizationPermissions().Schema["fork_pr_contributor_approval"]
		if attr == nil {
			t.Fatal("fork_pr_contributor_approval schema attribute not found")
		}
		if !attr.Optional {
			t.Error("expected fork_pr_contributor_approval to be Optional")
		}
		if attr.ValidateDiagFunc == nil {
			t.Fatal("expected ValidateDiagFunc on fork_pr_contributor_approval")
		}

		validValues := []string{
			"first_time_contributors_new_to_github",
			"first_time_contributors",
			"all_external_contributors",
		}
		for _, val := range validValues {
			diags := attr.ValidateDiagFunc(val, cty.GetAttrPath("fork_pr_contributor_approval"))
			if diags.HasError() {
				t.Errorf("expected %q to be valid, got diagnostics: %v", val, diags)
			}
		}

		diags := attr.ValidateDiagFunc("invalid_policy", cty.GetAttrPath("fork_pr_contributor_approval"))
		if !diags.HasError() {
			t.Error("expected invalid_policy to fail validation")
		}
	})

	t.Run("create_and_update", func(t *testing.T) {
		t.Parallel()

		var receivedPolicies []string
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPut && r.URL.Path == "/orgs/test-org/actions/permissions":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/actions/permissions":
				if _, err := fmt.Fprint(w, `{"enabled_repositories":"all","allowed_actions":"all","sha_pinning_required":true}`); err != nil {
					t.Errorf("write permissions response: %v", err)
				}
			case r.Method == http.MethodPut && r.URL.Path == "/orgs/test-org/actions/permissions/fork-pr-contributor-approval":
				var body github.ContributorApprovalPermissions
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode fork-pr-contributor-approval body: %v", err)
				}
				receivedPolicies = append(receivedPolicies, body.ApprovalPolicy)
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubActionsOrganizationPermissions()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enabled_repositories":         "all",
			"allowed_actions":              "all",
			"sha_pinning_required":         true,
			"fork_pr_contributor_approval": "first_time_contributors",
		})

		if diags := resourceGithubActionsOrganizationPermissionsCreate(context.Background(), d, meta); diags.HasError() {
			t.Fatalf("Create failed: %v", diags)
		}
		if d.Id() != "test-org" {
			t.Errorf("expected resource ID test-org, got %q", d.Id())
		}

		if err := d.Set("fork_pr_contributor_approval", "all_external_contributors"); err != nil {
			t.Fatalf("set fork_pr_contributor_approval: %v", err)
		}
		if diags := resourceGithubActionsOrganizationPermissionsUpdate(context.Background(), d, meta); diags.HasError() {
			t.Fatalf("Update failed: %v", diags)
		}

		wantPolicies := []string{"first_time_contributors", "all_external_contributors"}
		if len(receivedPolicies) != len(wantPolicies) || receivedPolicies[0] != wantPolicies[0] || receivedPolicies[1] != wantPolicies[1] {
			t.Errorf("PUT approval policies: got %v, want %v", receivedPolicies, wantPolicies)
		}
	})

	t.Run("create_omitted_skips_endpoint", func(t *testing.T) {
		t.Parallel()

		var approvalCalls atomic.Int32
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPut && r.URL.Path == "/orgs/test-org/actions/permissions":
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/actions/permissions":
				if _, err := fmt.Fprint(w, `{"enabled_repositories":"all","sha_pinning_required":false}`); err != nil {
					t.Errorf("write permissions response: %v", err)
				}
			case r.URL.Path == "/orgs/test-org/actions/permissions/fork-pr-contributor-approval":
				approvalCalls.Add(1)
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubActionsOrganizationPermissions()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enabled_repositories": "all",
		})

		if diags := resourceGithubActionsOrganizationPermissionsCreate(context.Background(), d, meta); diags.HasError() {
			t.Fatalf("Create failed: %v", diags)
		}
		if diags := resourceGithubActionsOrganizationPermissionsRead(context.Background(), d, meta); diags.HasError() {
			t.Fatalf("Read failed: %v", diags)
		}
		if calls := approvalCalls.Load(); calls != 0 {
			t.Errorf("expected 0 fork-pr-contributor-approval API calls when omitted, got %d", calls)
		}
	})

	t.Run("read_sets_policy_and_handles_unavailable", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name        string
			statusCode  int
			body        string
			wantPolicy  string
			wantErrDiag bool
		}{
			{
				name:       "reads_updated_policy",
				statusCode: http.StatusOK,
				body:       `{"approval_policy":"all_external_contributors"}`,
				wantPolicy: "all_external_contributors",
			},
			{
				name:       "ignores_403_forbidden",
				statusCode: http.StatusForbidden,
				body:       `{"message":"Resource not accessible by integration"}`,
				wantPolicy: "first_time_contributors",
			},
			{
				name:       "ignores_404_not_found",
				statusCode: http.StatusNotFound,
				body:       `{"message":"Not Found"}`,
				wantPolicy: "first_time_contributors",
			},
			{
				name:        "returns_500_error",
				statusCode:  http.StatusInternalServerError,
				body:        `{"message":"Internal Server Error"}`,
				wantPolicy:  "first_time_contributors",
				wantErrDiag: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					switch {
					case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/actions/permissions":
						if _, err := fmt.Fprint(w, `{"enabled_repositories":"all","sha_pinning_required":false}`); err != nil {
							t.Errorf("write permissions response: %v", err)
						}
					case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/actions/permissions/fork-pr-contributor-approval":
						w.WriteHeader(tc.statusCode)
						if _, err := fmt.Fprint(w, tc.body); err != nil {
							t.Errorf("write approval response: %v", err)
						}
					default:
						t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
						w.WriteHeader(http.StatusNotFound)
					}
				})

				meta := newTestOrgOwner(t, handler)
				res := resourceGithubActionsOrganizationPermissions()
				d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
					"enabled_repositories":         "all",
					"fork_pr_contributor_approval": "first_time_contributors",
				})
				d.SetId("test-org")

				diags := resourceGithubActionsOrganizationPermissionsRead(context.Background(), d, meta)
				if diags.HasError() != tc.wantErrDiag {
					t.Fatalf("Read error=%v, want %v (diags=%v)", diags.HasError(), tc.wantErrDiag, diags)
				}
				if got, _ := d.Get("fork_pr_contributor_approval").(string); got != tc.wantPolicy {
					t.Errorf("fork_pr_contributor_approval: got %q, want %q", got, tc.wantPolicy)
				}
			})
		}
	})

	t.Run("import_reads_policy", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/actions/permissions":
				if _, err := fmt.Fprint(w, `{"enabled_repositories":"all","allowed_actions":"all","sha_pinning_required":true}`); err != nil {
					t.Errorf("write permissions response: %v", err)
				}
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/actions/permissions/fork-pr-contributor-approval":
				if _, err := fmt.Fprint(w, `{"approval_policy":"first_time_contributors_new_to_github"}`); err != nil {
					t.Errorf("write approval response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubActionsOrganizationPermissions()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("test-org")

		imported, err := resourceGithubActionsOrganizationPermissionsImport(context.Background(), d, meta)
		if err != nil {
			t.Fatalf("Import failed: %v", err)
		}
		if len(imported) != 1 {
			t.Fatalf("expected 1 imported resource, got %d", len(imported))
		}
		if got, _ := imported[0].Get("fork_pr_contributor_approval").(string); got != "first_time_contributors_new_to_github" {
			t.Errorf("imported fork_pr_contributor_approval: got %q, want %q", got, "first_time_contributors_new_to_github")
		}
	})
}

func newTestOrgOwner(t *testing.T, handler http.Handler) *Owner {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	baseURL := server.URL + "/"
	client, err := github.NewClient(github.WithHTTPClient(server.Client()), github.WithURLs(&baseURL, nil))
	if err != nil {
		t.Fatalf("configure test GitHub client: %v", err)
	}

	return &Owner{
		name:           "test-org",
		v3client:       client,
		IsOrganization: true,
	}
}
