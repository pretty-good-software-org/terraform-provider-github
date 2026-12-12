package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/go-github/v92/github"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const (
	auditLogStreamTypeAmazonS3 = "Amazon S3"
	auditLogStreamAuthTypeOIDC = "oidc"
	auditLogStreamIDSeparator  = "/"
	auditLogStreamIDPartCount  = 2
)

var enterpriseAuditLogStreamTypes = []string{
	auditLogStreamTypeAmazonS3,
}

type enterpriseAuditLogStreamKey struct {
	KeyID string `json:"key_id"`
	Key   string `json:"key"`
}

type enterpriseAuditLogStreamAmazonS3OIDCConfig struct {
	Bucket             string `json:"bucket"`
	Region             string `json:"region"`
	KeyID              string `json:"key_id"`
	AuthenticationType string `json:"authentication_type"`
	ARNRole            string `json:"arn_role"`
}

type enterpriseAuditLogStreamRequest struct {
	Enabled        bool                                       `json:"enabled"`
	StreamType     string                                     `json:"stream_type"`
	VendorSpecific enterpriseAuditLogStreamAmazonS3OIDCConfig `json:"vendor_specific"`
}

type enterpriseAuditLogStream struct {
	ID            int     `json:"id"`
	StreamType    string  `json:"stream_type"`
	StreamDetails string  `json:"stream_details"`
	Enabled       bool    `json:"enabled"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	PausedAt      *string `json:"paused_at"`
}

func resourceGithubEnterpriseAuditLogStream() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceGithubEnterpriseAuditLogStreamCreate,
		ReadContext:   resourceGithubEnterpriseAuditLogStreamRead,
		UpdateContext: resourceGithubEnterpriseAuditLogStreamUpdate,
		DeleteContext: resourceGithubEnterpriseAuditLogStreamDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceGithubEnterpriseAuditLogStreamImport,
		},

		Description: "Resource to manage a GitHub Enterprise audit log stream.",

		Schema: map[string]*schema.Schema{
			"enterprise": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				Description:      "The slug of the enterprise.",
				ValidateDiagFunc: validateEnterpriseAuditLogStreamEnterprise,
			},
			"enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Whether the audit log stream is enabled (`true`) or paused (`false`).",
			},
			"stream_type": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          auditLogStreamTypeAmazonS3,
				ForceNew:         true,
				Description:      "The audit log streaming provider. Currently only `Amazon S3` is supported.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(enterpriseAuditLogStreamTypes, false)),
			},
			"amazon_s3_oidc": {
				Type:        schema.TypeList,
				Required:    true,
				MaxItems:    1,
				Description: "Amazon S3 OIDC configuration for the audit log stream.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"bucket": {
							Type:             schema.TypeString,
							Required:         true,
							Description:      "Amazon S3 bucket name.",
							ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
						},
						"region": {
							Type:             schema.TypeString,
							Required:         true,
							Description:      "AWS region of the S3 bucket.",
							ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
						},
						"arn_role": {
							Type:             schema.TypeString,
							Required:         true,
							Description:      "AWS IAM role ARN that GitHub assumes via OIDC.",
							ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotWhiteSpace),
						},
					},
				},
			},
			"stream_id": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "The numeric ID of the audit log stream.",
			},
			"stream_details": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Summary details of the audit log stream.",
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The timestamp when the audit log stream was created.",
			},
			"updated_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The timestamp when the audit log stream was last updated.",
			},
			"paused_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The timestamp when the audit log stream was paused, or empty when active.",
			},
		},
	}
}

func validateEnterpriseAuditLogStreamEnterprise(v any, _ cty.Path) diag.Diagnostics {
	s, ok := v.(string)
	if !ok {
		return diag.Errorf("expected enterprise to be a string")
	}
	if strings.TrimSpace(s) == "" {
		return diag.Errorf("enterprise must not be empty or whitespace")
	}
	if strings.Contains(s, auditLogStreamIDSeparator) {
		return diag.Errorf("enterprise must not contain %q", auditLogStreamIDSeparator)
	}

	return nil
}

func resourceGithubEnterpriseAuditLogStreamCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("create enterprise audit log stream: unexpected provider meta type %T", m)
	}

	enterprise, _ := d.Get("enterprise").(string)

	keyID, err := fetchEnterpriseAuditLogStreamKeyID(ctx, meta.v3client, enterprise)
	if err != nil {
		return diag.Errorf("create enterprise audit log stream: %v", err)
	}

	payload, err := expandEnterpriseAuditLogStreamRequest(d, keyID)
	if err != nil {
		return diag.Errorf("create enterprise audit log stream: %v", err)
	}

	tflog.Debug(ctx, "Creating enterprise audit log stream", map[string]any{
		"enterprise":  enterprise,
		"stream_type": payload.StreamType,
		"enabled":     payload.Enabled,
	})

	u := enterpriseAuditLogStreamsURL(enterprise)
	req, err := meta.v3client.NewRequest(ctx, http.MethodPost, u, payload)
	if err != nil {
		return diag.Errorf("create enterprise audit log stream: %v", err)
	}

	var stream enterpriseAuditLogStream
	if _, err := meta.v3client.Do(req, &stream); err != nil {
		tflog.Error(ctx, "Failed to create enterprise audit log stream", map[string]any{
			"enterprise": enterprise,
			"error":      err.Error(),
		})
		return diag.Errorf("create enterprise audit log stream: %v", err)
	}

	if stream.ID <= 0 {
		return diag.Errorf("create enterprise audit log stream: API response did not include a valid stream ID")
	}

	d.SetId(formatEnterpriseAuditLogStreamID(enterprise, stream.ID))

	if err := setEnterpriseAuditLogStreamState(d, enterprise, &stream); err != nil {
		return diag.Errorf("create enterprise audit log stream: %v", err)
	}

	tflog.Info(ctx, "Created enterprise audit log stream", map[string]any{
		"enterprise": enterprise,
		"stream_id":  stream.ID,
	})

	return nil
}

func resourceGithubEnterpriseAuditLogStreamRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("read enterprise audit log stream: unexpected provider meta type %T", m)
	}

	enterprise, streamID, err := parseEnterpriseAuditLogStreamID(d.Id())
	if err != nil {
		return diag.Errorf("read enterprise audit log stream: %v", err)
	}

	tflog.Trace(ctx, "Reading enterprise audit log stream", map[string]any{
		"enterprise": enterprise,
		"stream_id":  streamID,
	})

	u := enterpriseAuditLogStreamURL(enterprise, streamID)
	req, err := meta.v3client.NewRequest(ctx, http.MethodGet, u, nil)
	if err != nil {
		return diag.Errorf("read enterprise audit log stream: %v", err)
	}

	var stream enterpriseAuditLogStream
	if _, err := meta.v3client.Do(req, &stream); err != nil {
		if isEnterpriseAuditLogStreamNotFound(err) {
			tflog.Info(ctx, "Removing enterprise audit log stream from state because it no longer exists in GitHub", map[string]any{
				"enterprise": enterprise,
				"stream_id":  streamID,
			})
			d.SetId("")
			return nil
		}

		tflog.Error(ctx, "Failed to read enterprise audit log stream", map[string]any{
			"enterprise": enterprise,
			"stream_id":  streamID,
			"error":      err.Error(),
		})
		return diag.Errorf("read enterprise audit log stream: %v", err)
	}

	if stream.ID <= 0 {
		stream.ID = streamID
	}

	if err := setEnterpriseAuditLogStreamState(d, enterprise, &stream); err != nil {
		return diag.Errorf("read enterprise audit log stream: %v", err)
	}

	return nil
}

func resourceGithubEnterpriseAuditLogStreamUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("update enterprise audit log stream: unexpected provider meta type %T", m)
	}

	enterprise, streamID, err := parseEnterpriseAuditLogStreamID(d.Id())
	if err != nil {
		return diag.Errorf("update enterprise audit log stream: %v", err)
	}

	keyID, err := fetchEnterpriseAuditLogStreamKeyID(ctx, meta.v3client, enterprise)
	if err != nil {
		return diag.Errorf("update enterprise audit log stream: %v", err)
	}

	payload, err := expandEnterpriseAuditLogStreamRequest(d, keyID)
	if err != nil {
		return diag.Errorf("update enterprise audit log stream: %v", err)
	}

	tflog.Debug(ctx, "Updating enterprise audit log stream", map[string]any{
		"enterprise": enterprise,
		"stream_id":  streamID,
		"enabled":    payload.Enabled,
	})

	u := enterpriseAuditLogStreamURL(enterprise, streamID)
	req, err := meta.v3client.NewRequest(ctx, http.MethodPut, u, payload)
	if err != nil {
		return diag.Errorf("update enterprise audit log stream: %v", err)
	}

	var stream enterpriseAuditLogStream
	if _, err := meta.v3client.Do(req, &stream); err != nil {
		tflog.Error(ctx, "Failed to update enterprise audit log stream", map[string]any{
			"enterprise": enterprise,
			"stream_id":  streamID,
			"error":      err.Error(),
		})
		return diag.Errorf("update enterprise audit log stream: %v", err)
	}

	if stream.ID <= 0 {
		stream.ID = streamID
	}

	if err := setEnterpriseAuditLogStreamState(d, enterprise, &stream); err != nil {
		return diag.Errorf("update enterprise audit log stream: %v", err)
	}

	tflog.Info(ctx, "Updated enterprise audit log stream", map[string]any{
		"enterprise": enterprise,
		"stream_id":  streamID,
	})

	return nil
}

func resourceGithubEnterpriseAuditLogStreamDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	meta, ok := m.(*Owner)
	if !ok {
		return diag.Errorf("delete enterprise audit log stream: unexpected provider meta type %T", m)
	}

	enterprise, streamID, err := parseEnterpriseAuditLogStreamID(d.Id())
	if err != nil {
		return diag.Errorf("delete enterprise audit log stream: %v", err)
	}

	tflog.Debug(ctx, "Deleting enterprise audit log stream", map[string]any{
		"enterprise": enterprise,
		"stream_id":  streamID,
	})

	u := enterpriseAuditLogStreamURL(enterprise, streamID)
	req, err := meta.v3client.NewRequest(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return diag.Errorf("delete enterprise audit log stream: %v", err)
	}

	if _, err := meta.v3client.Do(req, nil); err != nil {
		if isEnterpriseAuditLogStreamNotFound(err) {
			tflog.Info(ctx, "Enterprise audit log stream already deleted", map[string]any{
				"enterprise": enterprise,
				"stream_id":  streamID,
			})
			return nil
		}

		tflog.Error(ctx, "Failed to delete enterprise audit log stream", map[string]any{
			"enterprise": enterprise,
			"stream_id":  streamID,
			"error":      err.Error(),
		})
		return diag.Errorf("delete enterprise audit log stream: %v", err)
	}

	tflog.Info(ctx, "Deleted enterprise audit log stream", map[string]any{
		"enterprise": enterprise,
		"stream_id":  streamID,
	})

	return nil
}

func resourceGithubEnterpriseAuditLogStreamImport(_ context.Context, d *schema.ResourceData, _ any) ([]*schema.ResourceData, error) {
	enterprise, streamID, err := parseEnterpriseAuditLogStreamID(d.Id())
	if err != nil {
		return nil, fmt.Errorf("import enterprise audit log stream: %w", err)
	}

	if err := d.Set("enterprise", enterprise); err != nil {
		return nil, fmt.Errorf("import enterprise audit log stream: %w", err)
	}
	if err := d.Set("stream_id", streamID); err != nil {
		return nil, fmt.Errorf("import enterprise audit log stream: %w", err)
	}

	return []*schema.ResourceData{d}, nil
}

func fetchEnterpriseAuditLogStreamKeyID(ctx context.Context, client *github.Client, enterprise string) (string, error) {
	u := enterpriseAuditLogStreamKeyURL(enterprise)
	req, err := client.NewRequest(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("fetch audit log stream key: %w", err)
	}

	var key enterpriseAuditLogStreamKey
	if _, err := client.Do(req, &key); err != nil {
		return "", fmt.Errorf("fetch audit log stream key: %w", err)
	}

	if key.KeyID == "" {
		return "", errors.New("fetch audit log stream key: API response did not include a key_id")
	}

	return key.KeyID, nil
}

func enterpriseAuditLogStreamKeyURL(enterprise string) string {
	return fmt.Sprintf("enterprises/%s/audit-log/stream-key", url.PathEscape(enterprise))
}

func enterpriseAuditLogStreamsURL(enterprise string) string {
	return fmt.Sprintf("enterprises/%s/audit-log/streams", url.PathEscape(enterprise))
}

func enterpriseAuditLogStreamURL(enterprise string, streamID int) string {
	return fmt.Sprintf("enterprises/%s/audit-log/streams/%d", url.PathEscape(enterprise), streamID)
}

func formatEnterpriseAuditLogStreamID(enterprise string, streamID int) string {
	return fmt.Sprintf("%s%s%d", enterprise, auditLogStreamIDSeparator, streamID)
}

func parseEnterpriseAuditLogStreamID(id string) (string, int, error) {
	parts := strings.Split(id, auditLogStreamIDSeparator)
	if len(parts) != auditLogStreamIDPartCount || parts[0] == "" || parts[1] == "" {
		return "", 0, fmt.Errorf("invalid ID %q: expected format <enterprise>/<stream_id>", id)
	}

	streamID, err := strconv.Atoi(parts[1])
	if err != nil || streamID <= 0 {
		return "", 0, fmt.Errorf("invalid ID %q: stream_id must be a positive integer", id)
	}

	return parts[0], streamID, nil
}

func isEnterpriseAuditLogStreamNotFound(err error) bool {
	ghErr, ok := errors.AsType[*github.ErrorResponse](err)
	if !ok || ghErr.Response == nil {
		return false
	}

	return ghErr.Response.StatusCode == http.StatusNotFound
}

func expandEnterpriseAuditLogStreamRequest(d *schema.ResourceData, keyID string) (enterpriseAuditLogStreamRequest, error) {
	enabled, _ := d.Get("enabled").(bool)
	streamType, _ := d.Get("stream_type").(string)
	if streamType == "" {
		streamType = auditLogStreamTypeAmazonS3
	}

	rawList, ok := d.Get("amazon_s3_oidc").([]any)
	if !ok || len(rawList) == 0 {
		return enterpriseAuditLogStreamRequest{}, errors.New("amazon_s3_oidc configuration block is required")
	}

	rawMap, ok := rawList[0].(map[string]any)
	if !ok {
		return enterpriseAuditLogStreamRequest{}, errors.New("amazon_s3_oidc configuration block has unexpected format")
	}

	bucket, _ := rawMap["bucket"].(string)
	region, _ := rawMap["region"].(string)
	arnRole, _ := rawMap["arn_role"].(string)

	return enterpriseAuditLogStreamRequest{
		Enabled:    enabled,
		StreamType: streamType,
		VendorSpecific: enterpriseAuditLogStreamAmazonS3OIDCConfig{
			Bucket:             bucket,
			Region:             region,
			KeyID:              keyID,
			AuthenticationType: auditLogStreamAuthTypeOIDC,
			ARNRole:            arnRole,
		},
	}, nil
}

func setEnterpriseAuditLogStreamState(d *schema.ResourceData, enterprise string, stream *enterpriseAuditLogStream) error {
	pausedAt := ""
	if stream.PausedAt != nil {
		pausedAt = *stream.PausedAt
	}

	fields := []struct {
		key   string
		value any
	}{
		{"enterprise", enterprise},
		{"stream_id", stream.ID},
		{"stream_type", stream.StreamType},
		{"stream_details", stream.StreamDetails},
		{"enabled", stream.Enabled},
		{"created_at", stream.CreatedAt},
		{"updated_at", stream.UpdatedAt},
		{"paused_at", pausedAt},
	}

	for _, f := range fields {
		if err := d.Set(f.key, f.value); err != nil {
			return fmt.Errorf("set %s: %w", f.key, err)
		}
	}

	return nil
}
