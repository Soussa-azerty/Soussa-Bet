output "vm_public_ips" {
  description = "For deploy/smoke/edge.sh VM_IPS (must show no open ports) and the first Ansible run."
  value       = { for name, vm in ovh_cloud_project_instance.app : name => [for a in vm.addresses : a.ip if a.version == 4] }
}

output "database" {
  description = "Private host and port for DATABASE_URL, and the CA for sslmode=verify-full."
  value = {
    endpoints = ovh_cloud_project_database.postgresql.endpoints
    ca        = data.ovh_cloud_project_database_certificates.postgresql.ca
  }
}
