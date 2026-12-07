# WAF managed rules: the Free plan has only the Cloudflare Managed Free Ruleset (ID read from the zone, 2026-12-07). On
# Pro, use the Cloudflare Managed Ruleset (efb7b8c949ac4650a09736fc376e9aee) and OWASP Core (4814384a9e5d4991b9815dcfc25d2f1f).
resource "cloudflare_ruleset" "managed_waf" {
  zone_id = var.zone_id
  name    = "Managed WAF"
  kind    = "zone"
  phase   = "http_request_firewall_managed"

  rules = [
    {
      ref               = "cloudflare_managed_free"
      description       = "Cloudflare Managed Free Ruleset"
      expression        = "true"
      action            = "execute"
      action_parameters = { id = "77454fe2d30c4220b5701f6fdfb893ba" }
    },
  ]
}

resource "cloudflare_ruleset" "custom_waf" {
  zone_id = var.zone_id
  name    = "Custom WAF"
  kind    = "zone"
  phase   = "http_request_firewall_custom"

  rules = concat(
    # Hooks hosts take callbacks only from the providers' ranges; an empty list blocks all (no provider yet).
    [for env, e in var.environments : {
      ref         = "hooks_allowlist_${env}"
      description = "Hooks (${env}): provider IPs only"
      expression = length(e.provider_ip_ranges) == 0 ? "http.host eq \"${local.hosts[env].hooks}\"" : format(
        "http.host eq \"%s\" and not ip.src in {%s}", local.hosts[env].hooks, join(" ", e.provider_ip_ranges)
      )
      action = "block"
    }],
    [
      {
        ref         = "static_read_only"
        description = "Only GET and HEAD outside /api/, /hooks/ and Cloudflare's own /cdn-cgi/ (challenges, Access)"
        expression  = "not starts_with(http.request.uri.path, \"/api/\") and not starts_with(http.request.uri.path, \"/hooks/\") and not starts_with(http.request.uri.path, \"/cdn-cgi/\") and not http.request.method in {\"GET\" \"HEAD\"}"
        action      = "block"
      },
      {
        ref         = "geo_tunisia_only"
        description = "Players outside Tunisia (O16, off until decided)"
        expression  = "http.host in ${local.player_hosts} and ip.src.country ne \"TN\""
        action      = "block"
        enabled     = var.geo_block_outside_tunisia
      },
    ],
  )
}
