# Turnstile on log in, sign-up and password reset (staff log in on the office host, players on the player host).
# The secret goes into the environment's sops file as TURNSTILE_SECRET; the site key into the frontend build.
resource "cloudflare_turnstile_widget" "sign_in" {
  for_each   = var.environments
  account_id = var.account_id
  name       = "Sign-in (${each.key})"
  mode       = "managed"
  domains    = [local.hosts[each.key].player, local.hosts[each.key].office]
}
