package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var (
	enterpriseBillingBudgetScopes = []string{
		"enterprise",
		"organization",
		"repository",
		"cost_center",
		"multi_user_customer",
		"multi_user_cost_center",
		"user",
	}

	enterpriseBillingBudgetTypes = []string{
		"ProductPricing",
		"SkuPricing",
		"BundlePricing",
	}
)

type enterpriseBillingBudgetAlerting struct {
	WillAlert       bool     `json:"will_alert"`
	AlertRecipients []string `json:"alert_recipients"`
}

type enterpriseBillingBudget struct {
	ID                  string                           `json:"id,omitempty"`
	BudgetType          string                           `json:"budget_type,omitempty"`
	BudgetProductSKU    string                           `json:"budget_product_sku,omitempty"`
	BudgetScope         string                           `json:"budget_scope,omitempty"`
	BudgetEntityName    string                           `json:"budget_entity_name,omitempty"`
	BudgetAmount        int                              `json:"budget_amount"`
	PreventFurtherUsage bool                             `json:"prevent_further_usage"`
	BudgetAlerting      *enterpriseBillingBudgetAlerting `json:"budget_alerting,omitempty"`
	User                string                           `json:"user,omitempty"`
	ExpiresAt           string                           `json:"expires_at,omitempty"`
}

type enterpriseBillingBudgetCreateRequest struct {
	BudgetAmount        int                             `json:"budget_amount"`
	PreventFurtherUsage bool                            `json:"prevent_further_usage"`
	BudgetAlerting      enterpriseBillingBudgetAlerting `json:"budget_alerting"`
	BudgetScope         string                          `json:"budget_scope"`
	BudgetEntityName    string                          `json:"budget_entity_name"`
	BudgetType          string                          `json:"budget_type"`
	BudgetProductSKU    string                          `json:"budget_product_sku,omitempty"`
	User                string                          `json:"user,omitempty"`
	ExpiresAt           string                          `json:"expires_at,omitempty"`
}

type enterpriseBillingBudgetMutationResponse struct {
	Message string                   `json:"message"`
	Budget  *enterpriseBillingBudget `json:"budget"`
}

func resourceGithubEnterpriseBillingBudget() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceGithubEnterpriseBillingBudgetCreate,
		ReadContext:   resourceGithubEnterpriseBillingBudgetRead,
		UpdateContext: resourceGithubEnterpriseBillingBudgetUpdate,
		DeleteContext: resourceGithubEnterpriseBillingBudgetDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceGithubEnterpriseBillingBudgetImport,
		},

		Description: "Resource to manage a GitHub Enterprise billing budget.",

		Schema: map[string]*schema.Schema{
			"enterprise_slug": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "The slug of the enterprise.",
			},
			"budget_id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The unique identifier (UUID) of the budget.",
			},
			"budget_amount": {
				Type:             schema.TypeInt,
				Required:         true,
				Description:      "The budget amount in whole dollars. For license-based products, this represents the number of licenses.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntAtLeast(0)),
			},
			"prevent_further_usage": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "Whether to prevent additional spending once the budget is exceeded. Set to `false` for an alerting-only budget, including user-level scopes.",
			},
			"budget_scope": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				Description:      "The scope of the budget. Can be one of `enterprise`, `organization`, `repository`, `cost_center`, `multi_user_customer`, `multi_user_cost_center`, or `user`.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(enterpriseBillingBudgetScopes, false)),
			},
			"budget_entity_name": {
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Description: "The entity to apply the budget to. Expected value depends on `budget_scope`: organization login for `organization`, `owner/repo` for `repository`, cost center UUID for `cost_center` and `multi_user_cost_center`, or omitted/empty for `enterprise`, `multi_user_customer`, and `user`.",
			},
			"budget_type": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				Description:      "The type of pricing model used by the budget. Can be one of `ProductPricing`, `SkuPricing`, or `BundlePricing`.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(enterpriseBillingBudgetTypes, false)),
			},
			"budget_product_sku": {
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Description: "A single product or SKU covered by the budget (for example, `actions`, `packages`, `actions_linux`, `ai_credits`, or `premium_requests`).",
			},
			"budget_alerting": {
				Type:        schema.TypeList,
				Required:    true,
				MaxItems:    1,
				Description: "Alerting configuration for the budget.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"will_alert": {
							Type:        schema.TypeBool,
							Required:    true,
							Description: "Whether alerts are enabled for this budget.",
						},
						"alert_recipients": {
							Type:        schema.TypeSet,
							Optional:    true,
							Description: "Set of GitHub user login names who will receive budget alerts.",
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
						},
					},
				},
			},
			"user": {
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Description: "The GitHub username for `user`-scoped budgets. Required when `budget_scope` is `user`.",
			},
			"expires_at": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The date the budget will expire in `YYYY-MM-DD` format. Only supported for `user`-scoped budgets.",
			},
		},
	}
}

func resourceGithubEnterpriseBillingBudgetCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("create enterprise billing budget: unexpected provider meta type %T", m)
	}

	enterpriseSlug, _ := d.Get("enterprise_slug").(string)
	payload := expandEnterpriseBillingBudgetCreateRequest(d)

	tflog.Debug(ctx, "Creating enterprise billing budget", map[string]any{
		"enterprise":   enterpriseSlug,
		"budget_scope": payload.BudgetScope,
		"budget_type":  payload.BudgetType,
	})

	u := enterpriseBillingBudgetsURL(enterpriseSlug)
	req, err := meta.v3client.NewRequest(ctx, http.MethodPost, u, payload)
	if err != nil {
		return diag.Errorf("create enterprise billing budget: %v", err)
	}

	var resp enterpriseBillingBudgetMutationResponse
	if _, err := meta.v3client.Do(req, &resp); err != nil {
		tflog.Error(ctx, "Failed to create enterprise billing budget", map[string]any{
			"enterprise": enterpriseSlug,
			"error":      err.Error(),
		})
		return diag.Errorf("create enterprise billing budget: %v", err)
	}

	if resp.Budget == nil || resp.Budget.ID == "" {
		return diag.Errorf("create enterprise billing budget: API response did not include a budget ID")
	}

	id, err := buildID(enterpriseSlug, resp.Budget.ID)
	if err != nil {
		return diag.Errorf("create enterprise billing budget: %v", err)
	}
	d.SetId(id)

	if err := setEnterpriseBillingBudgetState(d, enterpriseSlug, resp.Budget); err != nil {
		return diag.Errorf("create enterprise billing budget: %v", err)
	}

	tflog.Info(ctx, "Created enterprise billing budget", map[string]any{
		"enterprise": enterpriseSlug,
		"budget_id":  resp.Budget.ID,
	})

	return nil
}

func resourceGithubEnterpriseBillingBudgetRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("read enterprise billing budget: unexpected provider meta type %T", m)
	}

	enterpriseSlug, budgetID, err := parseEnterpriseBillingBudgetID(d.Id())
	if err != nil {
		return diag.Errorf("read enterprise billing budget: %v", err)
	}

	tflog.Trace(ctx, "Reading enterprise billing budget", map[string]any{
		"enterprise": enterpriseSlug,
		"budget_id":  budgetID,
	})

	u := enterpriseBillingBudgetURL(enterpriseSlug, budgetID)
	req, err := meta.v3client.NewRequest(ctx, http.MethodGet, u, nil)
	if err != nil {
		return diag.Errorf("read enterprise billing budget: %v", err)
	}

	var budget enterpriseBillingBudget
	if _, err := meta.v3client.Do(req, &budget); err != nil {
		if isEnterpriseBillingBudgetNotFound(err) {
			tflog.Info(ctx, "Removing enterprise billing budget from state because it no longer exists in GitHub", map[string]any{
				"enterprise": enterpriseSlug,
				"budget_id":  budgetID,
			})
			d.SetId("")
			return nil
		}

		tflog.Error(ctx, "Failed to read enterprise billing budget", map[string]any{
			"enterprise": enterpriseSlug,
			"budget_id":  budgetID,
			"error":      err.Error(),
		})
		return diag.Errorf("read enterprise billing budget: %v", err)
	}

	if budget.ID == "" {
		budget.ID = budgetID
	}

	if err := setEnterpriseBillingBudgetState(d, enterpriseSlug, &budget); err != nil {
		return diag.Errorf("read enterprise billing budget: %v", err)
	}

	return nil
}

func resourceGithubEnterpriseBillingBudgetUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("update enterprise billing budget: unexpected provider meta type %T", m)
	}

	enterpriseSlug, budgetID, err := parseEnterpriseBillingBudgetID(d.Id())
	if err != nil {
		return diag.Errorf("update enterprise billing budget: %v", err)
	}

	payload := expandEnterpriseBillingBudgetUpdatePayload(d)

	tflog.Debug(ctx, "Updating enterprise billing budget", map[string]any{
		"enterprise": enterpriseSlug,
		"budget_id":  budgetID,
	})

	u := enterpriseBillingBudgetURL(enterpriseSlug, budgetID)
	req, err := meta.v3client.NewRequest(ctx, http.MethodPatch, u, payload)
	if err != nil {
		return diag.Errorf("update enterprise billing budget: %v", err)
	}

	var resp enterpriseBillingBudgetMutationResponse
	if _, err := meta.v3client.Do(req, &resp); err != nil {
		tflog.Error(ctx, "Failed to update enterprise billing budget", map[string]any{
			"enterprise": enterpriseSlug,
			"budget_id":  budgetID,
			"error":      err.Error(),
		})
		return diag.Errorf("update enterprise billing budget: %v", err)
	}

	if resp.Budget != nil {
		if resp.Budget.ID == "" {
			resp.Budget.ID = budgetID
		}
		if err := setEnterpriseBillingBudgetState(d, enterpriseSlug, resp.Budget); err != nil {
			return diag.Errorf("update enterprise billing budget: %v", err)
		}
	}

	tflog.Info(ctx, "Updated enterprise billing budget", map[string]any{
		"enterprise": enterpriseSlug,
		"budget_id":  budgetID,
	})

	return nil
}

func resourceGithubEnterpriseBillingBudgetDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("delete enterprise billing budget: unexpected provider meta type %T", m)
	}

	enterpriseSlug, budgetID, err := parseEnterpriseBillingBudgetID(d.Id())
	if err != nil {
		return diag.Errorf("delete enterprise billing budget: %v", err)
	}

	tflog.Debug(ctx, "Deleting enterprise billing budget", map[string]any{
		"enterprise": enterpriseSlug,
		"budget_id":  budgetID,
	})

	u := enterpriseBillingBudgetURL(enterpriseSlug, budgetID)
	req, err := meta.v3client.NewRequest(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return diag.Errorf("delete enterprise billing budget: %v", err)
	}

	if _, err := meta.v3client.Do(req, nil); err != nil {
		if isEnterpriseBillingBudgetNotFound(err) {
			tflog.Info(ctx, "Enterprise billing budget already deleted", map[string]any{
				"enterprise": enterpriseSlug,
				"budget_id":  budgetID,
			})
			return nil
		}

		tflog.Error(ctx, "Failed to delete enterprise billing budget", map[string]any{
			"enterprise": enterpriseSlug,
			"budget_id":  budgetID,
			"error":      err.Error(),
		})
		return diag.Errorf("delete enterprise billing budget: %v", err)
	}

	tflog.Info(ctx, "Deleted enterprise billing budget", map[string]any{
		"enterprise": enterpriseSlug,
		"budget_id":  budgetID,
	})

	return nil
}

func resourceGithubEnterpriseBillingBudgetImport(_ context.Context, d *schema.ResourceData, _ any) ([]*schema.ResourceData, error) {
	enterpriseSlug, budgetID, err := parseEnterpriseBillingBudgetID(d.Id())
	if err != nil {
		return nil, fmt.Errorf("import enterprise billing budget: %w", err)
	}

	if err := d.Set("enterprise_slug", enterpriseSlug); err != nil {
		return nil, fmt.Errorf("import enterprise billing budget: %w", err)
	}
	if err := d.Set("budget_id", budgetID); err != nil {
		return nil, fmt.Errorf("import enterprise billing budget: %w", err)
	}

	return []*schema.ResourceData{d}, nil
}

func enterpriseBillingBudgetsURL(enterpriseSlug string) string {
	return fmt.Sprintf("enterprises/%s/settings/billing/budgets", url.PathEscape(enterpriseSlug))
}

func enterpriseBillingBudgetURL(enterpriseSlug, budgetID string) string {
	return fmt.Sprintf("enterprises/%s/settings/billing/budgets/%s", url.PathEscape(enterpriseSlug), url.PathEscape(budgetID))
}

func parseEnterpriseBillingBudgetID(id string) (string, string, error) {
	enterpriseSlug, budgetID, err := parseID2(id)
	if err != nil || enterpriseSlug == "" || budgetID == "" || strings.Contains(budgetID, idSeparator) {
		return "", "", fmt.Errorf("invalid ID %q: expected format <enterprise_slug>:<budget_id>", id)
	}

	return enterpriseSlug, budgetID, nil
}

func isEnterpriseBillingBudgetNotFound(err error) bool {
	ghErr, ok := errors.AsType[*github.ErrorResponse](err)
	if !ok || ghErr.Response == nil {
		return false
	}

	return ghErr.Response.StatusCode == http.StatusNotFound
}

