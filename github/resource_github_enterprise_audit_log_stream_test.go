package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestGithubEnterpriseAuditLogStream(t *testing.T) {
	t.Parallel()

	t.Run("create_fetches_stream_key_and_creates_s3_oidc_stream", func(t *testing.T) {
		t.Parallel()

		var gotKeyRequest bool
		var gotBody map[string]any

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/enterprises/test-ent/audit-log/stream-key":
				gotKeyRequest = true
				if _, err := fmt.Fprint(w, `{"key_id":"key-42","key":"public-key-value"}`); err != nil {
					t.Errorf("write stream-key response: %v", err)
				}
			case r.Method == http.MethodPost && r.URL.Path == "/enterprises/test-ent/audit-log/streams":
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("decode create body: %v", err)
				}
				if _, err := fmt.Fprint(w, `{
					"id": 12345,
					"stream_type": "Amazon S3",
					"stream_details": "audit-logs-bucket",
					"enabled": true,
					"created_at": "2026-12-12T10:00:00Z",
					"updated_at": "2026-12-12T10:00:00Z",
					"paused_at": null
				}`); err != nil {
					t.Errorf("write create response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseAuditLogStream()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enterprise":  "test-ent",
			"enabled":     true,
			"stream_type": "Amazon S3",
			"amazon_s3_oidc": []any{
				map[string]any{
					"bucket":   "audit-logs-bucket",
					"region":   "us-east-1",
					"arn_role": "arn:aws:iam::123456789012:role/github-audit-stream",
				},
			},
		})

		diags := resourceGithubEnterpriseAuditLogStreamCreate(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Create failed: %v", diags)
		}

		if !gotKeyRequest {
			t.Fatal("expected GET /enterprises/test-ent/audit-log/stream-key before create")
		}
		if got, want := d.Id(), "test-ent/12345"; got != want {
			t.Errorf("Id: got %q, want %q", got, want)
		}
		if got, _ := d.Get("stream_id").(int); got != 12345 {
			t.Errorf("stream_id: got %d, want 12345", got)
		}
		if got, _ := d.Get("stream_type").(string); got != "Amazon S3" {
			t.Errorf("stream_type: got %q, want %q", got, "Amazon S3")
		}
		if got, _ := d.Get("stream_details").(string); got != "audit-logs-bucket" {
			t.Errorf("stream_details: got %q, want %q", got, "audit-logs-bucket")
		}
		if got, _ := d.Get("enabled").(bool); !got {
			t.Errorf("enabled: got false, want true")
		}
		if got, _ := d.Get("created_at").(string); got != "2026-12-12T10:00:00Z" {
			t.Errorf("created_at: got %q, want %q", got, "2026-12-12T10:00:00Z")
		}
		if got, _ := d.Get("updated_at").(string); got != "2026-12-12T10:00:00Z" {
			t.Errorf("updated_at: got %q, want %q", got, "2026-12-12T10:00:00Z")
		}
		if got, _ := d.Get("paused_at").(string); got != "" {
			t.Errorf("paused_at: got %q, want empty", got)
		}

		if got, _ := gotBody["stream_type"].(string); got != "Amazon S3" {
			t.Errorf("request stream_type: got %q, want %q", got, "Amazon S3")
		}
		if got, _ := gotBody["enabled"].(bool); !got {
			t.Errorf("request enabled: got false, want true")
		}
		vendor, ok := gotBody["vendor_specific"].(map[string]any)
		if !ok {
			t.Fatalf("expected vendor_specific object in request body, got %#v", gotBody["vendor_specific"])
		}
		if got, _ := vendor["bucket"].(string); got != "audit-logs-bucket" {
			t.Errorf("vendor_specific.bucket: got %q, want %q", got, "audit-logs-bucket")
		}
		if got, _ := vendor["region"].(string); got != "us-east-1" {
			t.Errorf("vendor_specific.region: got %q, want %q", got, "us-east-1")
		}
		if got, _ := vendor["key_id"].(string); got != "key-42" {
			t.Errorf("vendor_specific.key_id: got %q, want %q", got, "key-42")
		}
		if got, _ := vendor["authentication_type"].(string); got != "oidc" {
			t.Errorf("vendor_specific.authentication_type: got %q, want %q", got, "oidc")
		}
		if got, _ := vendor["arn_role"].(string); got != "arn:aws:iam::123456789012:role/github-audit-stream" {
			t.Errorf("vendor_specific.arn_role: got %q, want plaintext ARN", got)
		}
	})

	t.Run("read_hydrates_state_including_paused_at", func(t *testing.T) {
		t.Parallel()

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodGet || r.URL.Path != "/enterprises/test-ent/audit-log/streams/12345" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}

			if _, err := fmt.Fprint(w, `{
				"id": 12345,
				"stream_type": "Amazon S3",
				"stream_details": "audit-logs-bucket",
				"enabled": false,
				"created_at": "2026-12-12T10:00:00Z",
				"updated_at": "2026-12-12T11:00:00Z",
				"paused_at": "2026-12-12T11:00:00Z"
			}`); err != nil {
				t.Errorf("write read response: %v", err)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseAuditLogStream()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("test-ent/12345")

		diags := resourceGithubEnterpriseAuditLogStreamRead(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Read failed: %v", diags)
		}

		if got, _ := d.Get("enterprise").(string); got != "test-ent" {
			t.Errorf("enterprise: got %q, want %q", got, "test-ent")
		}
		if got, _ := d.Get("stream_id").(int); got != 12345 {
			t.Errorf("stream_id: got %d, want 12345", got)
		}
		if got, _ := d.Get("stream_type").(string); got != "Amazon S3" {
			t.Errorf("stream_type: got %q, want %q", got, "Amazon S3")
		}
		if got, _ := d.Get("stream_details").(string); got != "audit-logs-bucket" {
			t.Errorf("stream_details: got %q, want %q", got, "audit-logs-bucket")
		}
		if got, _ := d.Get("enabled").(bool); got {
			t.Errorf("enabled: got true, want false")
		}
		if got, _ := d.Get("paused_at").(string); got != "2026-12-12T11:00:00Z" {
			t.Errorf("paused_at: got %q, want %q", got, "2026-12-12T11:00:00Z")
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
		res := resourceGithubEnterpriseAuditLogStream()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("test-ent/999")

		diags := resourceGithubEnterpriseAuditLogStreamRead(context.Background(), d, meta)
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
		res := resourceGithubEnterpriseAuditLogStream()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("test-ent/12345")

		diags := resourceGithubEnterpriseAuditLogStreamRead(context.Background(), d, meta)
		if !diags.HasError() {
			t.Fatal("expected Read error on 500, got nil")
		}
		if d.Id() != "test-ent/12345" {
			t.Errorf("expected ID to remain intact on 500, got %q", d.Id())
		}
	})

	t.Run("update_fetches_stream_key_and_puts_stream", func(t *testing.T) {
		t.Parallel()

		var gotKeyRequest bool
		var gotBody map[string]any

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/enterprises/test-ent/audit-log/stream-key":
				gotKeyRequest = true
				if _, err := fmt.Fprint(w, `{"key_id":"key-99","key":"public-key-value"}`); err != nil {
					t.Errorf("write stream-key response: %v", err)
				}
			case r.Method == http.MethodPut && r.URL.Path == "/enterprises/test-ent/audit-log/streams/12345":
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("decode update body: %v", err)
				}
				if _, err := fmt.Fprint(w, `{
					"id": 12345,
					"stream_type": "Amazon S3",
					"stream_details": "new-bucket",
					"enabled": false,
					"created_at": "2026-12-12T10:00:00Z",
					"updated_at": "2026-12-12T12:00:00Z",
					"paused_at": "2026-12-12T12:00:00Z"
				}`); err != nil {
					t.Errorf("write update response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		meta := newTestEnterpriseOwner(t, handler)
		res := resourceGithubEnterpriseAuditLogStream()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{
			"enterprise":  "test-ent",
			"enabled":     false,
			"stream_type": "Amazon S3",
			"amazon_s3_oidc": []any{
				map[string]any{
					"bucket":   "new-bucket",
					"region":   "eu-west-1",
					"arn_role": "arn:aws:iam::123456789012:role/github-audit-stream-v2",
				},
			},
		})
		d.SetId("test-ent/12345")

		diags := resourceGithubEnterpriseAuditLogStreamUpdate(context.Background(), d, meta)
		if diags.HasError() {
			t.Fatalf("Update failed: %v", diags)
		}

		if !gotKeyRequest {
			t.Fatal("expected GET /enterprises/test-ent/audit-log/stream-key before update")
		}
		if got, _ := gotBody["enabled"].(bool); got {
			t.Errorf("put enabled: got true, want false")
		}
		vendor, ok := gotBody["vendor_specific"].(map[string]any)
		if !ok {
			t.Fatalf("expected vendor_specific object in update body, got %#v", gotBody["vendor_specific"])
		}
		if got, _ := vendor["key_id"].(string); got != "key-99" {
			t.Errorf("vendor_specific.key_id: got %q, want %q", got, "key-99")
		}
		if got, _ := vendor["bucket"].(string); got != "new-bucket" {
			t.Errorf("vendor_specific.bucket: got %q, want %q", got, "new-bucket")
		}
		if got, _ := d.Get("enabled").(bool); got {
			t.Errorf("state enabled: got true, want false")
		}
		if got, _ := d.Get("paused_at").(string); got != "2026-12-12T12:00:00Z" {
			t.Errorf("state paused_at: got %q, want %q", got, "2026-12-12T12:00:00Z")
		}
	})

	t.Run("delete_handles_204_and_404_idempotently", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name        string
			statusCode  int
			body        string
			wantErrDiag bool
		}{
			{
				name:       "204_no_content",
				statusCode: http.StatusNoContent,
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
					if r.Method != http.MethodDelete || r.URL.Path != "/enterprises/test-ent/audit-log/streams/12345" {
						t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if tc.body != "" {
						w.Header().Set("Content-Type", "application/json")
					}
					w.WriteHeader(tc.statusCode)
					if tc.body != "" {
						if _, err := fmt.Fprint(w, tc.body); err != nil {
							t.Errorf("write delete response: %v", err)
						}
					}
				})

				meta := newTestEnterpriseOwner(t, handler)
				res := resourceGithubEnterpriseAuditLogStream()
				d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
				d.SetId("test-ent/12345")

				diags := resourceGithubEnterpriseAuditLogStreamDelete(context.Background(), d, meta)
				if diags.HasError() != tc.wantErrDiag {
					t.Fatalf("Delete error=%v, want %v (diags=%v)", diags.HasError(), tc.wantErrDiag, diags)
				}
			})
		}
	})

	t.Run("import_parses_id_and_rejects_malformed", func(t *testing.T) {
		t.Parallel()

		res := resourceGithubEnterpriseAuditLogStream()

		d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
		d.SetId("prettygoodsoftware/12345")
		imported, err := resourceGithubEnterpriseAuditLogStreamImport(context.Background(), d, nil)
		if err != nil {
			t.Fatalf("Import valid ID failed: %v", err)
		}
		if len(imported) != 1 {
			t.Fatalf("expected 1 imported resource, got %d", len(imported))
		}
		if got, _ := imported[0].Get("enterprise").(string); got != "prettygoodsoftware" {
			t.Errorf("enterprise: got %q, want %q", got, "prettygoodsoftware")
		}
		if got, _ := imported[0].Get("stream_id").(int); got != 12345 {
			t.Errorf("stream_id: got %d, want 12345", got)
		}

		for _, badID := range []string{"", "no-slash", "my-ent/", "/123", "my-ent/abc", "my-ent/0", "my-ent/-5", "a/1/2"} {
			d := schema.TestResourceDataRaw(t, res.Schema, map[string]any{})
			d.SetId(badID)
			if _, err := resourceGithubEnterpriseAuditLogStreamImport(context.Background(), d, nil); err == nil {
				t.Errorf("expected import error for malformed ID %q, got nil", badID)
			}
		}
	})

	t.Run("schema_validation", func(t *testing.T) {
		t.Parallel()

		res := resourceGithubEnterpriseAuditLogStream()

		if diags := res.Schema["enterprise"].ValidateDiagFunc("prettygoodsoftware", cty.GetAttrPath("enterprise")); diags.HasError() {
			t.Errorf("expected valid enterprise slug, got: %v", diags)
		}
		for _, badEnterprise := range []string{"", "   ", "bad/slug"} {
			if diags := res.Schema["enterprise"].ValidateDiagFunc(badEnterprise, cty.GetAttrPath("enterprise")); !diags.HasError() {
				t.Errorf("expected enterprise %q to fail validation", badEnterprise)
			}
		}

		if diags := res.Schema["stream_type"].ValidateDiagFunc("Amazon S3", cty.GetAttrPath("stream_type")); diags.HasError() {
			t.Errorf("expected Amazon S3 to be valid, got: %v", diags)
		}
		if diags := res.Schema["stream_type"].ValidateDiagFunc("Splunk", cty.GetAttrPath("stream_type")); !diags.HasError() {
			t.Errorf("expected unsupported stream_type Splunk to fail validation")
		}

		oidcRes, ok := res.Schema["amazon_s3_oidc"].Elem.(*schema.Resource)
		if !ok {
			t.Fatalf("expected amazon_s3_oidc Elem to be *schema.Resource")
		}
		for _, field := range []string{"bucket", "region", "arn_role"} {
			if diags := oidcRes.Schema[field].ValidateDiagFunc("   ", cty.GetAttrPath(field)); !diags.HasError() {
				t.Errorf("expected blank %s to fail validation", field)
			}
		}
	})
}
