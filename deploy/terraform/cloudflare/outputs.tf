# Values for each environment's sops secrets file and the API's config (HOST_*, ACCESS_*, TURNSTILE_SECRET, R2_*).
output "hosts" {
  value = local.hosts
}

output "access" {
  description = "ACCESS_TEAM_DOMAIN and ACCESS_AUD per environment."
  value = {
    for env, app in cloudflare_zero_trust_access_application.office : env => {
      team_domain = "https://${var.access_team_name}.cloudflareaccess.com"
      aud         = app.aud
    }
  }
}

output "tunnel_token" {
  description = "TUNNEL_TOKEN for cloudflared, per environment."
  value       = { for env, t in data.cloudflare_zero_trust_tunnel_cloudflared_token.origin : env => t.token }
  sensitive   = true
}

output "turnstile" {
  description = "Site key (frontend) and secret (TURNSTILE_SECRET) per environment."
  value       = { for env, w in cloudflare_turnstile_widget.sign_in : env => { sitekey = w.sitekey, secret = w.secret } }
  sensitive   = true
}

output "r2" {
  description = "R2_ENDPOINT and bucket names; the R2 access keys are made by hand (R2 > Manage API tokens), scoped to these buckets."
  value = {
    endpoint = "https://${var.account_id}.eu.r2.cloudflarestorage.com"
    buckets  = { for env in keys(var.environments) : env => { uploads = cloudflare_r2_bucket.uploads[env].name, backups = cloudflare_r2_bucket.backups[env].name } }
  }
}

output "ci_service_token" {
  description = "GitHub secrets ACCESS_CLIENT_ID / ACCESS_CLIENT_SECRET for the deploy job (yearly; rotate before it expires)."
  value       = { client_id = cloudflare_zero_trust_access_service_token.ci.client_id, client_secret = cloudflare_zero_trust_access_service_token.ci.client_secret }
  sensitive   = true
}
