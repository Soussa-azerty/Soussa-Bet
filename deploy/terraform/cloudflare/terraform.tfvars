# The whole zone: production only (Railway, 2026-12-06). Placeholders until the user answers O18 (domain) and the
# accounts exist; `terraform plan` refuses to run while [DOMAIN] is here or the staff list is empty.
# staff_emails is in staff.auto.tfvars.
account_id       = "[CLOUDFLARE ACCOUNT ID]"
zone_id          = "[CLOUDFLARE ZONE ID]"
domain           = "[DOMAIN]"
access_team_name = "[ACCESS TEAM NAME]"

environments = {
  prod = {
    vms                = {} # Railway: no VMs, so no SSH hosts
    provider_ip_ranges = [] # no provider yet: hooks host blocked
  }
}
