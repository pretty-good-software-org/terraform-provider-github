resource "github_enterprise_billing_budget" "actions" {
  enterprise_slug       = "my-enterprise"
  budget_type           = "ProductPricing"
  budget_product_sku    = "actions"
  budget_scope          = "enterprise"
  budget_amount         = 100
  prevent_further_usage = true

  budget_alerting {
    will_alert       = true
    alert_recipients = ["enterprise-admin", "billing-manager"]
  }
}
