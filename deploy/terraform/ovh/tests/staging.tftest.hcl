# Offline checks (no OVHcloud account): `terraform test`. The runs target the database (Terraform adds the network it
# depends on): the image and flavor lookups return nested sets, which Terraform's mocks can't fill, so the VM side is
# checked by the first live `terraform plan`.
mock_provider "ovh" {
  mock_resource "ovh_cloud_project_network_private" {
    defaults = { regions_openstack_ids = { GRA11 = "net-uuid" } }
  }
}

variables {
  env                  = "staging"
  service_name         = "project"
  region               = "GRA11"
  admin_ssh_public_key = "ssh-ed25519 AAAA test"
  vm_flavor            = "b3-8"
  vms                  = { app1 = "10.10.0.11", app2 = "10.10.0.12" }
  vlan_id              = 10
  db_plan              = "production"
  db_flavor            = "b3-8"
}

run "production_plan_has_primary_and_standby_on_the_private_network" {
  command = apply
  plan_options {
    target = [ovh_cloud_project_database.postgresql]
  }

  assert {
    condition     = length(ovh_cloud_project_database.postgresql.nodes) == 2 && alltrue([for n in ovh_cloud_project_database.postgresql.nodes : n.network_id == "net-uuid"])
    error_message = "the production plan needs 2 nodes, both on the private network"
  }
  assert {
    condition     = toset([for r in ovh_cloud_project_database.postgresql.ip_restrictions : r.ip]) == toset(["10.10.0.11/32", "10.10.0.12/32"])
    error_message = "only the app VMs' private IPs may reach the database"
  }
  assert {
    condition     = ovh_cloud_project_database.postgresql.version == "18" && ovh_cloud_project_database.postgresql.deletion_protection
    error_message = "PostgreSQL 18 (TOOLS.md) with deletion protection"
  }
  assert {
    condition     = ovh_cloud_project_network_private_subnet.app.no_gateway
    error_message = "the private subnet must not push a default route"
  }
}

run "discovery_plan_has_one_node" {
  command = apply
  plan_options {
    target = [ovh_cloud_project_database.postgresql]
  }
  variables {
    db_plan = "discovery"
  }

  assert {
    condition     = length(ovh_cloud_project_database.postgresql.nodes) == 1
    error_message = "discovery is a single node"
  }
}

run "placeholder_plan_refused" {
  command = plan
  plan_options {
    target = [ovh_cloud_project_database.postgresql]
  }
  variables {
    db_plan = "[discovery | production | advanced]"
  }
  expect_failures = [var.db_plan]
}

run "placeholder_project_refused" {
  command = plan
  plan_options {
    target = [ovh_cloud_project_database.postgresql]
  }
  variables {
    service_name = "[OVH PROJECT ID]"
  }
  expect_failures = [var.service_name]
}
