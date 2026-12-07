variable "account_id" {
  description = "Cloudflare account ID."
  type        = string
}

variable "zone_id" {
  description = "Zone ID of [DOMAIN] (the zone is added to the account by hand, on the Business plan)."
  type        = string
}

variable "domain" {
  description = "The players' domain, e.g. example.tn (O18)."
  type        = string

  validation {
    condition     = !strcontains(var.domain, "[")
    error_message = "Set domain: it still holds the [DOMAIN] placeholder (open decision O18)."
  }
}

variable "access_team_name" {
  description = "Zero Trust team name: staff sign in at https://<team>.cloudflareaccess.com."
  type        = string
}

variable "staff_emails" {
  description = "Staff addresses allowed through Cloudflare Access (email one-time PIN, O18)."
  type        = list(string)

  validation {
    condition     = length(var.staff_emails) > 0
    error_message = "List at least one staff email (open decision O18): an empty list locks everyone out of the office."
  }
}

variable "environments" {
  description = "One entry per environment (staging first, prod in Task 13.1)."
  type = map(object({
    # VM name => private IP; each VM gets an SSH hostname behind Access.
    vms = map(string)
    # Provider callback source ranges; an empty list blocks the hooks host entirely.
    provider_ip_ranges = list(string)
  }))

  validation {
    condition     = alltrue([for env in keys(var.environments) : can(regex("^[a-z]+$", env))])
    error_message = "Environment names are lowercase letters only (they become host and bucket names)."
  }
}

variable "geo_block_outside_tunisia" {
  description = "Block players outside Tunisia (open decision O16). Off until the user decides."
  type        = bool
  default     = false
}
