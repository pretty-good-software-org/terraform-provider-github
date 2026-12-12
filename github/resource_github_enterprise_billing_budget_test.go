package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestEnterpriseBillingBudget(t *testing.T) {
	t.Parallel()

	t.Run("create_enterprise_budget_and_empty_recipients", func(t *testing.T) {
		t.Parallel()

		var gotBody map[string]any
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodPost || r.URL.Path != "/enterprises/test-ent/settings/billing/budgets" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}

			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				t.Errorf("decode create body: %v", err)
			}

			if _, err := fmt.Fprint(w, `{
				"message": "Budget successfully created.",
				"budget": {
					"id": "f5236c62-157f-4d8f-a79e-ffb91058ee97",
					"budget_type": "ProductPricing",
					"budget_product_sku": "actions",
					"budget_scope": "enterprise",
					"budget_entity_name": "",
					"budget_amount": 200,
					"prevent_further_usage": true,
					"budget_alerting": {
						"will_alert": false,
						"alert_recipients": []
					}
				}
			}`); err != nil {
				t.Errorf("write create response: %v", err)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseBillingBudget()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enterprise_slug":       "test-ent",
			"budget_type":           "ProductPricing",
			"budget_product_sku":    "actions",
			"budget_scope":          "enterprise",
			"budget_amount":         200,
			"prevent_further_usage": true,
			"budget_alerting": []any{
				map[string]any{
					"will_alert":       false,
					"alert_recipients": []any{},
				},
			},
		})

		diags := resourceGithubEnterpriseBillingBudgetCreate(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Create failed: %v", diags)
		}

		if got, want := d.Id(), "test-ent:f5236c62-157f-4d8f-a79e-ffb91058ee97"; got != want {
			t.Errorf("Id: got %q, want %q", got, want)
		}
		if got, _ := d.Get("budget_id").(string); got != "f5236c62-157f-4d8f-a79e-ffb91058ee97" {
			t.Errorf("budget_id: got %q, want %q", got, "f5236c62-157f-4d8f-a79e-ffb91058ee97")
		}
		if got, _ := d.Get("budget_amount").(int); got != 200 {
			t.Errorf("budget_amount: got %d, want 200", got)
		}

		// Verify alert_recipients is explicitly sent as [] (not omitted or null).
		alerting, ok := gotBody["budget_alerting"].(map[string]any)
		if !ok {
			t.Fatalf("expected budget_alerting object in request body, got %#v", gotBody["budget_alerting"])
		}
		recipients, ok := alerting["alert_recipients"].([]any)
		if !ok {
			t.Fatalf("expected alert_recipients array in request body, got %#v", alerting["alert_recipients"])
		}
		if len(recipients) != 0 {
			t.Errorf("expected empty alert_recipients, got %v", recipients)
		}
	})

	t.Run("create_user_scoped_budget_with_expiration", func(t *testing.T) {
		t.Parallel()

		var gotBody map[string]any
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodPost || r.URL.Path != "/enterprises/test-ent/settings/billing/budgets" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}

			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				t.Errorf("decode create body: %v", err)
			}

			if _, err := fmt.Fprint(w, `{
				"message": "Budget successfully created.",
				"budget": {
					"id": "u-budget-1",
					"budget_type": "BundlePricing",
					"budget_product_sku": "ai_credits",
					"budget_scope": "user",
					"budget_entity_name": "",
					"budget_amount": 30,
					"prevent_further_usage": true,
					"budget_alerting": {
						"will_alert": false,
						"alert_recipients": []
					},
					"user": "octocat",
					"expires_at": "2027-06-01"
				}
			}`); err != nil {
				t.Errorf("write create response: %v", err)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseBillingBudget()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enterprise_slug":       "test-ent",
			"budget_type":           "BundlePricing",
			"budget_product_sku":    "ai_credits",
			"budget_scope":          "user",
			"budget_amount":         30,
			"prevent_further_usage": true,
			"user":                  "octocat",
			"expires_at":            "2027-06-01",
			"budget_alerting": []any{
				map[string]any{
					"will_alert": false,
				},
			},
		})

		diags := resourceGithubEnterpriseBillingBudgetCreate(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Create failed: %v", diags)
		}

		if got, _ := gotBody["user"].(string); got != "octocat" {
			t.Errorf("request user: got %q, want %q", got, "octocat")
		}
		if got, _ := gotBody["expires_at"].(string); got != "2027-06-01" {
			t.Errorf("request expires_at: got %q, want %q", got, "2027-06-01")
		}
		if got, _ := d.Get("user").(string); got != "octocat" {
			t.Errorf("state user: got %q, want %q", got, "octocat")
		}
		if got, _ := d.Get("expires_at").(string); got != "2027-06-01" {
			t.Errorf("state expires_at: got %q, want %q", got, "2027-06-01")
		}
	})

	t.Run("read_hydrates_state", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodGet || r.URL.Path != "/enterprises/test-ent/settings/billing/budgets/b-123" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}

			if _, err := fmt.Fprint(w, `{
				"id": "b-123",
				"budget_type": "SkuPricing",
				"budget_product_sku": "actions_linux",
				"budget_scope": "organization",
				"budget_entity_name": "my-org",
				"budget_amount": 500,
				"prevent_further_usage": false,
				"budget_alerting": {
					"will_alert": true,
					"alert_recipients": ["mona", "lisa"]
				}
			}`); err != nil {
				t.Errorf("write read response: %v", err)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseBillingBudget()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("test-ent:b-123")

		diags := resourceGithubEnterpriseBillingBudgetRead(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Read failed: %v", diags)
		}

		if got, _ := d.Get("enterprise_slug").(string); got != "test-ent" {
			t.Errorf("enterprise_slug: got %q, want %q", got, "test-ent")
		}
		if got, _ := d.Get("budget_id").(string); got != "b-123" {
			t.Errorf("budget_id: got %q, want %q", got, "b-123")
		}
		if got, _ := d.Get("budget_type").(string); got != "SkuPricing" {
			t.Errorf("budget_type: got %q, want %q", got, "SkuPricing")
		}
		if got, _ := d.Get("budget_product_sku").(string); got != "actions_linux" {
			t.Errorf("budget_product_sku: got %q, want %q", got, "actions_linux")
		}
		if got, _ := d.Get("budget_scope").(string); got != "organization" {
			t.Errorf("budget_scope: got %q, want %q", got, "organization")
		}
		if got, _ := d.Get("budget_entity_name").(string); got != "my-org" {
			t.Errorf("budget_entity_name: got %q, want %q", got, "my-org")
		}
		if got, _ := d.Get("budget_amount").(int); got != 500 {
			t.Errorf("budget_amount: got %d, want 500", got)
		}
		if got, _ := d.Get("prevent_further_usage").(bool); got {
			t.Errorf("prevent_further_usage: got true, want false")
		}

		alertingList, ok := d.Get("budget_alerting").([]any)
		if !ok || len(alertingList) != 1 {
			t.Fatalf("budget_alerting: got %#v, want 1 item", d.Get("budget_alerting"))
		}
		alertingMap, ok := alertingList[0].(map[string]any)
		if !ok {
			t.Fatalf("budget_alerting[0]: unexpected type %T", alertingList[0])
		}
		if got, _ := alertingMap["will_alert"].(bool); !got {
			t.Errorf("will_alert: got false, want true")
		}
		recipientSet, ok := alertingMap["alert_recipients"].(*schema.Set)
		if !ok {
			t.Fatalf("alert_recipients: unexpected type %T", alertingMap["alert_recipients"])
		}
		gotRecipients := make([]string, 0, recipientSet.Len())
		for _, item := range recipientSet.List() {
			if s, ok := item.(string); ok {
				gotRecipients = append(gotRecipients, s)
			}
		}
		slices.Sort(gotRecipients)
		if want := []string{"lisa", "mona"}; !slices.Equal(gotRecipients, want) {
			t.Errorf("alert_recipients: got %v, want %v", gotRecipients, want)
		}
	})

	t.Run("read_404_clears_id", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			if _, err := fmt.Fprint(w, `{"message":"Not Found"}`); err != nil {
				t.Errorf("write 404 response: %v", err)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseBillingBudget()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("test-ent:deleted-id")

		diags := resourceGithubEnterpriseBillingBudgetRead(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Read on 404 should not error, got: %v", diags)
		}
		if d.Id() != "" {
			t.Errorf("expected empty ID after 404, got %q", d.Id())
		}
	})

	t.Run("read_500_returns_error", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			if _, err := fmt.Fprint(w, `{"message":"Internal Server Error"}`); err != nil {
				t.Errorf("write 500 response: %v", err)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseBillingBudget()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("test-ent:b-123")

		diags := resourceGithubEnterpriseBillingBudgetRead(context.Background(), d, meta)
		if !diags.HasError() {
			t.Fatal("expected Read error on 500, got nil")
		}
		if d.Id() != "test-ent:b-123" {
			t.Errorf("expected ID to remain intact on 500, got %q", d.Id())
		}
	})

	t.Run("update_patches_budget", func(t *testing.T) {
		t.Parallel()

		var gotBody map[string]any
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodPatch || r.URL.Path != "/enterprises/test-ent/settings/billing/budgets/b-123" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}

			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				t.Errorf("decode patch body: %v", err)
			}

			if _, err := fmt.Fprint(w, `{
				"message": "Budget successfully updated.",
				"budget": {
					"id": "b-123",
					"budget_type": "ProductPricing",
					"budget_product_sku": "actions",
					"budget_scope": "enterprise",
					"budget_entity_name": "",
					"budget_amount": 750,
					"prevent_further_usage": false,
					"budget_alerting": {
						"will_alert": true,
						"alert_recipients": ["alice", "bob"]
					}
				}
			}`); err != nil {
				t.Errorf("write patch response: %v", err)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseBillingBudget()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enterprise_slug":       "test-ent",
			"budget_type":           "ProductPricing",
			"budget_product_sku":    "actions",
			"budget_scope":          "enterprise",
			"budget_amount":         750,
			"prevent_further_usage": false,
			"budget_alerting": []any{
				map[string]any{
					"will_alert":       true,
					"alert_recipients": []any{"bob", "alice"},
				},
			},
		})
		d.SetId("test-ent:b-123")

		diags := resourceGithubEnterpriseBillingBudgetUpdate(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Update failed: %v", diags)
		}

		if got, _ := gotBody["budget_amount"].(float64); got != 750 {
			t.Errorf("patch budget_amount: got %v, want 750", gotBody["budget_amount"])
		}
		if got, _ := gotBody["prevent_further_usage"].(bool); got {
			t.Errorf("patch prevent_further_usage: got true, want false")
		}
		if _, hasExpires := gotBody["expires_at"]; hasExpires {
			t.Errorf("expected expires_at to be omitted when unchanged, got %v", gotBody["expires_at"])
		}
		alerting, ok := gotBody["budget_alerting"].(map[string]any)
		if !ok {
			t.Fatalf("expected budget_alerting object, got %#v", gotBody["budget_alerting"])
		}
		rawRecipients, _ := alerting["alert_recipients"].([]any)
		gotRecipients := make([]string, 0, len(rawRecipients))
		for _, r := range rawRecipients {
			if s, ok := r.(string); ok {
				gotRecipients = append(gotRecipients, s)
			}
		}
		if want := []string{"alice", "bob"}; !slices.Equal(gotRecipients, want) {
			t.Errorf("patch alert_recipients: got %v, want sorted %v", gotRecipients, want)
		}
		if got, _ := d.Get("budget_amount").(int); got != 750 {
			t.Errorf("state budget_amount: got %d, want 750", got)
		}
	})

	t.Run("delete_handles_200_and_404_idempotently", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name        string
			statusCode  int
			body        string
			wantErrDiag bool
		}{
			{
				name:       "200_ok",
				statusCode: http.StatusOK,
				body:       `{"message":"Budget successfully deleted.","budget_id":"b-123"}`,
			},
			{
				name:       "404_idempotent",
				statusCode: http.StatusNotFound,
				body:       `{"message":"Not Found"}`,
			},
			{
				name:        "500_error",
				statusCode:  http.StatusInternalServerError,
				body:        `{"message":"Internal Server Error"}`,
				wantErrDiag: true,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if r.Method != http.MethodDelete || r.URL.Path != "/enterprises/test-ent/settings/billing/budgets/b-123" {
						t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					w.WriteHeader(tc.statusCode)
					if _, err := fmt.Fprint(w, tc.body); err != nil {
						t.Errorf("write delete response: %v", err)
					}
				})

				meta := newTestEnterpriseOwner(t, handler)
				res := resourceGithubEnterpriseBillingBudget()
				d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
				d.SetId("test-ent:b-123")

				diags := resourceGithubEnterpriseBillingBudgetDelete(context.Background(), d, meta)
				if diags.HasError() != tc.wantErrDiag {
					t.Fatalf("Delete error=%v, want %v (diags=%v)", diags.HasError(), tc.wantErrDiag, diags)
				}
			})
		}
	})

	t.Run("import_parses_id_and_rejects_malformed", func(t *testing.T) {
		t.Parallel()

		res := resourceGithubEnterpriseBillingBudget()

		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("my-ent:2066deda-923f-43f9-88d2-62395a28c0cd")
		imported, err := resourceGithubEnterpriseBillingBudgetImport(context.Background(), d, nil)
		if err != nil {
			t.Fatalf("Import valid ID failed: %v", err)
		}
		if len(imported) != 1 {
			t.Fatalf("expected 1 imported resource, got %d", len(imported))
		}
		if got, _ := imported[0].Get("enterprise_slug").(string); got != "my-ent" {
			t.Errorf("enterprise_slug: got %q, want %q", got, "my-ent")
		}
		if got, _ := imported[0].Get("budget_id").(string); got != "2066deda-923f-43f9-88d2-62395a28c0cd" {
			t.Errorf("budget_id: got %q, want %q", got, "2066deda-923f-43f9-88d2-62395a28c0cd")
		}

		for _, badID := range []string{"", "no-colon", "my-ent:", ":budget-id", "a:b:c"} {
			d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
			d.SetId(badID)
			if _, err := resourceGithubEnterpriseBillingBudgetImport(context.Background(), d, nil); err == nil {
				t.Errorf("expected import error for malformed ID %q, got nil", badID)
			}
		}
	})

	t.Run("schema_validation", func(t *testing.T) {
		t.Parallel()

		res := resourceGithubEnterpriseBillingBudget()

		for _, scope := range enterpriseBillingBudgetScopes {
			diags := res.Schema["budget_scope"].ValidateDiagFunc(scope, cty.GetAttrPath("budget_scope"))
			if diags.HasError() {
				t.Errorf("expected scope %q to be valid, got: %v", scope, diags)
			}
		}
		if diags := res.Schema["budget_scope"].ValidateDiagFunc("invalid_scope", cty.GetAttrPath("budget_scope")); !diags.HasError() {
			t.Errorf("expected invalid_scope to fail validation")
		}

		for _, bType := range enterpriseBillingBudgetTypes {
			diags := res.Schema["budget_type"].ValidateDiagFunc(bType, cty.GetAttrPath("budget_type"))
			if diags.HasError() {
				t.Errorf("expected budget_type %q to be valid, got: %v", bType, diags)
			}
		}
		if diags := res.Schema["budget_type"].ValidateDiagFunc("UnknownPricing", cty.GetAttrPath("budget_type")); !diags.HasError() {
			t.Errorf("expected UnknownPricing to fail validation")
		}

		if diags := res.Schema["budget_amount"].ValidateDiagFunc(0, cty.GetAttrPath("budget_amount")); diags.HasError() {
			t.Errorf("expected budget_amount 0 to be valid, got: %v", diags)
		}
		if diags := res.Schema["budget_amount"].ValidateDiagFunc(-1, cty.GetAttrPath("budget_amount")); !diags.HasError() {
			t.Errorf("expected budget_amount -1 to fail validation")
		}
	})
}

func newTestEnterpriseOwner(t *testing.T, handler http.Handler) *Owner {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	baseURL := server.URL + "/"
	client, err := github.NewClient(github.WithHTTPClient(server.Client()), github.WithURLs(&baseURL, nil))
	if err != nil {
		t.Fatalf("configure test GitHub client: %v", err)
	}

	return &Owner{
		name:     "test-ent",
		v3client: client,
	}
}
