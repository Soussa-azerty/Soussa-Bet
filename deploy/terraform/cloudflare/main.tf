# One root and one state for the whole [DOMAIN] zone: a zone has one ruleset per phase and one set of
# settings, so staging and production share these files and differ only by their entry in var.environments.
terraform {
  required_version = "= 1.17.1"

  required_providers {
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "= 5.28.1"
    }
  }

  # State holds the tunnel token and the Turnstile secret, so it lives in a private R2 bucket (EU), never on a PC.
  # Settings: backend.hcl (git-ignored; copy backend.hcl.example), then `terraform init -backend-config=../backend.hcl`.
  backend "s3" {}
}

# Token from the CLOUDFLARE_API_TOKEN environment variable.
provider "cloudflare" {}

locals {
  # Staging hosts are one label deep (staging., office-staging.) so the zone's Universal SSL certificate covers them.
  hosts = {
    for env, e in var.environments : env => {
      player = env == "prod" ? var.domain : "${env}.${var.domain}"
      office = env == "prod" ? "office.${var.domain}" : "office-${env}.${var.domain}"
      hooks  = env == "prod" ? "hooks.${var.domain}" : "hooks-${env}.${var.domain}"
      ssh    = { for vm, ip in e.vms : vm => env == "prod" ? "ssh-${vm}.${var.domain}" : "ssh-${vm}-${env}.${var.domain}" }
    }
  }

  # Hostname sets in Cloudflare's rule language: {"a.example" "b.example"}
  player_hosts = format("{%s}", join(" ", [for h in local.hosts : "\"${h.player}\""]))
  office_hosts = format("{%s}", join(" ", [for h in local.hosts : "\"${h.office}\""]))
  hooks_hosts  = format("{%s}", join(" ", [for h in local.hosts : "\"${h.hooks}\""]))
  # Player and office hosts together: both serve sign-in and sign-up.
  app_hosts = format("{%s}", join(" ", flatten([for h in local.hosts : ["\"${h.player}\"", "\"${h.office}\""]])))

  # Body of every edge block, in the API's problem shape (spec §8.2) so the frontend shows its usual message.
  rate_limited = {
    status_code  = 429
    content_type = "application/json"
    content      = jsonencode({ code = "RATE_LIMITED", message = "Too many requests. Try again in a few minutes.", details = {} })
  }
}
