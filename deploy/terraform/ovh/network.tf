resource "ovh_cloud_project_network_private" "app" {
  service_name = var.service_name
  name         = "${var.env}-private"
  regions      = [var.region]
  vlan_id      = var.vlan_id
}

# No gateway: the VMs reach the internet (Cloudflare Tunnel, image pulls) through their public interface, which
# nftables closes to inbound traffic (Ansible base role).
resource "ovh_cloud_project_network_private_subnet" "app" {
  service_name = var.service_name
  network_id   = ovh_cloud_project_network_private.app.id
  region       = var.region
  network      = var.subnet.cidr
  start        = var.subnet.start
  end          = var.subnet.end
  dhcp         = true
  no_gateway   = true
}
