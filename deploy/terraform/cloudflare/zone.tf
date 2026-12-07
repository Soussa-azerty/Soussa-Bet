# TLS and HSTS (plan Task 2.2 Step 2). Tunnel traffic doesn't use the SSL mode, but "strict" keeps any
# future non-tunnel origin from being reached over unchecked TLS.
resource "cloudflare_zone_setting" "ssl" {
  zone_id    = var.zone_id
  setting_id = "ssl"
  value      = "strict"
}

resource "cloudflare_zone_setting" "min_tls_version" {
  zone_id    = var.zone_id
  setting_id = "min_tls_version"
  value      = "1.2"
}

resource "cloudflare_zone_setting" "tls_1_3" {
  zone_id    = var.zone_id
  setting_id = "tls_1_3"
  value      = "on"
}

resource "cloudflare_zone_setting" "always_use_https" {
  zone_id    = var.zone_id
  setting_id = "always_use_https"
  value      = "on"
}

resource "cloudflare_zone_setting" "security_header" {
  zone_id    = var.zone_id
  setting_id = "security_header"
  value = {
    strict_transport_security = {
      enabled            = true
      max_age            = 31536000
      include_subdomains = true
      nosniff            = true
      preload            = false
    }
  }
}

# Super Bot Fight Mode (Pro: "definitely automated" and verified bots; "likely automated" needs Business).
# Skipped on the hooks hosts by a custom rule in waf.tf. Tuned after the load tests (Task 13.2).
resource "cloudflare_bot_management" "zone" {
  zone_id                         = var.zone_id
  fight_mode                      = false
  enable_js                       = true
  sbfm_definitely_automated       = "block"
  sbfm_verified_bots              = "allow"
  sbfm_static_resource_protection = false
}
