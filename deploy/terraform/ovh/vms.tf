data "ovh_cloud_project_images" "linux" {
  service_name = var.service_name
  region       = var.region
  os_type      = "linux"
}

data "ovh_cloud_project_flavors" "vm" {
  service_name = var.service_name
  region       = var.region
  name_filter  = var.vm_flavor
}

locals {
  image_id  = one([for i in data.ovh_cloud_project_images.linux.images : i.id if i.name == var.vm_image])
  flavor_id = one([for f in data.ovh_cloud_project_flavors.vm.flavors : f.id if f.name == var.vm_flavor && f.os_type == "linux"])
}

resource "ovh_cloud_project_instance" "app" {
  for_each       = var.vms
  service_name   = var.service_name
  region         = var.region
  name           = "${var.env}-${each.key}"
  billing_period = "monthly"

  boot_from {
    image_id = local.image_id
  }
  flavor {
    flavor_id = local.flavor_id
  }
  ssh_key_create {
    name       = "${var.env}-${each.key}-admin"
    public_key = var.admin_ssh_public_key
  }
  network {
    public = true
    private {
      ip = each.value
      network {
        id        = ovh_cloud_project_network_private.app.regions_openstack_ids[var.region]
        subnet_id = ovh_cloud_project_network_private_subnet.app.id
      }
    }
  }
}
