# The Pro plan's 2 rate-limiting rules (user's choice, 2026-12-06): counted by IP only (no "IP with NAT support"),
# 1-minute windows. Sized for up to 300 players behind one carrier IP (CGNAT) and ~10K players in the first month:
# an active player sends ~20 API calls a minute (jackpot every 15 s, demo balance every 5 s, live bets every 30 s,
# page loads), so 300 × 20 = 6000. These are flood backstops; the API's own per-mobile, per-account and per-IP
# limits (backend: login.go, signup.go, reset.go) do the real work. The hooks hosts have no rule: the WAF allowlist
# (waf.tf) blocks them until a provider exists; give them a rule once one does.
# cf.colo.id is mandatory in every rule. Every block answers with the API's RATE_LIMITED problem body.
resource "cloudflare_ruleset" "rate_limits" {
  zone_id = var.zone_id
  name    = "Rate limits"
  kind    = "zone"
  phase   = "http_ratelimit"

  rules = [
    {
      # POSTs only: sign-in, 2-step, takeover, password change and reset, sign-up and its SMS codes.
      ref               = "auth_writes"
      description       = "Sign-in, sign-up, reset: 300 POST / min per IP, block 10 min"
      expression        = "http.host in ${local.app_hosts} and http.request.method eq \"POST\" and (starts_with(http.request.uri.path, \"/api/auth/\") or starts_with(http.request.uri.path, \"/api/signup\"))"
      action            = "block"
      action_parameters = { response = local.rate_limited }
      ratelimit = {
        characteristics     = ["cf.colo.id", "ip.src"]
        period              = 60
        requests_per_period = 300
        mitigation_timeout  = 600
      }
    },
    {
      # A fetch() can't solve a challenge page, so this blocks for 1 min.
      ref               = "api"
      description       = "Player and office API: 6000 / min per IP, block 1 min"
      expression        = "http.host in ${local.app_hosts} and starts_with(http.request.uri.path, \"/api/\")"
      action            = "block"
      action_parameters = { response = local.rate_limited }
      ratelimit = {
        characteristics     = ["cf.colo.id", "ip.src"]
        period              = 60
        requests_per_period = 6000
        mitigation_timeout  = 60
      }
    },
  ]
}
