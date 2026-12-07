# One remotely managed tunnel per environment. Its cloudflared runs as a Railway service beside the api and reaches
# it over Railway's private network (the api has no public domain, so only the Tunnel can reach it).
resource "cloudflare_zero_trust_tunnel_cloudflared" "origin" {
  for_each   = var.environments
  account_id = var.account_id
  name       = "origin-${each.key}"
  config_src = "cloudflare"
}

data "cloudflare_zero_trust_tunnel_cloudflared_token" "origin" {
  for_each   = var.environments
  account_id = var.account_id
  tunnel_id  = cloudflare_zero_trust_tunnel_cloudflared.origin[each.key].id
}

resource "cloudflare_zero_trust_tunnel_cloudflared_config" "origin" {
  for_each   = var.environments
  account_id = var.account_id
  tunnel_id  = cloudflare_zero_trust_tunnel_cloudflared.origin[each.key].id

  config = {
    # Only the API paths reach the origin; the SPA comes from Workers Static Assets (Task 2.3).
    ingress = concat(
      [
        { hostname = local.hosts[each.key].player, path = "^/api/", service = local.origin },
        { hostname = local.hosts[each.key].office, path = "^/api/", service = local.origin },
        { hostname = local.hosts[each.key].hooks, path = "^/hooks/", service = local.origin },
      ],
      # SSH by private IP, so any replica can reach any VM.
      [for vm, ip in each.value.vms : { hostname = local.hosts[each.key].ssh[vm], service = "ssh://${ip}:22" }],
      [{ service = "http_status:404" }],
    )
  }
}

resource "cloudflare_dns_record" "origin" {
  for_each = merge([
    for env, h in local.hosts : merge(
      { "${env}-player" = h.player, "${env}-office" = h.office, "${env}-hooks" = h.hooks },
      { for vm, name in h.ssh : "${env}-ssh-${vm}" => name },
    )
  ]...)

  zone_id = var.zone_id
  name    = each.value
  type    = "CNAME"
  content = "${cloudflare_zero_trust_tunnel_cloudflared.origin[split("-", each.key)[0]].id}.cfargotunnel.com"
  proxied = true
  ttl     = 1
}

# The SPA Worker (frontend/cloudflare.config.ts) takes <host>/* on the player and office hosts. These routes have no
# Worker, so as the more specific pattern they send /api/* on to the proxied record above, i.e. the Tunnel.
resource "cloudflare_workers_route" "api_to_origin" {
  for_each = merge([
    for env, h in local.hosts : { "${env}-player" = h.player, "${env}-office" = h.office }
  ]...)

  zone_id = var.zone_id
  pattern = "${each.value}/api/*"
}

locals {
  # The Railway service named "api" (deploy/railway/README.md); its private DNS name is <service>.railway.internal.
  origin = "http://api.railway.internal:8080"
}
