package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestGithubOrganizationImmutableReleases(t *testing.T) {
	t.Parallel()

	t.Run("create_enforces_all_repositories", func(t *testing.T) {
		t.Parallel()

		var putBody map[string]any
		enforced := "none"

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPut && r.URL.Path == "/orgs/test-org/settings/immutable-releases":
				if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
					t.Errorf("decode PUT body: %v", err)
				}
				enforced, _ = putBody["enforced_repositories"].(string)
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/settings/immutable-releases":
				if _, err := fmt.Fprintf(w, `{"enforced_repositories":%q}`, enforced); err != nil {
					t.Errorf("write GET response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories": "all",
		})

		diags := resourceGithubOrganizationImmutableReleasesCreate(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Create failed: %v", diags)
		}

		if got, want := d.Id(), "test-org"; got != want {
			t.Errorf("Id: got %q, want %q", got, want)
		}
		if got, _ := putBody["enforced_repositories"].(string); got != "all" {
			t.Errorf("PUT enforced_repositories: got %q, want %q", got, "all")
		}
		if _, hasIDs := putBody["selected_repository_ids"]; hasIDs {
			t.Errorf("PUT body unexpectedly included selected_repository_ids: %#v", putBody)
		}
		if got, _ := d.Get("enforced_repositories").(string); got != "all" {
			t.Errorf("state enforced_repositories: got %q, want %q", got, "all")
		}
	})

	t.Run("create_selected_sends_sorted_repo_ids_and_reads_paginated_list", func(t *testing.T) {
		t.Parallel()

		var putBody struct {
			EnforcedRepositories  string  `json:"enforced_repositories"`
			SelectedRepositoryIDs []int64 `json:"selected_repository_ids"`
		}

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPut && r.URL.Path == "/orgs/test-org/settings/immutable-releases":
				if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
					t.Errorf("decode PUT body: %v", err)
				}
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/settings/immutable-releases":
				if _, err := fmt.Fprint(w, `{"enforced_repositories":"selected"}`); err != nil {
					t.Errorf("write GET settings response: %v", err)
				}
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/settings/immutable-releases/repositories":
				page := r.URL.Query().Get("page")
				if page == "" || page == "1" {
					w.Header().Set("Link", fmt.Sprintf(`<http://%s/orgs/test-org/settings/immutable-releases/repositories?page=2>; rel="next"`, r.Host))
					if _, err := fmt.Fprint(w, `{"total_count":2,"repositories":[{"id":202}]}`); err != nil {
						t.Errorf("write page 1 response: %v", err)
					}
					return
				}
				if _, err := fmt.Fprint(w, `{"total_count":2,"repositories":[{"id":101}]}`); err != nil {
					t.Errorf("write page 2 response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories":   "selected",
			"selected_repository_ids": []any{202, 101},
		})

		diags := resourceGithubOrganizationImmutableReleasesCreate(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Create failed: %v", diags)
		}

		if putBody.EnforcedRepositories != "selected" {
			t.Errorf("PUT enforced_repositories: got %q, want %q", putBody.EnforcedRepositories, "selected")
		}
		if !slices.Equal(putBody.SelectedRepositoryIDs, []int64{101, 202}) {
			t.Errorf("PUT selected_repository_ids: got %v, want [101 202]", putBody.SelectedRepositoryIDs)
		}

		gotIDs := extractSortedRepositoryIDs(d)
		if !slices.Equal(gotIDs, []int64{101, 202}) {
			t.Errorf("state selected_repository_ids: got %v, want [101 202]", gotIDs)
		}
	})

	t.Run("read_selected_detects_empty_to_nonempty_drift", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/settings/immutable-releases":
				if _, err := fmt.Fprint(w, `{"enforced_repositories":"selected"}`); err != nil {
					t.Errorf("write GET settings response: %v", err)
				}
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/settings/immutable-releases/repositories":
				if _, err := fmt.Fprint(w, `{"total_count":1,"repositories":[{"id":303}]}`); err != nil {
					t.Errorf("write GET repos response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories": "selected",
		})
		d.SetId("test-org")

		diags := resourceGithubOrganizationImmutableReleasesRead(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Read failed: %v", diags)
		}
		if got, _ := d.Get("enforced_repositories").(string); got != "selected" {
			t.Errorf("enforced_repositories: got %q, want %q", got, "selected")
		}
		if got := extractSortedRepositoryIDs(d); !slices.Equal(got, []int64{303}) {
			t.Errorf("state selected_repository_ids: got %v, want [303]", got)
		}
	})

	t.Run("create_rejects_selected_ids_when_policy_not_selected", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("unexpected request before validation failure: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories":   "all",
			"selected_repository_ids": []any{101},
		})

		if diags := resourceGithubOrganizationImmutableReleasesCreate(context.Background(), d, meta); !diags.HasError() {
			t.Fatal("expected error for selected_repository_ids with enforced_repositories=all, got nil")
		}
	})

	t.Run("read_and_delete_handle_404_gracefully", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, `{"message":"Not Found"}`)
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories": "all",
		})
		d.SetId("test-org")

		if diags := resourceGithubOrganizationImmutableReleasesRead(context.Background(), d, meta); diags.HasError() {
			t.Fatalf("Read on 404 failed: %v", diags)
		}
		if d.Id() != "" {
			t.Errorf("Read on 404 should clear Id, got %q", d.Id())
		}

		d.SetId("test-org")
		if diags := resourceGithubOrganizationImmutableReleasesDelete(context.Background(), d, meta); diags.HasError() {
			t.Fatalf("Delete on 404 failed: %v", diags)
		}
	})

	t.Run("delete_resets_enforced_repositories_to_none", func(t *testing.T) {
		t.Parallel()

		var putBody map[string]any
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut && r.URL.Path == "/orgs/test-org/settings/immutable-releases" {
				if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
					t.Errorf("decode PUT body: %v", err)
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories": "all",
		})
		d.SetId("test-org")

		diags := resourceGithubOrganizationImmutableReleasesDelete(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Delete failed: %v", diags)
		}
		if got, _ := putBody["enforced_repositories"].(string); got != "none" {
			t.Errorf("DELETE PUT enforced_repositories: got %q, want %q", got, "none")
		}
	})

	t.Run("import_selected_populates_repository_ids", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/settings/immutable-releases":
				if _, err := fmt.Fprint(w, `{"enforced_repositories":"selected"}`); err != nil {
					t.Errorf("write GET settings: %v", err)
				}
			case r.Method == http.MethodGet && r.URL.Path == "/orgs/test-org/settings/immutable-releases/repositories":
				if _, err := fmt.Fprint(w, `{"total_count":2,"repositories":[{"id":55},{"id":12}]}`); err != nil {
					t.Errorf("write GET repos: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := res.TestResourceData()
		d.SetId("test-org")

		imported, err := resourceGithubOrganizationImmutableReleasesImport(context.Background(), d, meta)
		if err != nil {
			t.Fatalf("Import failed: %v", err)
		}
		if len(imported) != 1 {
			t.Fatalf("expected 1 imported resource, got %d", len(imported))
		}
		if got, _ := imported[0].Get("enforced_repositories").(string); got != "selected" {
			t.Errorf("imported enforced_repositories: got %q, want %q", got, "selected")
		}
		if got := extractSortedRepositoryIDs(imported[0]); !slices.Equal(got, []int64{12, 55}) {
			t.Errorf("imported selected_repository_ids: got %v, want [12 55]", got)
		}
	})

	t.Run("import_rejects_mismatched_org_id", func(t *testing.T) {
		t.Parallel()

		meta := newTestOrgOwner(t, http.NotFoundHandler())
		res := resourceGithubOrganizationImmutableReleases()
		d := res.TestResourceData()
		d.SetId("other-org")

		if _, err := resourceGithubOrganizationImmutableReleasesImport(context.Background(), d, meta); err == nil {
			t.Fatal("expected error for mismatched org id, got nil")
		}
	})

	t.Run("create_rejects_non_organization_owner", func(t *testing.T) {
		t.Parallel()

		meta := newTestOrgOwner(t, http.NotFoundHandler())
		meta.IsOrganization = false

		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories": "all",
		})

		if diags := resourceGithubOrganizationImmutableReleasesCreate(context.Background(), d, meta); !diags.HasError() {
			t.Fatal("expected error for non-organization owner, got nil")
		}
	})

	t.Run("http_error_propagates_with_operation_context", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"message":"Resource not accessible by integration"}`)
		})

		meta := newTestOrgOwner(t, handler)
		res := resourceGithubOrganizationImmutableReleases()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enforced_repositories": "all",
		})

		diags := resourceGithubOrganizationImmutableReleasesCreate(context.Background(), d, meta)
		if !diags.HasError() {
			t.Fatal("expected error on HTTP 403, got nil")
		}
	})

	t.Run("schema_validates_enforced_repositories_values", func(t *testing.T) {
		t.Parallel()

		res := resourceGithubOrganizationImmutableReleases()
		validate := res.Schema["enforced_repositories"].ValidateDiagFunc
		for _, valid := range []string{"all", "none", "selected"} {
			if diags := validate(valid, nil); diags.HasError() {
				t.Errorf("expected %q to be valid, got %v", valid, diags)
			}
		}
		if diags := validate("invalid", nil); !diags.HasError() {
			t.Error("expected invalid policy to fail validation")
		}
	})
}
