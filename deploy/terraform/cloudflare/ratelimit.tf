# The Free plan's 1 rate-limiting rule (user, 2026-12-07: Free until Pro is affordable): 10 s windows and blocks, counted
# by IP, and the URI path as the only field (no host, no method). Sign-in, sign-up and reset are the paths worth it:
# 50 requests / 10 s per IP is the Pro rule's 300 / min, sized for 300 players behind one carrier IP (CGNAT). The
# API's own per-mobile, per-account and per-IP limits (backend: login.go, signup.go, reset.go) do the real work. On
# Pro, go back to two rules: these paths by POST (300 / min, block 10 min) and all /api/ (6000 / min, block 1 min).
# cf.colo.id is mandatory in every rule. Every block answers with the API's RATE_LIMITED problem body.
resource "cloudflare_ruleset" "rate_limits" {
  zone_id = var.zone_id
  name    = "Rate limits"
  kind    = "zone"
  phase   = "http_ratelimit"

  rules = [
    {
      ref               = "auth"
      description       = "Sign-in, sign-up, reset: 50 / 10 s per IP, block 10 s"
      expression        = "starts_with(http.request.uri.path, \"/api/auth/\") or starts_with(http.request.uri.path, \"/api/signup\")"
      action            = "block"
      action_parameters = { response = local.rate_limited }
      ratelimit = {
        characteristics     = ["cf.colo.id", "ip.src"]
        period              = 10
        requests_per_period = 50
        mitigation_timeout  = 10
      }
    },
  ]
}