func expandEnterpriseBillingBudgetCreateRequest(d *schema.ResourceData) enterpriseBillingBudgetCreateRequest {
	budgetAmount, _ := d.Get("budget_amount").(int)
	preventFurtherUsage, _ := d.Get("prevent_further_usage").(bool)
	budgetScope, _ := d.Get("budget_scope").(string)
	budgetEntityName, _ := d.Get("budget_entity_name").(string)
	budgetType, _ := d.Get("budget_type").(string)
	budgetProductSKU, _ := d.Get("budget_product_sku").(string)
	user, _ := d.Get("user").(string)
	expiresAt, _ := d.Get("expires_at").(string)

	return enterpriseBillingBudgetCreateRequest{
		BudgetAmount:        budgetAmount,
		PreventFurtherUsage: preventFurtherUsage,
		BudgetAlerting:      expandEnterpriseBillingBudgetAlerting(d),
		BudgetScope:         budgetScope,
		BudgetEntityName:    budgetEntityName,
		BudgetType:          budgetType,
		BudgetProductSKU:    budgetProductSKU,
		User:                user,
		ExpiresAt:           expiresAt,
	}
}

func expandEnterpriseBillingBudgetUpdatePayload(d *schema.ResourceData) map[string]any {
	budgetAmount, _ := d.Get("budget_amount").(int)
	preventFurtherUsage, _ := d.Get("prevent_further_usage").(bool)

	payload := map[string]any{
		"budget_amount":         budgetAmount,
		"prevent_further_usage": preventFurtherUsage,
		"budget_alerting":       expandEnterpriseBillingBudgetAlerting(d),
	}

	if d.HasChange("expires_at") {
		expiresAt, _ := d.Get("expires_at").(string)
		if expiresAt == "" {
			payload["expires_at"] = nil
		} else {
			payload["expires_at"] = expiresAt
		}
	}

	return payload
}

func expandEnterpriseBillingBudgetAlerting(d *schema.ResourceData) enterpriseBillingBudgetAlerting {
	alerting := enterpriseBillingBudgetAlerting{
		AlertRecipients: []string{},
	}

	rawList, ok := d.Get("budget_alerting").([]any)
	if !ok || len(rawList) == 0 {
		return alerting
	}

	rawMap, ok := rawList[0].(map[string]any)
	if !ok {
		return alerting
	}

	willAlert, _ := rawMap["will_alert"].(bool)
	alerting.WillAlert = willAlert

	recipientSet, ok := rawMap["alert_recipients"].(*schema.Set)
	if !ok {
		return alerting
	}

	recipients := make([]string, 0, recipientSet.Len())
	for _, item := range recipientSet.List() {
		if recipient, ok := item.(string); ok {
			recipients = append(recipients, recipient)
		}
	}
	slices.Sort(recipients)
	alerting.AlertRecipients = recipients

	return alerting
}

func flattenEnterpriseBillingBudgetAlerting(alerting *enterpriseBillingBudgetAlerting) []any {
	if alerting == nil {
		return nil
	}

	recipients := alerting.AlertRecipients
	if recipients == nil {
		recipients = []string{}
	}

	return []any{
		map[string]any{
			"will_alert":       alerting.WillAlert,
			"alert_recipients": recipients,
		},
	}
}

func setEnterpriseBillingBudgetState(d *schema.ResourceData, enterpriseSlug string, budget *enterpriseBillingBudget) error {
	fields := []struct {
		key   string
		value any
	}{
		{"enterprise_slug", enterpriseSlug},
		{"budget_id", budget.ID},
		{"budget_type", budget.BudgetType},
		{"budget_product_sku", budget.BudgetProductSKU},
		{"budget_scope", budget.BudgetScope},
		{"budget_entity_name", budget.BudgetEntityName},
		{"budget_amount", budget.BudgetAmount},
		{"prevent_further_usage", budget.PreventFurtherUsage},
		{"budget_alerting", flattenEnterpriseBillingBudgetAlerting(budget.BudgetAlerting)},
		{"expires_at", budget.ExpiresAt},
	}

	for _, f := range fields {
		if err := d.Set(f.key, f.value); err != nil {
			return fmt.Errorf("set %s: %w", f.key, err)
		}
	}

	if budget.User != "" {
		if err := d.Set("user", budget.User); err != nil {
			return fmt.Errorf("set user: %w", err)
		}
	}

	return nil
}
