# The VMs, private network and managed PostgreSQL of one environment (plan Task 2.4). One state per environment:
# staging and production are separate PostgreSQL servers, because roles are server-wide.
#   terraform init -backend-config=../backend.hcl -backend-config="key=ovh/staging.tfstate"
#   terraform plan -var-file=envs/staging.tfvars
# The Public Cloud project must be attached to a vRack first (free; ordered once in the control panel).
terraform {
  required_version = "= 1.17.1"

  required_providers {
    ovh = {
      source  = "ovh/ovh"
      version = "= 2.24.0"
    }
  }

  backend "s3" {}
}

# Credentials from OVH_ENDPOINT (ovh-eu), OVH_APPLICATION_KEY, OVH_APPLICATION_SECRET and OVH_CONSUMER_KEY.
provider "ovh" {}

locals {
  # Nodes per database plan, and its backup + point-in-time-recovery window (docs.ovhcloud.com, 2026-10-31):
  # discovery 1 node, 2 days · production 2 nodes (primary + standby), 14 days · advanced 3 nodes, 30 days.
  db_nodes = { discovery = 1, production = 2, advanced = 3 }
}
