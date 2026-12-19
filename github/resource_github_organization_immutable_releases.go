package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const (
	immutableReleasesPolicyAll      = "all"
	immutableReleasesPolicyNone     = "none"
	immutableReleasesPolicySelected = "selected"
)

func resourceGithubOrganizationImmutableReleases() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceGithubOrganizationImmutableReleasesCreate,
		ReadContext:   resourceGithubOrganizationImmutableReleasesRead,
		UpdateContext: resourceGithubOrganizationImmutableReleasesUpdate,
		DeleteContext: resourceGithubOrganizationImmutableReleasesDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceGithubOrganizationImmutableReleasesImport,
		},

		CustomizeDiff: diffGithubOrganizationImmutableReleases,

		Description: "Resource to manage the GitHub organization immutable releases policy.",

		Schema: map[string]*schema.Schema{
			"enforced_repositories": {
				Type:     schema.TypeString,
				Required: true,
				Description: "Policy that controls which repositories in the organization enforce immutable releases; " +
					"must be one of `all`, `none`, or `selected`.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
					immutableReleasesPolicyAll,
					immutableReleasesPolicyNone,
					immutableReleasesPolicySelected,
				}, false)),
			},
			"selected_repository_ids": {
				Type:     schema.TypeSet,
				Optional: true,
				Elem:     &schema.Schema{Type: schema.TypeInt},
				Description: "Set of repository IDs to enforce immutable releases on when `enforced_repositories` is `selected`. " +
					"Only valid when `enforced_repositories` is `selected`.",
			},
		},
	}
}

func diffGithubOrganizationImmutableReleases(_ context.Context, diff *schema.ResourceDiff, _ any) error {
	if !diff.NewValueKnown("enforced_repositories") || !diff.NewValueKnown("selected_repository_ids") {
		return nil
	}

	enforced, _ := diff.Get("enforced_repositories").(string)
	selectedSet, _ := diff.Get("selected_repository_ids").(*schema.Set)
	if enforced != immutableReleasesPolicySelected && selectedSet != nil && selectedSet.Len() > 0 {
		return fmt.Errorf("selected_repository_ids is only valid when enforced_repositories is set to %q", immutableReleasesPolicySelected)
	}

	return nil
}

func resourceGithubOrganizationImmutableReleasesCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	if ok, diags := checkOrganizationOK(meta); !ok {
		return diags
	}

	if err := applyOrganizationImmutableReleases(ctx, meta, d); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(meta.name)

	return resourceGithubOrganizationImmutableReleasesRead(ctx, d, m)
}

func resourceGithubOrganizationImmutableReleasesUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	if ok, diags := checkOrganizationOK(meta); !ok {
		return diags
	}

	if err := applyOrganizationImmutableReleases(ctx, meta, d); err != nil {
		return diag.FromErr(err)
	}

	return resourceGithubOrganizationImmutableReleasesRead(ctx, d, m)
}

func resourceGithubOrganizationImmutableReleasesRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	if ok, diags := checkOrganizationOK(meta); !ok {
		return diags
	}

	settings, _, err := meta.v3client.Organizations.GetImmutableReleasesSettings(ctx, meta.name)
	if err != nil {
		if isHTTPNotFound(err) {
			d.SetId("")
			return nil
		}

		return diag.FromErr(fmt.Errorf("read organization immutable releases settings: %w", err))
	}

	enforced := settings.GetEnforcedRepositories()
	if err := d.Set("enforced_repositories", enforced); err != nil {
		return diag.FromErr(err)
	}

	if enforced != immutableReleasesPolicySelected {
		if err := d.Set("selected_repository_ids", []int{}); err != nil {
			return diag.FromErr(err)
		}

		return nil
	}

	repoIDs, err := listImmutableReleaseRepositoryIDs(ctx, meta)
	if err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("selected_repository_ids", repoIDs); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func resourceGithubOrganizationImmutableReleasesDelete(ctx context.Context, _ *schema.ResourceData, m any) diag.Diagnostics {
	meta, _ := m.(*Owner)
	if ok, diags := checkOrganizationOK(meta); !ok {
		return diags
	}

	none := immutableReleasesPolicyNone
	policy := github.ImmutableReleasePolicy{
		EnforcedRepositories: &none,
	}
	if _, err := meta.v3client.Organizations.UpdateImmutableReleasesSettings(ctx, meta.name, policy); err != nil {
		if isHTTPNotFound(err) {
			return nil
		}

		return diag.FromErr(fmt.Errorf("reset organization immutable releases settings: %w", err))
	}

	return nil
}

