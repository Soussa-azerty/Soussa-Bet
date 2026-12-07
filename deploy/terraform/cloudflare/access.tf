# Staff sign in to Access with a one-time PIN mailed to a listed address (user's choice, 2026-10-31).
# Access is free up to 50 users; past 50 every seat is billed (checked 2026-10-31).
resource "cloudflare_zero_trust_access_identity_provider" "email_pin" {
  account_id = var.account_id
  name       = "Email one-time PIN"
  type       = "onetimepin"
  config     = {}
}

resource "cloudflare_zero_trust_access_policy" "staff" {
  account_id       = var.account_id
  name             = "Staff"
  decision         = "allow"
  session_duration = "12h"
  include          = [for email in var.staff_emails : { email = { email = email } }]
}

# The office SPA and its /api. The API also checks the Cf-Access-Jwt-Assertion against this app's AUD (Task 4.7).
resource "cloudflare_zero_trust_access_application" "office" {
  for_each                   = var.environments
  account_id                 = var.account_id
  name                       = "Office (${each.key})"
  type                       = "self_hosted"
  domain                     = local.hosts[each.key].office
  session_duration           = "12h"
  allowed_idps               = [cloudflare_zero_trust_access_identity_provider.email_pin.id]
  auto_redirect_to_identity  = true
  http_only_cookie_attribute = true
  same_site_cookie_attribute = "strict"
  policies                   = [{ id = cloudflare_zero_trust_access_policy.staff.id, precedence = 1 }]
}

# SSH to the VMs only through Access (`cloudflared access ssh --hostname <ssh host>` as the ProxyCommand).
resource "cloudflare_zero_trust_access_application" "ssh" {
  for_each         = { for env, e in var.environments : env => e if length(e.vms) > 0 }
  account_id       = var.account_id
  name             = "SSH (${each.key})"
  type             = "ssh"
  destinations     = [for host in values(local.hosts[each.key].ssh) : { type = "public", uri = host }]
  session_duration = "12h"
  allowed_idps     = [cloudflare_zero_trust_access_identity_provider.email_pin.id]
  policies = [
    { id = cloudflare_zero_trust_access_policy.staff.id, precedence = 1 },
    { id = cloudflare_zero_trust_access_policy.ci.id, precedence = 2 },
  ]
}

# The deploy job (deploy/scripts/deploy.sh) reaches SSH with this token: GitHub secrets ACCESS_CLIENT_ID and
# ACCESS_CLIENT_SECRET (output ci_service_token). SSH only, never the office app.
resource "cloudflare_zero_trust_access_service_token" "ci" {
  account_id = var.account_id
  name       = "CI deploys"
  duration   = "8760h"
}

resource "cloudflare_zero_trust_access_policy" "ci" {
  account_id = var.account_id
  name       = "CI deploys"
  decision   = "non_identity"
  include    = [{ service_token = { token_id = cloudflare_zero_trust_access_service_token.ci.id } }]
}
