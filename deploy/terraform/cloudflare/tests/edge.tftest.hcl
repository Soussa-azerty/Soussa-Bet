# Offline checks of what the configuration generates (no Cloudflare account): `terraform test`.
mock_provider "cloudflare" {}

variables {
  account_id       = "0123456789abcdef0123456789abcdef"
  zone_id          = "0123456789abcdef0123456789abcdef"
  domain           = "example.tn"
  access_team_name = "team"
  staff_emails     = ["staff@example.tn"]
  environments = {
    staging = { vms = { app1 = "10.10.0.11" }, provider_ip_ranges = [] }
  }
}

run "staging_hosts_are_one_label_deep" {
  command = plan

  assert {
    condition     = output.hosts.staging.player == "staging.example.tn" && output.hosts.staging.office == "office-staging.example.tn" && output.hosts.staging.hooks == "hooks-staging.example.tn"
    error_message = "staging hosts: ${jsonencode(output.hosts.staging)}"
  }
  assert {
    condition     = output.hosts.staging.ssh.app1 == "ssh-app1-staging.example.tn"
    error_message = "ssh host: ${output.hosts.staging.ssh.app1}"
  }
}

run "prod_hosts_use_the_bare_domain" {
  command = plan
  variables {
    environments = { prod = { vms = {}, provider_ip_ranges = [] } }
  }

  assert {
    condition     = output.hosts.prod.player == "example.tn" && output.hosts.prod.office == "office.example.tn" && output.hosts.prod.hooks == "hooks.example.tn"
    error_message = "prod hosts: ${jsonencode(output.hosts.prod)}"
  }
}

run "auth_rate_limit_counts_only_auth_posts" {
  command = plan

  assert {
    condition     = cloudflare_ruleset.rate_limits.rules[0].expression == "http.host in {\"staging.example.tn\" \"office-staging.example.tn\"} and http.request.method eq \"POST\" and (starts_with(http.request.uri.path, \"/api/auth/\") or starts_with(http.request.uri.path, \"/api/signup\"))"
    error_message = "auth rule: ${cloudflare_ruleset.rate_limits.rules[0].expression}"
  }
  assert {
    condition     = length(cloudflare_ruleset.rate_limits.rules) <= 2 && alltrue([for r in cloudflare_ruleset.rate_limits.rules : toset(r.ratelimit.characteristics) == toset(["cf.colo.id", "ip.src"])])
    error_message = "the Pro plan has 2 rate-limiting rules, counted by IP only"
  }
  assert {
    condition     = jsondecode(cloudflare_ruleset.rate_limits.rules[0].action_parameters.response.content).code == "RATE_LIMITED"
    error_message = "edge blocks must answer with the API's RATE_LIMITED problem"
  }
}

run "hooks_blocked_until_providers_exist" {
  command = plan

  assert {
    condition     = cloudflare_ruleset.custom_waf.rules[0].expression == "http.host eq \"hooks-staging.example.tn\"" && cloudflare_ruleset.custom_waf.rules[0].action == "block"
    error_message = "hooks rule: ${cloudflare_ruleset.custom_waf.rules[0].expression}"
  }
}

run "hooks_allow_only_provider_ranges" {
  command = plan
  variables {
    environments = { staging = { vms = {}, provider_ip_ranges = ["192.0.2.0/24", "198.51.100.7"] } }
  }

  assert {
    condition     = cloudflare_ruleset.custom_waf.rules[0].expression == "http.host eq \"hooks-staging.example.tn\" and not ip.src in {192.0.2.0/24 198.51.100.7}"
    error_message = "hooks rule: ${cloudflare_ruleset.custom_waf.rules[0].expression}"
  }
}

run "tunnel_sends_only_api_and_hooks_paths" {
  command = plan

  assert {
    condition     = cloudflare_zero_trust_tunnel_cloudflared_config.origin["staging"].config.ingress[0].path == "^/api/" && cloudflare_zero_trust_tunnel_cloudflared_config.origin["staging"].config.ingress[2].path == "^/hooks/"
    error_message = "ingress paths"
  }
  assert {
    condition     = cloudflare_zero_trust_tunnel_cloudflared_config.origin["staging"].config.ingress[3].service == "ssh://10.10.0.11:22"
    error_message = "ssh ingress"
  }
  assert {
    condition     = cloudflare_zero_trust_tunnel_cloudflared_config.origin["staging"].config.ingress[4].service == "http_status:404"
    error_message = "catch-all must be 404"
  }
}

run "placeholder_domain_refused" {
  command = plan
  variables {
    domain = "[DOMAIN]"
  }
  expect_failures = [var.domain]
}

run "empty_staff_list_refused" {
  command = plan
  variables {
    staff_emails = []
  }
  expect_failures = [var.staff_emails]
}

run "api_paths_skip_the_spa_worker" {
  command = plan

  assert {
    condition     = cloudflare_workers_route.api_to_origin["staging-player"].pattern == "staging.example.tn/api/*" && cloudflare_workers_route.api_to_origin["staging-office"].pattern == "office-staging.example.tn/api/*"
    error_message = "the /api/* routes must exist on both app hosts"
  }
  assert {
    condition     = cloudflare_workers_route.api_to_origin["staging-player"].script == null
    error_message = "a route with no Worker is what sends /api/* past the SPA Worker to the Tunnel"
  }
}

run "ci_reaches_ssh_only_with_its_service_token" {
  command = plan

  assert {
    condition     = length(cloudflare_zero_trust_access_application.ssh["staging"].policies) == 2 && cloudflare_zero_trust_access_policy.ci.decision == "non_identity"
    error_message = "the SSH app takes staff and the CI service token (non_identity), nothing else"
  }
  assert {
    condition     = length(cloudflare_zero_trust_access_application.office["staging"].policies) == 1
    error_message = "the CI token must not open the office app"
  }
}

run "read_only_rule_leaves_cloudflare_paths_alone" {
  command = plan

  assert {
    condition     = strcontains(one([for r in cloudflare_ruleset.custom_waf.rules : r.expression if r.ref == "static_read_only"]), "not starts_with(http.request.uri.path, \"/cdn-cgi/\")")
    error_message = "the GET/HEAD-only rule must skip /cdn-cgi/ (challenge platform and Access POST there)"
  }
}

run "unsubmitted_uploads_expire_after_a_day" {
  command = plan

  assert {
    condition     = one([for r in cloudflare_r2_bucket_lifecycle.uploads["staging"].rules : r.delete_objects_transition.condition.max_age if r.conditions.prefix == "verif/"]) == 86400
    error_message = "uploads never submitted (or never checked) must leave verif/ after 1 day"
  }
  assert {
    condition     = one([for r in cloudflare_r2_bucket_lifecycle.uploads["staging"].rules : r.delete_objects_transition.condition.max_age if r.conditions.prefix == "rejected/"]) == 30 * 86400
    error_message = "the rejected/ rule must stay beside the verif/ one (one lifecycle document per bucket)"
  }
}
