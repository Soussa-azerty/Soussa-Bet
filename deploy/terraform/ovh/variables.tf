variable "env" {
  description = "Environment name (staging, prod); prefixes every resource name."
  type        = string
}

variable "service_name" {
  description = "OVHcloud Public Cloud project ID."
  type        = string

  validation {
    condition     = !strcontains(var.service_name, "[")
    error_message = "Set service_name to the Public Cloud project ID."
  }
}

variable "region" {
  description = "Public Cloud region in France, e.g. GRA11 or SBG5."
  type        = string
}

variable "admin_ssh_public_key" {
  description = "Public key of the operator; SSH reaches the VMs only through Cloudflare Access after the first run."
  type        = string
}

variable "vm_flavor" {
  description = "Instance flavor name, e.g. b3-8."
  type        = string
}

variable "vm_image" {
  description = "Image name of Debian stable."
  type        = string
  default     = "Debian 13"
}

variable "vms" {
  description = "App VM name => private IP (the same IPs as the Cloudflare tfvars' SSH entries)."
  type        = map(string)
}

variable "subnet" {
  description = "Private subnet: CIDR and the DHCP range (fixed VM IPs sit outside it)."
  type        = object({ cidr = string, start = string, end = string })
  default     = { cidr = "10.10.0.0/24", start = "10.10.0.100", end = "10.10.0.200" }
}

variable "vlan_id" {
  description = "vRack VLAN of this environment's private network."
  type        = number
}

variable "db_plan" {
  description = "Managed PostgreSQL plan: discovery, production or advanced (see locals.db_nodes; the user decides, it costs money)."
  type        = string

  validation {
    condition     = contains(["discovery", "production", "advanced"], var.db_plan)
    error_message = "db_plan is discovery, production or advanced."
  }
}

variable "db_flavor" {
  description = "Managed PostgreSQL node flavor, e.g. b3-8."
  type        = string
}
