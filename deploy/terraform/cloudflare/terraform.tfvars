# The whole zone: production only (Railway, 2026-12-06). Placeholders until the user answers O18 (domain) and the
# accounts exist; `terraform plan` refuses to run while [DOMAIN] is here or the staff list is empty.
# staff_emails is in staff.auto.tfvars.
account_id       = "a255e0bc26b32b797d1b7df33e5d8deb"
zone_id          = "7dbe811d2ea7d86226dfebd55ef72f9d"
domain           = "soussabet365.com"
access_team_name = "gentle-scene-8b21"

environments = {
  prod = {
    vms                = {} # Railway: no VMs, so no SSH hosts
    provider_ip_ranges = [] # no provider yet: hooks host blocked
  }
}