func resourceGithubOrganizationImmutableReleasesImport(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	meta, _ := m.(*Owner)
	if meta == nil || !meta.IsOrganization {
		return nil, fmt.Errorf("import organization immutable releases: provider must be configured for an organization")
	}

	if d.Id() != meta.name {
		return nil, fmt.Errorf("import organization immutable releases: invalid id %q, expected %q", d.Id(), meta.name)
	}

	settings, _, err := meta.v3client.Organizations.GetImmutableReleasesSettings(ctx, meta.name)
	if err != nil {
		return nil, fmt.Errorf("import organization immutable releases: %w", err)
	}

	enforced := settings.GetEnforcedRepositories()
	if err := d.Set("enforced_repositories", enforced); err != nil {
		return nil, err
	}

	repoIDs := []int{}
	if enforced == immutableReleasesPolicySelected {
		repoIDs, err = listImmutableReleaseRepositoryIDs(ctx, meta)
		if err != nil {
			return nil, fmt.Errorf("import organization immutable releases: %w", err)
		}
	}

	if err := d.Set("selected_repository_ids", repoIDs); err != nil {
		return nil, err
	}

	return []*schema.ResourceData{d}, nil
}

func applyOrganizationImmutableReleases(ctx context.Context, meta *Owner, d *schema.ResourceData) error {
	enforced, _ := d.Get("enforced_repositories").(string)
	repoIDs := extractSortedRepositoryIDs(d)
	if enforced != immutableReleasesPolicySelected && len(repoIDs) > 0 {
		return fmt.Errorf("selected_repository_ids is only valid when enforced_repositories is set to %q", immutableReleasesPolicySelected)
	}

	policy := github.ImmutableReleasePolicy{
		EnforcedRepositories: &enforced,
	}
	if enforced == immutableReleasesPolicySelected && len(repoIDs) > 0 {
		policy.SelectedRepositoryIDs = repoIDs
	}

	if _, err := meta.v3client.Organizations.UpdateImmutableReleasesSettings(ctx, meta.name, policy); err != nil {
		return fmt.Errorf("update organization immutable releases settings: %w", err)
	}

	if enforced == immutableReleasesPolicySelected && len(repoIDs) == 0 && d.HasChange("selected_repository_ids") {
		if _, err := meta.v3client.Organizations.SetImmutableReleaseRepositories(ctx, meta.name, []int64{}); err != nil {
			return fmt.Errorf("clear organization immutable releases repositories: %w", err)
		}
	}

	return nil
}

func isHTTPNotFound(err error) bool {
	var ghErr *github.ErrorResponse
	return errors.As(err, &ghErr) && ghErr.Response != nil && ghErr.Response.StatusCode == http.StatusNotFound
}

func extractSortedRepositoryIDs(d *schema.ResourceData) []int64 {
	selectedSet, _ := d.Get("selected_repository_ids").(*schema.Set)
	if selectedSet == nil || selectedSet.Len() == 0 {
		return nil
	}

	repoIDs := make([]int64, 0, selectedSet.Len())
	for _, raw := range selectedSet.List() {
		id, _ := raw.(int)
		repoIDs = append(repoIDs, int64(id))
	}

	slices.Sort(repoIDs)

	return repoIDs
}

func listImmutableReleaseRepositoryIDs(ctx context.Context, meta *Owner) ([]int, error) {
	opts := &github.ListOptions{PerPage: meta.maxPerPage}
	repoIDs := []int{}

	for repo, err := range meta.v3client.Organizations.ListImmutableReleaseRepositoriesIter(ctx, meta.name, opts) {
		if err != nil {
			return nil, fmt.Errorf("list organization immutable releases repositories: %w", err)
		}

		repoIDs = append(repoIDs, int(repo.GetID()))
	}

	slices.Sort(repoIDs)

	return repoIDs, nil
}
