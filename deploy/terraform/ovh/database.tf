# Private only (fixed at creation), reachable only from the app VMs' private IPs, TLS. Logins and the database come
# from deploy/db/bootstrap.sql, run from an app VM as avnadmin (its password: reset once in the control panel).
resource "ovh_cloud_project_database" "postgresql" {
  service_name        = var.service_name
  description         = "${var.env}-postgresql"
  engine              = "postgresql"
  version             = "18"
  plan                = var.db_plan
  flavor              = var.db_flavor
  deletion_protection = true

  dynamic "nodes" {
    for_each = range(local.db_nodes[var.db_plan])
    content {
      region     = var.region
      network_id = ovh_cloud_project_network_private.app.regions_openstack_ids[var.region]
      subnet_id  = ovh_cloud_project_network_private_subnet.app.id
    }
  }

  dynamic "ip_restrictions" {
    for_each = var.vms
    content {
      description = ip_restrictions.key
      ip          = "${ip_restrictions.value}/32"
    }
  }
}

data "ovh_cloud_project_database_certificates" "postgresql" {
  service_name = var.service_name
  engine       = "postgresql"
  cluster_id   = ovh_cloud_project_database.postgresql.id
}
