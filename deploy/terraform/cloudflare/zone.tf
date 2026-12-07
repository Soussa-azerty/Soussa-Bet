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

# Bot Fight Mode (the Free plan's: on or off, not tunable; it can't be skipped on the hooks hosts, so revisit before a
# payment provider calls them). On Pro: Super Bot Fight Mode, sbfm_definitely_automated = "block", sbfm_verified_bots =
# "allow", and the hooks skip in waf.tf.
resource "cloudflare_bot_management" "zone" {
  zone_id    = var.zone_id
  fight_mode = true
  enable_js  = true # the API refuses fight_mode without it (400, checked 2026-12-07)
}
